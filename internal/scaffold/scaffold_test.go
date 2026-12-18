package scaffold

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 15, 21, 4, 0, 0, time.UTC)

func opts(name string) Options {
	return Options{Name: name, Lang: "go", UI: "vue", DB: "postgres", Now: fixedNow}
}

func TestValidateName(t *testing.T) {
	ok := []string{"ab", "billing", "api-v2", "a1"}
	bad := []string{"", "a", "Billing", "1api", "api-", "-api", "api--v2", "api_v2", "a b", "../x",
		"seha", "lode", strings.Repeat("a", 64), "api\nx"}
	for _, n := range ok {
		if err := ValidateName(n); err != nil {
			t.Errorf("%q refusé : %v", n, err)
		}
	}
	for _, n := range bad {
		if err := ValidateName(n); err == nil {
			t.Errorf("%q accepté", n)
		}
	}
}

func TestValidateModuleRejectsInjection(t *testing.T) {
	bad := []string{"x\nrequire evil v1.0.0", "a//b", "/abs", "a/../b", "a b", "a/", `a"b`}
	for _, m := range bad {
		if err := ValidateModule(m); err == nil {
			t.Errorf("%q accepté", m)
		}
	}
	if err := ValidateModule("github.com/acme/billing"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateUnknownValues(t *testing.T) {
	for _, o := range []Options{
		{Name: "ab", Lang: "java", UI: "none", DB: "postgres"},
		{Name: "ab", Lang: "go", UI: "angularx", DB: "postgres"},
		{Name: "ab", Lang: "go", UI: "none", DB: "access"},
	} {
		if err := o.Validate(); err == nil {
			t.Errorf("%+v accepté", o)
		}
	}
}

func TestGenerateUnitLanguages(t *testing.T) {
	for _, lang := range []string{"php", "python", "rust"} {
		o := opts("demo")
		o.Lang = lang
		o.Gateway = "go"
		dir, err := Generate(t.TempDir(), o)
		if err != nil {
			t.Fatal(lang, err)
		}
		manifest := read(t, filepath.Join(dir, "seha.toml"))
		if !strings.Contains(manifest, "name    = \"gateway\"") || !strings.Contains(manifest, "lang = \""+lang+"\"") {
			t.Errorf("%s: seha.toml\n%s", lang, manifest)
		}
		if !strings.Contains(read(t, filepath.Join(dir, "contract", "routes.toml")), `unit   = "app"`) {
			t.Errorf("%s: app.whoami route missing", lang)
		}
		entry := map[string]string{"php": "main.php", "python": "main.py", "rust": "main.rs"}[lang]
		for _, f := range []string{"app/main.go", "contract/schemas/app.whoami.out.json", "units/app/" + entry} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				t.Errorf("%s: %v", lang, err)
			}
		}
	}
	dir, err := Generate(t.TempDir(), opts("plain"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "contract", "schemas", "app.whoami.out.json")); err == nil {
		t.Error("go project gets the unit schema")
	}
	if strings.Contains(read(t, filepath.Join(dir, "seha.toml")), "[[unit]]") {
		t.Error("go project gets units")
	}
}

func TestGeneratePHPNative(t *testing.T) {
	o := opts("demo")
	o.Lang, o.DB = "php", "sqlite"
	dir, err := Generate(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"public/index.php", "app/handlers/system.health.php", "app/handlers/app.whoami.php",
		"composer.json", "lode", "lode.cmd", "contract/schemas/app.whoami.out.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	for _, f := range []string{"go.mod", "app/main.go", "units"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("native PHP project gets %s", f)
		}
	}
	if strings.Contains(read(t, filepath.Join(dir, "seha.toml")), "[[unit]]") {
		t.Error("native PHP project gets units")
	}
	routes := read(t, filepath.Join(dir, "contract", "routes.toml"))
	if !strings.Contains(routes, `id     = "app.whoami"`) || strings.Contains(routes, "unit ") {
		t.Errorf("routes.toml\n%s", routes)
	}
	if !strings.Contains(read(t, filepath.Join(dir, "composer.json")), "ext-pdo_sqlite") {
		t.Error("composer.json: sqlite driver missing")
	}
	if fi, err := os.Stat(filepath.Join(dir, "lode")); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Error("lode is not executable")
	}
}

func TestGeneratePythonNative(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		o := opts("demo")
		o.Lang, o.DB = "python", db
		dir, err := Generate(t.TempDir(), o)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"wsgi.py", "app/handlers/system_health.py", "app/handlers/app_whoami.py",
			"requirements.txt", "lode", "lode.cmd", "contract/schemas/app.whoami.out.json"} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				t.Error(err)
			}
		}
		for _, f := range []string{"go.mod", "app/main.go", "units"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
				t.Errorf("native Python project gets %s", f)
			}
		}
		routes := read(t, filepath.Join(dir, "contract", "routes.toml"))
		if !strings.Contains(routes, `id     = "app.whoami"`) || strings.Contains(routes, "unit ") {
			t.Errorf("routes.toml\n%s", routes)
		}
		if got := strings.Contains(read(t, filepath.Join(dir, "requirements.txt")), "psycopg"); got != (db == "postgres") {
			t.Errorf("%s: requirements.txt psycopg = %v", db, got)
		}
		if fi, err := os.Stat(filepath.Join(dir, "lode")); err != nil || fi.Mode().Perm()&0o100 == 0 {
			t.Error("lode is not executable")
		}
	}
}

