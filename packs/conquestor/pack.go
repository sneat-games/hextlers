// Package conquestor preserves the M1 Go API on the default pack selection.
// New clients should retain their own packs.Selection for the match.
package conquestor

import (
	"github.com/sneat-games/hextlers/engine"
	"github.com/sneat-games/hextlers/packs"
)

// A broken embedded default is a build defect. Match-specific selection
// failures use packs.Compose and return an error before execution.
var baseline = mustCompose(packs.Default)

func mustCompose(ids string) packs.Selection {
	s, err := packs.Compose(ids)
	if err != nil {
		panic(err)
	}
	return s
}

// specscore:references feature/conquestor-attack#req:declare
func Attack(args []string) (engine.Result, error) {
	return baseline.Execute("attack", args)
}

// Declarations handles an unscoped event list from any bundled attack rule.
// Prefer Selection.Count when the original match selection is known.
func Declarations(events []engine.Event) int {
	return packs.CountKnown("conquestor.declarations", events)
}
