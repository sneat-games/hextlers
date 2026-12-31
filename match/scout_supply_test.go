package match

import (
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// The free cards of the host empty the bank most often. Scouts must never ask
// it for a card that it no longer has, because a refused trade stops a game.
// specscore:verifies feature/scout#ac:classic
func TestScoutsBuyOnlyWhatTheBankHas(t *testing.T) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	short := 0
	for _, seed := range [][32]byte{{6, 7}, {8, 7}, {3, 7}} {
		table, err := OpenTableWith(selection, "expansion", 4, 13, seed, TableOptions{Classic: true, BonusCards: true})
		if err != nil {
			t.Fatal(err)
		}
		for decisions := 0; table.pos.Won == 0; decisions++ {
			if decisions == 8000 {
				t.Fatal("no winner", seed[:2])
			}
			if _, err := table.Simulate(1, true); err != nil {
				t.Fatal(seed[:2], table.pos.Turn, err)
			}
			for _, kind := range table.pos.Market.Kinds {
				if table.pos.Market.Supply[kind] == 0 {
					short++
				}
			}
		}
	}
	if short == 0 {
		t.Fatal("the bank never ran out of a kind")
	}
}