func TestNativeGatewayLimits(t *testing.T) {
	o := opts("demo")
	o.Lang, o.DB = "php", "mongodb"
	if err := o.Validate(); err == nil {
		t.Error("native PHP gateway accepts mongodb")
	}
	o.Gateway = "go"
	if err := o.Validate(); !errors.Is(err, ErrSkeletonUnavailable) {
		t.Errorf("Go gateway accepts mongodb, which no core opens: %v", err)
	}
	o.DB = "postgres"
	if err := o.Validate(); err != nil {
		t.Errorf("Go gateway with a PHP unit: %v", err)
	}
	o.Lang, o.DB, o.Gateway = "python", "sqlite", "native"
	if err := o.Validate(); err != nil {
		t.Errorf("native python: %v", err)
	}
	o.Lang, o.DB = "rust", "sqlite"
	if err := o.Validate(); err != nil {
		t.Errorf("native rust: %v", err)
	}
	o.Lang, o.Gateway = "python", "rust"
	if err := o.Validate(); err == nil {
		t.Error("unknown gateway accepted")
	}
	if DefaultGateway("php") != "native" || DefaultGateway("python") != "native" || DefaultGateway("rust") != "native" {
		t.Error("default gateways")
	}
}

func TestGenerateRust(t *testing.T) {
	o := opts("demo")
	o.Lang, o.UI = "rust", "matcho"
	dir, err := Generate(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Cargo.toml", "app/main.rs", "app/lode.rs", "app/handlers/mod.rs", "app/views/home.matcho", "contract/schemas/app.whoami.out.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	for _, f := range []string{"go.mod", "app/main.go", "units"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("rust project gets %s", f)
		}
	}
	if fi, err := os.Stat(filepath.Join(dir, "lode")); err != nil || fi.Mode()&0o100 == 0 {
		t.Errorf("lode not executable: %v", err)
	}
	h := read(t, filepath.Join(dir, "app", "handlers", "mod.rs"))
	if !strings.Contains(h, `k.handle("home.show", home)`) || !strings.Contains(h, `Value::from("demo")`) {
		t.Errorf("handlers\n%s", h)
	}
	if !strings.Contains(read(t, filepath.Join(dir, "Cargo.toml")), `name = "demo"`) {
		t.Error("Cargo.toml name")
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGenerateGo(t *testing.T) {
	parent := t.TempDir()
	target, err := Generate(parent, opts("billing"))
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{
		"seha.toml", ".gitignore", "README.md", "go.mod", "lode", "lode.cmd",
		"contract/routes.toml", "contract/schemas/system.health.out.json",
		"config/base.toml", "config/env/local.toml", "config/env/test.toml", "config/env/prod.toml",
		"data/strata/20261215_210400_create_accounts/strata.toml",
		"data/deposits/reference.toml", "data/ore/account.toml",
		"app/handlers/.keep", "tests/security/.keep",
	} {
		if _, err := os.Stat(filepath.Join(target, f)); err != nil {
			t.Errorf("fichier manquant : %s", f)
		}
	}

	// No raw template or marker may remain.
	filepath.WalkDir(target, func(p string, d os.DirEntry, err error) error {
		if junk[filepath.Base(p)] {
			t.Errorf("métadonnée système copiée : %s", p)
		}
		if strings.HasSuffix(p, ".tmpl") || strings.Contains(p, "__STRATA__") || strings.Contains(p, "_gitignore") {
			t.Errorf("artefact de modèle : %s", p)
		}
		if err == nil && !d.IsDir() && strings.Contains(read(t, p), "{{") {
			t.Errorf("modèle non rendu : %s", p)
		}
		return nil
	})

	if s := read(t, filepath.Join(target, "seha.toml")); !strings.Contains(s, `lang = "go"`) || !strings.Contains(s, `driver = "postgres"`) {
		t.Errorf("seha.toml incorrect :\n%s", s)
	}
	if s := read(t, filepath.Join(target, "go.mod")); !strings.HasPrefix(s, "module billing\n") {
		t.Errorf("go.mod incorrect :\n%s", s)
	}
	local := read(t, filepath.Join(target, "config/env/local.toml"))
	if !strings.Contains(local, `origins = ["http://localhost:5173"]`) {
		t.Errorf("origine de dev absente :\n%s", local)
	}
	if strings.Contains(read(t, filepath.Join(target, "config/base.toml")), `"*"`) == true &&
		!strings.Contains(read(t, filepath.Join(target, "config/base.toml")), `"*" is refused`) {
		t.Error("joker CORS présent")
	}
	if s := read(t, filepath.Join(target, "lode.cmd")); !strings.Contains(s, "\r\n") {
		t.Error("lode.cmd sans fins de ligne CRLF")
	}

	assertMode(t, filepath.Join(target, "lode"), 0o755)
	assertMode(t, filepath.Join(target, "seha.toml"), 0o644)
	assertMode(t, filepath.Join(target, "var"), 0o700)
	assertMode(t, filepath.Join(target, "var/keys"), 0o700)

	// No temporary directory is left behind.
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Errorf("résidus dans le dossier parent : %v", entries)
	}
}

func assertMode(t *testing.T, p string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s : mode %o, attendu %o", p, got, want)
	}
}

