// Command seha is the universal CLI of the SEHA framework.
//
// Exit codes: 0 success, 1 failure, 2 wrong usage.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/seha-framework/seha-cli/internal/i18n"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"text/tabwriter"

	"github.com/seha-framework/seha-cli/internal/ask"
	"github.com/seha-framework/seha-cli/internal/doctor"
	"github.com/seha-framework/seha-cli/internal/scaffold"
)

// version is set at build time: -ldflags "-X main.version=v0.1.0".
var version = "0.1.0-dev"

// devCore is the local core linked when --core-local is not given. Empty in
// releases; set in development builds: -ldflags "-X main.devCore=/abs/cores/go".
var devCore = ""

// checkTools is a variable so that tests do not run the real tools.
var checkTools = func(ctx context.Context, lang, ui string) []doctor.Result {
	return doctor.Check(ctx, lang, ui, doctor.ExecRunner, exec.LookPath)
}

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

func main() {
	i18n.SetLocale(i18n.System())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) int {
	if len(args) == 0 {
		usage(errw)
		return exitUsage
	}
	switch args[0] {
	case "new":
		return cmdNew(ctx, args[1:], in, out, errw)
	case "doctor":
		return cmdDoctor(ctx, args[1:], out, errw)
	case "version", "--version":
		fmt.Fprintf(out, "seha %s (spec %s)\n", version, scaffold.SpecVersion)
		return exitOK
	case "help", "-h", "--help":
		usage(out)
		return exitOK
	default:
		i18n.Fprintf(errw, "seha: unknown command %q\n\n", args[0])
		usage(errw)
		return exitUsage
	}
}

func usage(w io.Writer) {
	i18n.Fprintf(w, `seha %s — universal SEHA CLI

usage
  seha new <name> [--lang L] [--ui U] [--db D] [--gateway G] [--signup] [--locale L]
                  [--module M] [--dir P] [--core-local P] [--no-input]
  seha doctor [--lang L] [--ui U]
  seha version

values
  --lang  %s
  --ui    %s
  --db    %s
`, version,
		strings.Join(scaffold.ShippedLangs, " | "),
		strings.Join(scaffold.UIs, " | "),
		strings.Join(scaffold.ShippedDBs, " | "))
}

// parseInterspersed accepts options before or after positional arguments,
// which the flag package does not do on its own.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func cmdNew(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) int {
	fs := flag.NewFlagSet("seha new", flag.ContinueOnError)
	fs.SetOutput(errw)
	lang := fs.String("lang", "", i18n.T("backend language"))
	ui := fs.String("ui", "", i18n.T("client interface"))
	db := fs.String("db", "", i18n.T("database"))
	module := fs.String("module", "", i18n.T("module path (default: the project name)"))
	dir := fs.String("dir", ".", i18n.T("parent folder of the project"))
	coreLocal := fs.String("core-local", "", i18n.T("absolute path of a local core (development)"))
	noInput := fs.Bool("no-input", false, i18n.T("no interactive question; any missing value is an error"))
	signup := fs.Bool("signup", false, i18n.T("public sign-up: adds the auth.register route"))
	gateway := fs.String("gateway", "", i18n.T("security gateway: native (the language core) or go (Go gateway + unit)"))
	locale := fs.String("locale", "", i18n.T("language of messages: en or fr (default: the system language)"))

	pos, err := parseInterspersed(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}
	if len(pos) > 1 {
		fmt.Fprintln(errw, i18n.T("seha new: a single project name is expected"))
		return exitUsage
	}

	o := scaffold.Options{Lang: *lang, UI: *ui, DB: *db, Module: *module, CoreLocal: *coreLocal, Signup: *signup, Gateway: *gateway, Locale: *locale}
	if o.Locale == "" {
		o.Locale = i18n.System()
	}
	if o.CoreLocal == "" {
		o.CoreLocal = devCore
	}
	signupSet := false
	fs.Visit(func(f *flag.Flag) { signupSet = signupSet || f.Name == "signup" })
	if len(pos) == 1 {
		o.Name = pos[0]
	}

	if !*noInput && isTerminal(in) {
		if err := fillInteractive(ask.New(in, out), &o, !signupSet); err != nil {
			i18n.Fprintf(errw, "seha new: %v\n", err)
			return exitUsage
		}
	} else if missing := missingFields(o); len(missing) > 0 {
		i18n.Fprintf(errw, "seha new: missing values in non-interactive mode: %s\n", strings.Join(missing, ", "))
		return exitUsage
	}

	if o.DB == "" {
		o.DB = scaffold.DefaultDB
	}
	if err := o.Validate(); err != nil {
		i18n.Fprintf(errw, "seha new: %v\n", err)
		return exitUsage
	}

	gw := o.Gateway
	if gw == "" {
		gw = scaffold.DefaultGateway(o.Lang)
	}
	gwText := "go"
	if gw == "native" {
		gwText = o.Lang
	}
	for _, r := range checkTools(ctx, o.Lang, o.UI) {
		// A project served by a non-Go core needs no Go toolchain.
		if r.Probe.ID == "go" && o.Lang != "go" && gwText != "go" {
			continue
		}
		if r.Required && !r.OK() {
			i18n.Fprintf(errw, "warning: %s — %s; the project is created but cannot run (see \"seha doctor\")\n",
				r.Probe.Label, r.Problem)
		}
	}

	target, err := scaffold.Generate(*dir, o)
	if err != nil {
		i18n.Fprintf(errw, "seha new: %v\n", err)
		return exitFail
	}

	i18n.Fprintf(out, "\nproject created  %s\n", target)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	signupText := i18n.T("no")
	if o.Signup {
		signupText = i18n.T("yes")
	}
	i18n.Fprintf(tw, "  language\t%s\n  gateway\t%s\n  interface\t%s\n  database\t%s\n  sign-up\t%s\n  locale\t%s\n", o.Lang, gwText, o.UI, o.DB, signupText, o.Locale)
	tw.Flush()
	setup := "go mod tidy"
	switch gwText {
	case "php":
		setup = "composer install"
	case "python":
		setup = "python3 -m pip install --target vendor -r requirements.txt"
	case "rust":
		setup = "cargo build"
	}
	if gwText != "go" && gwText != "rust" && o.CoreLocal != "" {
		setup = i18n.T("(local core linked in vendor/)")
	}
	if scaffold.Driver(o.DB) == "mysql" {
		i18n.Fprintf(out, "\nnext (MySQL or MariaDB started: XAMPP, MAMP, Laragon, Homebrew or Docker)\n  cd %s\n  %s\n  ./lode db:create\n  ./lode strata:lay\n  ./lode run\n", o.Name, setup)
	} else {
		i18n.Fprintf(out, "\nnext\n  cd %s\n  %s\n  ./lode strata:lay\n  ./lode run\n", o.Name, setup)
	}
	if hint := scaffold.UIHint(o.UI); hint != "" {
		i18n.Fprintf(out, "\ninterface %s: create it in ui/ with the framework's official tool\n  %s\n", o.UI, hint)
	}
	return exitOK
}

