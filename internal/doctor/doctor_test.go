package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAtLeast(t *testing.T) {
	cases := []struct {
		v, min string
		want   bool
	}{
		{"1.27.1", "1.24", true},
		{"1.24", "1.24", true},
		{"1.23.9", "1.24", false},
		{"3.9.6", "3.12", false},
		{"3.13.0", "3.12", true},
		{"10.0.0", "9.9", true},
	}
	for _, c := range cases {
		if got := AtLeast(c.v, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v", c.v, c.min, got)
		}
	}
}

// simulated machine: recent go, python too old, php without sodium, no cargo.
func fakeEnv() (Runner, Lookup) {
	outputs := map[string]string{
		"git --version":    "git version 2.54.0 (Apple Git-157)",
		"go version":       "go version go1.27.1 darwin/arm64",
		"node --version":   "v26.13.1",
		"docker --version": "Docker version 29.9.2, build a82e528",
	}
	run := func(_ context.Context, bin string, args ...string) (string, error) {
		switch bin {
		case "php":
			if args[1] == "echo PHP_VERSION;" {
				return "8.5.12", nil
			}
			return "ko", nil
		case "python3":
			return "3.8.10\n", nil
		}
		if out, ok := outputs[bin+" "+strings.Join(args, " ")]; ok {
			return out, nil
		}
		return "", errors.New("inattendu")
	}
	look := func(bin string) (string, error) {
		if bin == "cargo" {
			return "", errors.New("absent")
		}
		return "/usr/bin/" + bin, nil
	}
	return run, look
}

func byID(rs []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range rs {
		m[r.Probe.ID] = r
	}
	return m
}

func TestCheck(t *testing.T) {
	run, look := fakeEnv()
	rs := byID(Check(context.Background(), "go", "vue", run, look))

	if r := rs["go"]; !r.OK() || !r.Required || r.Version != "1.27.1" {
		t.Errorf("go : %+v", r)
	}
	if r := rs["node"]; !r.Required || !r.OK() {
		t.Errorf("node doit être requis pour vue : %+v", r)
	}
	if r := rs["rust"]; r.Found || r.Problem != "missing" || r.Required {
		t.Errorf("cargo : %+v", r)
	}
	if r := rs["python"]; r.Problem != "too old" {
		t.Errorf("python : %+v", r)
	}
	if r := rs["php"]; r.OK() || !strings.Contains(r.Problem, "sodium") {
		t.Errorf("php : %+v", r)
	}
	if r := rs["git"]; !r.Required || !r.OK() {
		t.Errorf("git : %+v", r)
	}
}
