package ask

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestChoose(t *testing.T) {
	opts := []string{"go", "rust", "php"}
	cases := []struct {
		in, want string
	}{
		{"\n", "go"},         // default
		{"2\n", "rust"},      // number
		{"php\n", "php"},     // valeur exacte
		{"9\nx\n3\n", "php"}, // erreurs puis valeur valide
		{"rust", "rust"},     // end of input without a newline
	}
	for _, c := range cases {
		got, err := New(strings.NewReader(c.in), io.Discard).Choose("l", opts, "go")
		if err != nil || got != c.want {
			t.Errorf("entrée %q : %q, %v", c.in, got, err)
		}
	}
}

func TestChooseAborts(t *testing.T) {
	if _, err := New(strings.NewReader(""), io.Discard).Choose("l", []string{"a"}, "a"); !errors.Is(err, ErrAborted) {
		t.Errorf("EOF : %v", err)
	}
	many := strings.Repeat("zz\n", maxAttempts+1)
	if _, err := New(strings.NewReader(many), io.Discard).Choose("l", []string{"a"}, ""); !errors.Is(err, ErrAborted) {
		t.Errorf("essais épuisés : %v", err)
	}
}

func TestText(t *testing.T) {
	valid := func(s string) error {
		if s == "ok" {
			return nil
		}
		return errors.New("non")
	}
	got, err := New(strings.NewReader("bad\nok\n"), io.Discard).Text("l", "", valid)
	if err != nil || got != "ok" {
		t.Errorf("%q, %v", got, err)
	}
}
