// Package doctor detects the toolchains installed on the machine.
//
// No command goes through a shell: binary and arguments are fixed.
// Nothing is installed automatically; only hints are given.
package doctor

import (
	"context"
	"github.com/seha-framework/seha-cli/internal/i18n"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Runner runs a binary and returns its combined output.
type Runner func(ctx context.Context, bin string, args ...string) (string, error)

// Lookup resolves a binary in PATH.
type Lookup func(bin string) (string, error)

// Extra is an additional check (extension, capability).
type Extra struct {
	Label string
	Args  []string
	Want  string
}

// Probe describes a tool to detect.
type Probe struct {
	ID      string
	Label   string
	Bin     string
	Args    []string
	Pattern *regexp.Regexp
	Min     string
	Hint    string
	Extra   *Extra
}

// Result is the observed state of a tool.
type Result struct {
	Probe    Probe
	Required bool
	Found    bool
	Version  string
	Problem  string
}

// OK reports that the tool is present and recent enough.
func (r Result) OK() bool { return r.Found && r.Problem == "" }

const probeTimeout = 5 * time.Second

// ExecRunner runs the binary, with a timeout.
func ExecRunner(ctx context.Context, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	return string(out), err
}

// Probes returns the ordered list of known tools.
func Probes() []Probe {
	return []Probe{
		{ID: "git", Label: "git", Bin: "git", Args: []string{"--version"},
			Pattern: regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`), Min: "2.30",
			Hint: "xcode-select --install"},
		{ID: "go", Label: "go", Bin: "go", Args: []string{"version"},
			Pattern: regexp.MustCompile(`go(\d+\.\d+(?:\.\d+)?)`), Min: "1.26",
			Hint: "brew install go"},
		{ID: "rust", Label: "cargo", Bin: "cargo", Args: []string{"--version"},
			Pattern: regexp.MustCompile(`cargo (\d+\.\d+\.\d+)`), Min: "1.85",
			Hint: "curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh"},
		{ID: "php", Label: "php", Bin: "php", Args: []string{"-r", "echo PHP_VERSION;"},
			Pattern: regexp.MustCompile(`^(\d+\.\d+\.\d+)`), Min: "8.3",
			Hint: "brew install php",
			Extra: &Extra{
				Label: i18n.T("sodium extension or Argon2id missing"),
				Args:  []string{"-r", `echo (extension_loaded("sodium") && defined("PASSWORD_ARGON2ID")) ? "ok" : "ko";`},
				Want:  "ok",
			}},
		{ID: "python", Label: "python3", Bin: "python3",
			Args:    []string{"-c", "import sys; print('%d.%d.%d' % sys.version_info[:3])"},
			Pattern: regexp.MustCompile(`^(\d+\.\d+\.\d+)`), Min: "3.9",
			Hint: "brew install uv && uv python install 3.13"},
		{ID: "node", Label: "node", Bin: "node", Args: []string{"--version"},
			Pattern: regexp.MustCompile(`v(\d+\.\d+\.\d+)`), Min: "22.0",
			Hint: "brew install node"},
		{ID: "docker", Label: "docker", Bin: "docker", Args: []string{"--version"},
			Pattern: regexp.MustCompile(`(\d+\.\d+\.\d+)`), Min: "24.0",
			Hint: "https://docs.docker.com/desktop/"},
	}
}

// required returns the tools needed for a language and a client interface.
func required(lang, ui string) map[string]bool {
	req := map[string]bool{"git": true}
	if lang != "" {
		req[lang] = true
		// Every project has a Go gateway, whatever the language of its units.
		req["go"] = true
	}
	switch ui {
	case "vue", "react", "svelte":
		req["node"] = true
	}
	return req
}

// Check inspects every known tool.
func Check(ctx context.Context, lang, ui string, run Runner, look Lookup) []Result {
	req := required(lang, ui)
	probes := Probes()
	results := make([]Result, 0, len(probes))
	for _, p := range probes {
		results = append(results, inspect(ctx, p, req[p.ID], run, look))
	}
	return results
}

func inspect(ctx context.Context, p Probe, req bool, run Runner, look Lookup) Result {
	r := Result{Probe: p, Required: req}
	if _, err := look(p.Bin); err != nil {
		r.Problem = i18n.T("missing")
		return r
	}
	r.Found = true
	out, err := run(ctx, p.Bin, p.Args...)
	if err != nil {
		r.Problem = i18n.T("failed to run")
		return r
	}
	m := p.Pattern.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		r.Problem = i18n.T("unreadable version")
		return r
	}
	r.Version = m[1]
	if !AtLeast(r.Version, p.Min) {
		r.Problem = i18n.T("too old")
		return r
	}
	if p.Extra != nil {
		got, err := run(ctx, p.Bin, p.Extra.Args...)
		if err != nil || strings.TrimSpace(got) != p.Extra.Want {
			r.Problem = p.Extra.Label
		}
	}
	return r
}

func parse(v string) [3]int {
	var n [3]int
	for i, part := range strings.SplitN(v, ".", 3) {
		x, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		n[i] = x
	}
	return n
}

// AtLeast compares two numeric versions "major.minor[.patch]".
func AtLeast(v, min string) bool {
	a, b := parse(v), parse(min)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return true
}
