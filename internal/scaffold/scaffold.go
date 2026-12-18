// Package scaffold generates the directory tree of a SEHA project.
//
// Guarantees:
//   - every value injected into templates is checked against an allow-list
//     or a strict pattern: nothing can be injected into TOML, go.mod or scripts;
//   - the project is built in a temporary directory, then renamed in one step:
//     a failure never leaves a half-generated project;
//   - no existing file is overwritten (O_EXCL) and no symbolic link is followed
//     for the target;
//   - var/ is created with mode 0700.
package scaffold

import (
	"bytes"
	"embed"
	"errors"
	"github.com/seha-framework/seha-cli/internal/i18n"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"time"
)

// SpecVersion is the version of the SEHA specification implemented.
const SpecVersion = "0.1"

//go:embed all:tmpl
var templates embed.FS

// Valeurs admises.
var (
	Langs = []string{"go", "rust", "php", "python"}
	UIs   = []string{"matcho", "none", "vue", "react", "svelte", "flutter", "other"}
	DBs   = []string{"postgres", "sqlite", "mysql", "mariadb", "sqlserver", "oracle", "mongodb"}
)

// available lists the skeletons shipped with this version of the CLI.
// ShippedLangs are the languages whose skeleton ships.
var ShippedLangs = []string{"go", "php", "python", "rust"}

var available = map[string]bool{"go": true, "php": true, "python": true, "rust": true}

