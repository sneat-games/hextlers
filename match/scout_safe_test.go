package match

import (
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// A Scout that never finds a decision. It uses up every step.
const endlessScout = `
def endless():
    for a in range(1000):
        for b in range(1000):
            pass
    return 0
def choose(menu, level, risk, aggression, pending=False, board=None):
    return endless()
def trade(view, level, risk, aggression):
    return endless()
`

// specscore:verifies feature/bots#ac:safe-move
func TestScoutWithoutADecisionPlaysTheSafeMove(t *testing.T) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	table, err := OpenTableWith(selection, "standard", 2, 10, [32]byte{5}, TableOptions{Classic: true})
	if err != nil {
		t.Fatal(err)
	}
	endless, err := bind(selection, endlessScout, bridge)
	if err != nil {
		t.Fatal(err)
	}
	scout := table.session.runner
	table.session.runner = endless.runner
	if table.Scout() == nil || table.ScoutTrade(table.pos.P) == nil {
		t.Fatal("a simulation must report the failure")
	}
	before := table.session.CommittedState()
	if table.PlayScout(3-table.pos.P, false) == nil || table.session.CommittedState() != before {
		t.Fatal("a seat that is not on turn moved")
	}
	// Placement and ten turns of safe moves.
	for steps := 0; table.pos.Turn < 10; steps++ {
		if err := table.PlayScout(table.pos.P, steps%2 == 0); err != nil || steps > 200 {
			t.Fatal(steps, err)
		}
	}
	// Play on until a working Scout makes an offer, then let both fail.
	table.session.runner = scout
	for steps := 0; table.pos.Market.Offer == nil; steps++ {
		if err := table.PlayScout(table.pos.P, true); err != nil || steps > 2000 || table.pos.Won != 0 {
			t.Fatal(steps, err)
		}
	}
	table.session.runner = endless.runner
	peer := table.Awaiting(1)
	if err := table.PlayScout(peer, true); err != nil || table.Awaiting(1) != 0 {
		t.Fatal("the invited Scout did not decline", err)
	}
	if err := table.PlayScout(table.pos.P, true); err != nil || table.pos.Market.Offer != nil {
		t.Fatal("the active Scout did not withdraw", err)
	}
}
