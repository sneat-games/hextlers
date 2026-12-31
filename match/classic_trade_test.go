package match

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// classicMarket plays a classic game with Scout until seat one can trade and
// both others hold a card.
func classicMarket(t *testing.T, mode string) *Table {
	t.Helper()
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for seed := range byte(20) {
		table, err := OpenTableWith(selection, mode, 3, 13, [32]byte{seed}, TableOptions{Classic: true, BonusCards: true})
		if err != nil {
			t.Fatal(err)
		}
		if !table.View(0).BonusCards {
			t.Fatal("the view does not name the bonus cards")
		}
		for table.pos.Opening != 0 || table.pos.Before {
			if err := table.Scout(); err != nil {
				t.Fatal(err)
			}
		}
		p := &table.pos
		if p.marketOpen() && p.P == 1 && firstCard(p.Bank[2]) >= 0 && firstCard(p.Bank[3]) >= 0 {
			return table
		}
	}
	t.Fatal("no open market")
	return nil
}

func firstCard(hand []int) int {
	for kind, n := range hand {
		if n > 0 {
			return kind
		}
	}
	return -1
}

func lot(kind, n int) []int {
	cards := make([]int, 9)
	cards[kind] = n
	return cards
}

// proposal asks for one card of another kind and pays one that the seat holds.
func proposal(table *Table, seat int) Trade {
	pay := firstCard(table.pos.Bank[seat])
	want := 0
	if pay == 0 {
		want = 1
	}
	return Trade{Op: "propose", Give: lot(want, 1), Take: lot(pay, 1)}
}

// specscore:verifies feature/local-match#ac:proposals
func TestClassicProposals(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		table := classicMarket(t, mode)
		second, third := proposal(table, 2), proposal(table, 3)
		if err := table.Trade(1, second); !errors.Is(err, errTrade) {
			t.Fatal("the active player proposed to itself", err)
		}
		for seat, trade := range map[int]Trade{2: second, 3: third} {
			if err := table.Trade(seat, trade); err != nil {
				t.Fatal(seat, err)
			}
		}
		active := table.View(1).Market
		if active.Offer == nil || !active.Offer.Proposed || len(active.Offer.Replies) != 2 || fmt.Sprint(active.Proposed) != "[0 0 1 1]" {
			t.Fatal("the active player does not see both proposals", active)
		}
		// A proposer sees only its own terms, whoever came first.
		for seat, trade := range map[int]Trade{2: second, 3: third} {
			offer := table.View(seat).Market.Offer
			want := &Offer{Give: trade.Give, Take: trade.Take, Peers: []int{seat}, Replies: map[int][][]int{seat: {trade.Give, trade.Take}}, Proposed: true}
			if !reflect.DeepEqual(offer, want) {
				t.Fatalf("seat %d sees %+v, want %+v", seat, offer, want)
			}
		}
		if table.View(0).Market.Offer != nil {
			t.Fatal("a bystander sees a proposal")
		}
		if err := table.Trade(3, Trade{Op: "pass"}); err != nil {
			t.Fatal(err)
		}
		// Scout answers a proposal to its seat like any complete offer.
		scout := *table
		if err := scout.ScoutTrade(1); err != nil || scout.pos.Market.Offer != nil {
			t.Fatal("Scout left the proposal open", err)
		}
		if err := table.Trade(1, Trade{Op: "cancel"}); err != nil {
			t.Fatal(err)
		}
	}
}

// specscore:verifies feature/local-match#ac:bank
func TestClassicSupplyIsCoarse(t *testing.T) {
	table := classicMarket(t, "expansion")
	for seat := range 4 {
		supply := table.View(seat).Market.Supply
		if len(supply) != 9 {
			t.Fatal("missing supply", seat, supply)
		}
		for _, n := range supply {
			if n < 0 || n > 3 {
				t.Fatal("the supply tells an exact number", supply)
			}
		}
	}
	if shortage := table.View(0).Shortage; shortage == nil || len(shortage) != 0 {
		t.Fatal("the roll should name no shortage", shortage)
	}
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	earlier, err := OpenTable(selection, "expansion", 3, 13, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if view := earlier.View(1); view.Market.Supply != nil || view.Market.Proposed != nil || view.LostCities != nil || view.Shortage != nil {
		t.Fatal("an earlier game shows classic fields")
	}
}

// A strategy that never answers offers must not stop the game either.
func TestSilentStrategyDeclinesProposals(t *testing.T) {
	const silent = `
def choose(menu, level, risk, aggression, pending=False, board=None):
    return 0
def trade(view, level, risk, aggression):
    return None
`
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	table, err := OpenTableWith(selection, "expansion", 3, 13, [32]byte{1}, TableOptions{Classic: true, StartingCards: BothNamed, Strategy: silent})
	if err != nil {
		t.Fatal(err)
	}
	for !table.pos.marketOpen() {
		if err := table.Scout(); err != nil {
			t.Fatal(err)
		}
	}
	proposer := table.pos.P%3 + 1
	for name, decide := range map[string]func() error{"bank": table.Scout, "trade": func() error { return table.ScoutTrade(table.pos.P) }} {
		if err := table.Trade(proposer, proposal(table, proposer)); err != nil {
			t.Fatal(name, err)
		}
		if err := decide(); err != nil || table.pos.Market.Offer != nil {
			t.Fatal(name, "the proposal stayed open", err)
		}
	}
	if err := table.Scout(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenTableWith(selection, "standard", 3, 10, [32]byte{1}, TableOptions{BonusCards: true}); err == nil {
		t.Fatal("bonus cards without the classic rules")
	}
}