func TestGenerateVariants(t *testing.T) {
	o := opts("store")
	o.DB, o.UI = "sqlite", "none"
	target, err := Generate(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	local := read(t, filepath.Join(target, "config/env/local.toml"))
	if !strings.Contains(local, `url = "sqlite:var/data/store.sqlite"`) || !strings.Contains(local, "origins = []") {
		t.Errorf("local.toml sqlite incorrect :\n%s", local)
	}

	o = opts("my-shop")
	o.DB, o.UI = "mysql", "none"
	target, err = Generate(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	if local := read(t, filepath.Join(target, "config/env/local.toml")); !strings.Contains(local, `url = "mysql://root@127.0.0.1:3306/my_shop"`) {
		t.Errorf("local.toml mysql incorrect :\n%s", local)
	}
	o.Lang = "php"
	if _, err := Generate(t.TempDir(), o); err != nil {
		t.Errorf("mysql with php: %v", err)
	}
	o.Lang = "python"
	target, err = Generate(t.TempDir(), o)
	if err != nil {
		t.Errorf("mysql with python: %v", err)
	} else if req := read(t, filepath.Join(target, "requirements.txt")); !strings.Contains(req, "PyMySQL") || strings.Contains(req, "psycopg") {
		t.Errorf("python mysql requirements:\n%s", req)
	}
	o.Lang = "rust"
	if _, err := Generate(t.TempDir(), o); err != nil {
		t.Errorf("mysql with rust: %v", err)
	}

	o = opts("my-shop")
	o.DB, o.UI = "mariadb", "none"
	target, err = Generate(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	if m := read(t, filepath.Join(target, "seha.toml")); !strings.Contains(m, `driver = "mysql"`) {
		t.Errorf("mariadb must use the mysql driver:\n%s", m)
	}
	if got := DBsFor("rust"); !slices.Contains(got, "mysql") {
		t.Errorf("rust databases: %v", got)
	}
	if got := DBsFor("go"); got[0] != DefaultDB || len(got) != 4 {
		t.Errorf("go databases: %v", got)
	}

	o = opts("docs")
	for _, db := range []string{"sqlserver", "oracle", "mongodb"} {
		o.DB = db
		if _, err := Generate(t.TempDir(), o); !errors.Is(err, ErrSkeletonUnavailable) {
			t.Errorf("%s: a project no core can open was generated (%v)", db, err)
		}
	}
}

func TestRefuseNonEmptyTarget(t *testing.T) {
	parent := t.TempDir()
	existing := filepath.Join(parent, "billing")
	os.Mkdir(existing, 0o755)
	os.WriteFile(filepath.Join(existing, "keep.txt"), []byte("x"), 0o644)

	_, err := Generate(parent, opts("billing"))
	if !errors.Is(err, ErrTargetExists) {
		t.Fatalf("attendu ErrTargetExists, obtenu %v", err)
	}
	if s := read(t, filepath.Join(existing, "keep.txt")); s != "x" {
		t.Error("fichier existant modifié")
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Errorf("résidus après échec : %v", entries)
	}
}

func TestAcceptEmptyTarget(t *testing.T) {
	parent := t.TempDir()
	os.Mkdir(filepath.Join(parent, "billing"), 0o755)
	if _, err := Generate(parent, opts("billing")); err != nil {
		t.Fatal(err)
	}
}

func TestRefuseSymlinkTarget(t *testing.T) {
	parent := t.TempDir()
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(parent, "billing")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if _, err := Generate(parent, opts("billing")); !errors.Is(err, ErrTargetExists) {
		t.Fatalf("attendu ErrTargetExists, obtenu %v", err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Error("écriture à travers le lien symbolique")
	}
}

func TestGenerateSignup(t *testing.T) {
	for _, signup := range []bool{false, true} {
		o := opts("app")
		o.Signup = signup
		target, err := Generate(t.TempDir(), o)
		if err != nil {
			t.Fatal(err)
		}
		routes, err := os.ReadFile(filepath.Join(target, "contract", "routes.toml"))
		if err != nil {
			t.Fatal(err)
		}
		_, schemaErr := os.Stat(filepath.Join(target, "contract", "schemas", "auth.register.in.json"))
		has := strings.Contains(string(routes), `id            = "auth.register"`)
		if has != signup || (schemaErr == nil) != signup {
			t.Fatalf("signup=%v: route=%v schema=%v", signup, has, schemaErr == nil)
		}
		if !strings.HasSuffix(string(routes), "\n") || strings.Contains(string(routes), "{{") {
			t.Fatalf("signup=%v: routes.toml badly rendered", signup)
		}
	}
}
