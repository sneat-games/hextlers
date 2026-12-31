package match

import (
	"fmt"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// A live Scout has decisionSteps for one decision. Whole classic games must
// leave a tenth of them unused, so that the next rule still fits.
// specscore:verifies feature/bots#ac:safe-move
func TestScoutKeepsAReserveOfSteps(t *testing.T) {
	const allowed = decisionSteps * 9 / 10
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for mode, goal := range map[string]int{"standard": 10, "expansion": 13} {
		peak, decisions := uint64(0), 0
		for _, seed := range []byte{1, 3, 4} {
			table, err := OpenTableWith(sel, mode, 4, goal, [32]byte{seed, 4}, TableOptions{Classic: true})
			if err != nil {
				t.Fatal(err)
			}
			for table.pos.Won == 0 {
				seat := table.Awaiting(1)
				if seat == 0 {
					seat = table.pos.P
				}
				op, args := "bot", "[2,2,2]"
				if table.pos.Opening == 0 {
					op, args = "decide", fmt.Sprintf("[2,2,2,%d]", seat)
				}
				worker := thread(decisionSteps)
				call := starlark.Tuple{starlark.String(table.session.CommittedState()), starlark.String(op), starlark.String(args)}
				if _, err := starlark.Call(worker, table.session.runner, call, nil); err != nil {
					t.Fatal(mode, seed, decisions, err)
				}
				peak = max(peak, worker.ExecutionSteps())
				if decisions++; decisions > 20000 {
					t.Fatal("stuck game", mode, seed)
				}
				if err := table.ScoutTrade(seat); err != nil {
					t.Fatal(mode, seed, decisions, err)
				}
			}
			t.Log(mode, seed, "decisions so far", decisions, "peak", peak)
		}
		if peak > allowed {
			t.Fatalf("%s: a decision took %d steps, more than %d of %d", mode, peak, allowed, decisionSteps)
		}
	}
}
