package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seha-framework/seha-cli/internal/doctor"
)

func init() {
	checkTools = func(context.Context, string, string) []doctor.Result { return nil }
}

func invoke(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errw bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(""), &out, &errw)
	return code, out.String(), errw.String()
}

func TestUsage(t *testing.T) {
	if code, _, _ := invoke(t); code != exitUsage {
		t.Errorf("sans argument : %d", code)
	}
	if code, _, _ := invoke(t, "fly"); code != exitUsage {
		t.Errorf("commande inconnue : %d", code)
	}
	if code, out, _ := invoke(t, "version"); code != exitOK || !strings.HasPrefix(out, "seha ") {
		t.Errorf("version : %d %q", code, out)
	}
}

func TestNewNonInteractiveMissing(t *testing.T) {
	code, _, errs := invoke(t, "new", "billing", "--no-input")
	if code != exitUsage || !strings.Contains(errs, "--lang") {
		t.Errorf("%d %q", code, errs)
	}
}

func TestNewFlagsAfterName(t *testing.T) {
	dir := t.TempDir()
	code, out, errs := invoke(t, "new", "billing", "--lang", "go", "--ui", "react", "--db", "sqlite", "--dir", dir)
	if code != exitOK {
		t.Fatalf("%d %s", code, errs)
	}
	if !strings.Contains(out, "npm create vite@latest ui") {
		t.Errorf("indication UI absente : %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "billing", "seha.toml")); err != nil {
		t.Fatal(err)
	}
}

func TestNewInvalidValues(t *testing.T) {
	dir := t.TempDir()
	if code, _, errs := invoke(t, "new", "plain", "--lang", "go", "--ui", "none", "--dir", dir); code != 0 {
		t.Fatalf("no --db: %d %s", code, errs)
	}
	if m, _ := os.ReadFile(filepath.Join(dir, "plain", "seha.toml")); !strings.Contains(string(m), `driver = "sqlite"`) {
		t.Errorf("default database is not sqlite:\n%s", m)
	}
	code, _, _ := invoke(t, "new", "Bad_Name", "--lang", "go", "--ui", "none", "--db", "sqlite", "--dir", dir)
	if code != exitUsage {
		t.Errorf("nom invalide : %d", code)
	}
}
