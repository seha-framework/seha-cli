// Package ask asks closed questions on a terminal.
package ask

import (
	"bufio"
	"errors"
	"fmt"
	"github.com/seha-framework/seha-cli/internal/i18n"
	"io"
	"strconv"
	"strings"
)

// ErrAborted reports input that was interrupted or invalid too many times.
var ErrAborted = errors.New("saisie interrompue")

const maxAttempts = 5

// Prompter reads answers line by line.
type Prompter struct {
	r *bufio.Reader
	w io.Writer
}

// New returns a Prompter.
func New(r io.Reader, w io.Writer) *Prompter {
	return &Prompter{r: bufio.NewReader(r), w: w}
}

func (p *Prompter) readLine() (string, error) {
	line, err := p.r.ReadString('\n')
	line = strings.TrimSpace(line)
	if err != nil {
		if line != "" && errors.Is(err, io.EOF) {
			return line, nil
		}
		if errors.Is(err, io.EOF) {
			return "", ErrAborted
		}
		return "", err
	}
	return line, nil
}

// Choose shows a numbered list and accepts the number or the exact value.
// An empty line selects def, when def is not empty.
func (p *Prompter) Choose(label string, opts []string, def string) (string, error) {
	fmt.Fprintln(p.w, label)
	for i, o := range opts {
		mark := " "
		if o == def {
			mark = "*"
		}
		fmt.Fprintf(p.w, "  %s %d) %s\n", mark, i+1, o)
	}
	for range maxAttempts {
		i18n.Fprintf(p.w, "choice [%s]: ", def)
		line, err := p.readLine()
		if err != nil {
			return "", err
		}
		if line == "" && def != "" {
			return def, nil
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(opts) {
			return opts[n-1], nil
		}
		for _, o := range opts {
			if o == line {
				return o, nil
			}
		}
		fmt.Fprintln(p.w, i18n.T("invalid value"))
	}
	return "", ErrAborted
}

// Text asks for a free value checked by valid.
func (p *Prompter) Text(label, def string, valid func(string) error) (string, error) {
	for range maxAttempts {
		if def != "" {
			i18n.Fprintf(p.w, "%s [%s]: ", label, def)
		} else {
			i18n.Fprintf(p.w, "%s: ", label)
		}
		line, err := p.readLine()
		if err != nil {
			return "", err
		}
		if line == "" {
			line = def
		}
		if verr := valid(line); verr != nil {
			fmt.Fprintln(p.w, verr)
			continue
		}
		return line, nil
	}
	return "", ErrAborted
}