func missingFields(o scaffold.Options) []string {
	var m []string
	if o.Name == "" {
		m = append(m, i18n.T("<name>"))
	}
	if o.Lang == "" {
		m = append(m, "--lang")
	}
	if o.UI == "" {
		m = append(m, "--ui")
	}
	return m
}

func fillInteractive(p *ask.Prompter, o *scaffold.Options, askSignup bool) error {
	var err error
	if o.Name == "" {
		if o.Name, err = p.Text(i18n.T("project name"), "", scaffold.ValidateName); err != nil {
			return err
		}
	}
	if o.Lang == "" {
		if o.Lang, err = p.Choose(i18n.T("backend language"), scaffold.ShippedLangs, "go"); err != nil {
			return err
		}
	}
	if o.UI == "" {
		if o.UI, err = p.Choose(i18n.T("client interface"), scaffold.UIs, "matcho"); err != nil {
			return err
		}
	}
	if o.DB == "" {
		if o.DB, err = p.Choose(i18n.T("database (Enter: sqlite, changeable later in seha.toml)"), scaffold.DBsFor(o.Lang), scaffold.DefaultDB); err != nil {
			return err
		}
	}
	if askSignup {
		v, err := p.Choose(i18n.T("public sign-up (auth.register route)"), []string{i18n.T("no"), i18n.T("yes")}, i18n.T("no"))
		if err != nil {
			return err
		}
		o.Signup = v == i18n.T("yes")
	}
	return nil
}

func cmdDoctor(ctx context.Context, args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("seha doctor", flag.ContinueOnError)
	fs.SetOutput(errw)
	lang := fs.String("lang", "", i18n.T("language whose toolchain is required"))
	ui := fs.String("ui", "", i18n.T("planned client interface"))
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		i18n.Fprintf(errw, "seha doctor: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if *lang != "" && !scaffold.IsOneOf(*lang, scaffold.Langs) {
		i18n.Fprintf(errw, "seha doctor: unknown language %q\n", *lang)
		return exitUsage
	}

	results := checkTools(ctx, *lang, *ui)
	tw := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, i18n.T("TOOL\tSTATUS\tVERSION\tMINIMUM\tREQUIRED"))
	failed := false
	for _, r := range results {
		status, ver, req := "ok", r.Version, i18n.T("no")
		if !r.OK() {
			status = r.Problem
		}
		if ver == "" {
			ver = "-"
		}
		if r.Required {
			req = i18n.T("yes")
			if !r.OK() {
				failed = true
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Probe.Label, status, ver, r.Probe.Min, req)
	}
	tw.Flush()

	var hints []string
	for _, r := range results {
		if !r.OK() && r.Probe.Hint != "" {
			hints = append(hints, i18n.Sprintf("  %s: %s", r.Probe.Label, r.Probe.Hint))
		}
	}
	if len(hints) > 0 {
		i18n.Fprintf(out, "\ninstallation (to run yourself)\n%s\n", strings.Join(hints, "\n"))
	}
	if failed {
		return exitFail
	}
	return exitOK
}
