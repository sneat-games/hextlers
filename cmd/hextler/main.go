// Command hextler plays local matches and checks trusted rule packs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/sneat-games/hextlers/packs"
)

var exit = os.Exit

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "hextler:", visible(err.Error()))
		exit(1)
	}
}

// visible writes out characters that could control the terminal. Rules from a
// folder choose their own words, also in error messages. Further lines are
// indented, so that none looks like one of ours.
func visible(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n':
			b.WriteString("\n    ")
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r > 0xffff:
			_, _ = fmt.Fprintf(&b, "\\U%08x", r)
		default:
			_, _ = fmt.Fprintf(&b, "\\u%04x", r)
		}
	}
	return b.String()
}

func run(args []string, w io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "play", "simulate", "serve":
			return local(context.Background(), args, os.Stdin, w)
		}
	}
	if len(args) > 0 && args[0] == "test-cards" {
		if len(args) != 3 {
			return fmt.Errorf("usage: hextler test-cards PACK_DIRECTORY CASES.json")
		}
		report, err := packs.TestCards(args[1], args[2])
		if err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(report)
	}
	if len(args) > 0 && args[0] == "lint-cards" {
		if len(args) != 2 {
			return fmt.Errorf("usage: hextler lint-cards PACK_DIRECTORY")
		}
		report, err := packs.LintCards(args[1])
		if err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(report)
	}
	ids := packs.Default
	if len(args) > 0 && strings.HasPrefix(args[0], "--packs=") {
		ids = strings.TrimPrefix(args[0], "--packs=")
		args = args[1:]
	}
	s, err := packs.Compose(ids)
	if err != nil {
		return err
	}
	var result any
	switch {
	case len(args) == 1 && args[0] == "compose":
		result = s.Describe()
	case len(args) == 1 && args[0] == "validate":
		result, err = s.Validate("attack") // Preserve the original single-rule CLI.
	case len(args) == 2 && args[0] == "validate" && args[1] == "all":
		result, err = s.ValidateAll()
	case len(args) == 2 && args[0] == "validate":
		result, err = s.Validate(args[1])
	case len(args) >= 2 && args[0] == "discover":
		result, err = s.Discover(args[1], args[2:])
	case len(args) > 0:
		result, err = s.Execute(args[0], args[1:])
	default:
		return fmt.Errorf("usage: hextler play | simulate | serve | lint-cards PACK_DIRECTORY | test-cards PACK_DIRECTORY CASES.json | [--packs=ID,...] compose | validate [ACTION|all] | [discover] ACTION FACTS... SLOT")
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(result)
}