// Exported errors.
var (
	ErrSkeletonUnavailable = i18n.Sentinel("skeleton not available in this version")
	ErrTargetExists        = i18n.Sentinel("the target folder exists and is not empty")
)

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	moduleRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]*(/[A-Za-z0-9][A-Za-z0-9._~-]*)*$`)
	reserved = map[string]bool{"seha": true, "lode": true}
)

// junk: file system metadata, never copied into a project.
var junk = map[string]bool{".DS_Store": true, "Thumbs.db": true, "desktop.ini": true}

// varDirs are created with mode 0700: runtime state, logs, local keys.
var varDirs = []string{"var/cache", "var/logs", "var/tmp", "var/data", "var/keys"}

// Options describes the project to generate.
type Options struct {
	Name   string
	Lang   string
	UI     string
	DB     string
	Module string    // module path; default: Name
	Now    time.Time // timestamp of the first stratum; default: now
	// CoreLocal: absolute path of a local core (development, before release).
	CoreLocal string
	// Signup adds the public auth.register route.
	Signup bool
	// Gateway is the process that applies security: "go" (Go gateway, business
	// code in a unit of Lang) or "native" (the core of Lang itself). Default:
	// native where the core of Lang ships a gateway, go otherwise.
	Gateway string
	// Locale is the language of messages recorded in seha.toml: "en" or "fr".
	// Default: English.
	Locale string
}

// Gateways lists the accepted values of Options.Gateway.
var Gateways = []string{"native", "go"}

// nativeGateway lists the languages whose core ships its own gateway.
var nativeGateway = map[string]bool{"go": true, "php": true, "python": true, "rust": true}

// unitLangs lists the languages whose core serves a unit behind the Go gateway.
var unitLangs = map[string]bool{"php": true, "python": true, "rust": true}

// ShippedDBs are the databases a project can be created with, the default first.
var ShippedDBs = []string{"sqlite", "postgres", "mysql", "mariadb"}

// DefaultDB is used when no database is chosen; the project can change
// [database] in seha.toml and config/ later.
const DefaultDB = "sqlite"

var nativeDBs = map[string]bool{"postgres": true, "sqlite": true, "mysql": true, "mariadb": true}

// dbLangs lists, for the databases not every core opens, the cores that do.
var dbLangs = map[string]map[string]bool{}

func opens(lang, db string) bool { return dbLangs[db] == nil || dbLangs[db][lang] }

// DBsFor lists the databases the core of lang opens, the default first.
func DBsFor(lang string) []string {
	var out []string
	for _, d := range ShippedDBs {
		if opens(lang, d) {
			out = append(out, d)
		}
	}
	return out
}

// Driver is the driver name written in the configuration: MariaDB speaks
// the MySQL protocol.
func Driver(db string) string {
	if db == "mariadb" {
		return "mysql"
	}
	return db
}

// DefaultGateway is the gateway used when Options.Gateway is empty.
func DefaultGateway(lang string) string {
	if lang == "go" || nativeGateway[lang] {
		return "native"
	}
	return "go"
}

// IsOneOf reports whether v is in set.
func IsOneOf(v string, set []string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func oneOf(field, v string, set []string) error {
	if IsOneOf(v, set) {
		return nil
	}
	return i18n.Errorf("unknown %s %q; accepted values: %s", i18n.T(field), v, strings.Join(set, ", "))
}

// ValidateName checks a project name.
func ValidateName(n string) error {
	switch {
	case len(n) < 2 || len(n) > 63:
		return i18n.Errorf("name %q: 2 to 63 characters", n)
	case !nameRe.MatchString(n):
		return i18n.Errorf("name %q: lowercase letters, digits and single hyphens, starting with a letter", n)
	case reserved[n]:
		return i18n.Errorf("name %q is reserved", n)
	}
	return nil
}

// ValidateModule checks a module path.
func ValidateModule(m string) error {
	if len(m) == 0 || len(m) > 200 || !moduleRe.MatchString(m) || strings.Contains(m, "..") {
		return i18n.Errorf("invalid module path %q", m)
	}
	return nil
}

// Validate checks every option.
func (o Options) Validate() error {
	if err := ValidateName(o.Name); err != nil {
		return err
	}
	if err := oneOf("language", o.Lang, Langs); err != nil {
		return err
	}
	if err := oneOf("interface", o.UI, UIs); err != nil {
		return err
	}
	if err := oneOf("database", o.DB, DBs); err != nil {
		return err
	}
	if o.Module != "" {
		if err := ValidateModule(o.Module); err != nil {
			return err
		}
	}
	if o.CoreLocal != "" {
		if err := ValidateCoreLocal(o.CoreLocal); err != nil {
			return err
		}
	}
	if !available[o.Lang] {
		return i18n.Errorf("%w: %s (go, php and python ship for now)", ErrSkeletonUnavailable, o.Lang)
	}
	if !nativeDBs[o.DB] {
		return i18n.Errorf("%w: database %s (sqlite, postgres, mysql and mariadb ship for now)", ErrSkeletonUnavailable, o.DB)
	}
	if !opens(o.Lang, o.DB) {
		return i18n.Errorf("%w: database %s is not available with --lang %s yet", ErrSkeletonUnavailable, o.DB, o.Lang)
	}
	if o.Locale != "" && i18n.Normalize(o.Locale) != o.Locale {
		return i18n.Errorf("unknown locale %q; accepted values: %s", o.Locale, strings.Join(i18n.Supported, ", "))
	}
	if o.Gateway != "" {
		if err := oneOf("gateway", o.Gateway, Gateways); err != nil {
			return err
		}
	}
	if o.native() && o.Lang != "go" {
		if !nativeGateway[o.Lang] {
			return i18n.Errorf("%w: native gateway %s (use --gateway go)", ErrSkeletonUnavailable, o.Lang)
		}
	}
	if !o.native() && !unitLangs[o.Lang] {
		return i18n.Errorf("%w: %s unit behind the Go gateway (use --gateway native)", ErrSkeletonUnavailable, o.Lang)
	}
	return nil
}

// native reports whether the core of Lang applies security itself.
func (o Options) native() bool {
	g := o.Gateway
	if g == "" {
		g = DefaultGateway(o.Lang)
	}
	return o.Lang == "go" || g == "native"
}

// ValidateCoreLocal requires a clean absolute path that contains a go.mod.
func ValidateCoreLocal(p string) error {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || strings.ContainsAny(p, "\x00\n\r") {
		return i18n.Errorf("--core-local %q: absolute path expected", p)
	}
	if fi, err := os.Stat(filepath.Join(p, "go.mod")); err != nil || !fi.Mode().IsRegular() {
		return i18n.Errorf("--core-local %q: go.mod not found", p)
	}
	return nil
}

// UIHint returns the official command that creates the client interface, or "".
func UIHint(ui string) string {
	switch ui {
	case "vue":
		return "npm create vue@latest ui"
	case "react":
		return "npm create vite@latest ui -- --template react-ts"
	case "svelte":
		return "npx sv create ui"
	case "flutter":
		return "flutter create ui"
	}
	return ""
}

// data is the only structure templates can read.
type data struct {
	Name        string
	Lang        string
	UI          string
	DB          string
	Driver      string // name written in [database]
	Module      string
	SpecVersion string
	StrataID    string
	DevOrigins  []string
	SQLite      bool
	MySQL       bool
	DBName      string // local MySQL database name
	Document    bool
	CoreLocal   string // already quoted (go.mod syntax)
	CoreRust    string // path of the local Rust core, quoted (TOML syntax)
	Signup      bool
	Unit        bool // business code lives in a non-Go unit "app"
	Native      bool // a non-Go core is the gateway: no Go in the project
	Locale      string
	Matcho      bool // server-rendered pages
}

func newData(o Options) data {
	d := data{
		Name: o.Name, Lang: o.Lang, UI: o.UI, DB: o.DB, Driver: Driver(o.DB), Module: o.Module,
		SpecVersion: SpecVersion,
		StrataID:    o.Now.UTC().Format("20060102_150405") + "_create_accounts",
		SQLite:      o.DB == "sqlite",
		MySQL:       Driver(o.DB) == "mysql",
		DBName:      strings.ReplaceAll(strings.ToLower(o.Name), "-", "_"),
		Document:    o.DB == "mongodb",
		Signup:      o.Signup,
		Locale:      o.Locale,
		Matcho:      o.UI == "matcho",
		Unit:        !o.native(),
		Native:      o.Lang != "go" && o.native(),
	}
	if d.Locale == "" {
		d.Locale = "en"
	}
	if o.CoreLocal != "" {
		d.CoreLocal = strconv.Quote(o.CoreLocal)
		d.CoreRust = strconv.Quote(filepath.Join(filepath.Dir(o.CoreLocal), "rust"))
	}
	switch o.UI {
	case "vue", "react", "svelte":
		// Vite development server. Exact origin, never a wildcard.
		d.DevOrigins = []string{"http://localhost:5173"}
	}
	return d
}

// Generate creates the project in parent/<Name> and returns its absolute path.
func Generate(parent string, o Options) (string, error) {
	if o.Module == "" {
		o.Module = o.Name
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if err := o.Validate(); err != nil {
		return "", err
	}

	parentAbs, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(parentAbs); err != nil || !fi.IsDir() {
		return "", i18n.Errorf("parent folder %s not found", parentAbs)
	}
	target := filepath.Join(parentAbs, o.Name)
	if err := ensureFree(target); err != nil {
		return "", err
	}

	tmp, err := os.MkdirTemp(parentAbs, ".seha-new-")
	if err != nil {
		return "", err
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(tmp)
		}
	}()

	d := newData(o)
	roots := []string{"tmpl/common", "tmpl/go"}
	switch {
	case d.Native:
		roots = []string{"tmpl/common", "tmpl/" + o.Lang + "-native"}
	case o.Lang != "go":
		roots = append(roots, "tmpl/"+o.Lang)
	}
	for _, root := range roots {
		if err := render(root, tmp, d); err != nil {
			return "", err
		}
	}
	if err := linkCore(tmp, o); err != nil {
		return "", err
	}
	for _, v := range append([]string{"var"}, varDirs...) {
		p := filepath.Join(tmp, filepath.FromSlash(v))
		if err := os.MkdirAll(p, 0o700); err != nil {
			return "", err
		}
		if err := os.Chmod(p, 0o700); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", err
	}

	// The target may have appeared during generation: check again.
	if err := ensureFree(target); err != nil {
		return "", err
	}
	if _, err := os.Lstat(target); err == nil {
		if err := os.Remove(target); err != nil { // dossier vide uniquement
			return "", err
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		return "", err
	}
	done = true
	return target, nil
}

// ensureFree accepts a missing target or an empty real directory (not a link).
func ensureFree(target string) error {
	fi, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir() {
		return i18n.Errorf("%w: %s", ErrTargetExists, target)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return i18n.Errorf("%w: %s", ErrTargetExists, target)
	}
	return nil
}

// outName maps a template path to an output path.
func outName(rel string, d data) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		p = strings.ReplaceAll(p, "__STRATA__", d.StrataID)
		p = strings.TrimSuffix(p, ".tmpl")
		if p == "_gitignore" {
			p = ".gitignore"
		}
		parts[i] = p
	}
	return strings.Join(parts, "/")
}

// signupOnly lists the files generated only with Options.Signup.
var signupOnly = map[string]bool{"auth.register.in.json": true, "auth.accepted.out.json": true}

// unitOnly lists the files generated only for a project whose business code is not Go.
// matchoOnly lists the files generated only with the matcho interface.
var matchoOnly = map[string]bool{"main.matcho": true, "welcome.matcho": true, "home.matcho.tmpl": true, "404.matcho.tmpl": true, "site.css": true,
	"seha-logo.svg": true, "seha-logo-dark.svg": true, "favicon.svg": true, "favicon.ico": true,
	"home.show.out.json": true, "pages.go.tmpl": true, "home_show.py.tmpl": true, "home.show.php.tmpl": true}

var unitOnly = map[string]bool{"app.whoami.out.json": true}

// sqlGatewayOnly lists the files generated only when the Go gateway serves every route over SQL.
var sqlGatewayOnly = map[string]bool{"system_test.go.tmpl": true}

// linkCore points the project at a local core during development: PHP gets a
// vendor/autoload.php requiring the core's autoloader, Python a vendor/seha link.
func linkCore(dir string, o Options) error {
	if o.CoreLocal == "" || o.Lang == "go" {
		return nil
	}
	cores := filepath.Dir(o.CoreLocal)
	if o.Lang == "rust" {
		// Cargo.toml points at the core by path; nothing to link.
		if _, err := os.Stat(filepath.Join(cores, "rust", "Cargo.toml")); err != nil {
			return i18n.Errorf("--core-local: %s not found", filepath.Join(cores, "rust", "Cargo.toml"))
		}
		return nil
	}
	if o.native() && o.Lang == "python" {
		// vendor/seha is where pip --target installs the core; ./lode runs python3 -m seha.lode.
		src := filepath.Join(cores, "python", "seha")
		if _, err := os.Stat(filepath.Join(src, "lode.py")); err != nil {
			return i18n.Errorf("--core-local: %s not found", filepath.Join(src, "lode.py"))
		}
		if err := os.MkdirAll(filepath.Join(dir, "vendor"), 0o755); err != nil {
			return err
		}
		return os.Symlink(src, filepath.Join(dir, "vendor", "seha"))
	}
	if o.native() {
		// vendor/seha/core is where Composer installs the core; ./lode runs its bin/lode.php.
		core := filepath.Join(cores, o.Lang)
		if _, err := os.Stat(filepath.Join(core, "bin", "lode.php")); err != nil {
			return i18n.Errorf("--core-local: %s not found", filepath.Join(core, "bin", "lode.php"))
		}
		if err := os.MkdirAll(filepath.Join(dir, "vendor", "seha"), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(core, filepath.Join(dir, "vendor", "seha", "core")); err != nil {
			return err
		}
		body := "<?php\n\n// Development link to a local SEHA core, written by seha new --core-local.\nrequire_once __DIR__ . '/seha/core/src/autoload.php';\n"
		return os.WriteFile(filepath.Join(dir, "vendor", "autoload.php"), []byte(body), 0o644)
	}
	vendor := filepath.Join(dir, "units", "app", "vendor")
	if err := os.MkdirAll(vendor, 0o755); err != nil {
		return err
	}
	switch o.Lang {
	case "php":
		src := filepath.Join(cores, "php", "src", "autoload.php")
		if _, err := os.Stat(src); err != nil {
			return i18n.Errorf("--core-local: %s not found", src)
		}
		body := "<?php\n\n// Development link to a local SEHA core, written by seha new --core-local.\nrequire " + strconv.Quote(src) + ";\n"
		return os.WriteFile(filepath.Join(vendor, "autoload.php"), []byte(body), 0o644)
	case "python":
		src := filepath.Join(cores, "python", "seha")
		if _, err := os.Stat(filepath.Join(src, "__init__.py")); err != nil {
			return i18n.Errorf("--core-local: %s not found", src)
		}
		return os.Symlink(src, filepath.Join(vendor, "seha"))
	}
	return nil
}

func render(root, dst string, d data) error {
	return fs.WalkDir(templates, root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		if rel == "" {
			return nil
		}
		if junk[path.Base(rel)] || (matchoOnly[path.Base(rel)] && !d.Matcho) || (signupOnly[path.Base(rel)] && !d.Signup) || (unitOnly[path.Base(rel)] && !d.Unit && !d.Native) ||
			(sqlGatewayOnly[path.Base(rel)] && (d.Unit || d.Document)) {
			return nil
		}
		out := filepath.Join(dst, filepath.FromSlash(outName(rel, d)))
		if e.IsDir() {
			if !d.Matcho && (rel == "public" || rel == "app/views" || strings.HasPrefix(rel, "app/views/")) {
				return nil
			}
			return os.MkdirAll(out, 0o755)
		}
		content, err := templates.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(rel, ".tmpl") {
			t, err := template.New(rel).Option("missingkey=error").Parse(string(content))
			if err != nil {
				return i18n.Errorf("template %s: %w", rel, err)
			}
			var buf bytes.Buffer
			if err := t.Execute(&buf, d); err != nil {
				return i18n.Errorf("template %s: %w", rel, err)
			}
			content = buf.Bytes()
		}
		if filepath.Ext(out) == ".cmd" {
			content = bytes.ReplaceAll(content, []byte("\n"), []byte("\r\n"))
		}
		mode := fs.FileMode(0o644)
		if path.Base(rel) == "lode" {
			mode = 0o755
		}
		return writeNew(out, content, mode)
	})
}

func writeNew(p string, content []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(p, mode)
}
