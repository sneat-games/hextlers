package match

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

func TestTableTrades(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	g, err := OpenTable(sel, "standard", 4, 10, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	reject := func(n int, c Trade) {
		t.Helper()
		prev := g.session.CommittedState()
		if g.Trade(n, c) == nil || g.session.CommittedState() != prev {
			t.Fatal("illegal trade", n, c)
		}
	}
	submit := func(n int, c Trade) {
		t.Helper()
		if err := g.Trade(n, c); err != nil {
			t.Fatal(n, c, err)
		}
	}
	wood := []int{1, 0, 0, 0, 0, 0, 0, 0, 0}
	stone := []int{0, 1, 0, 0, 0, 0, 0, 0, 0}
	send := Trade{Op: "offer", Peers: []int{2, 3}, Give: wood, Take: stone}
	reply := Trade{Op: "reply", Give: wood, Take: stone}
	reject(1, send)
	for range 16 {
		if err = g.Step(0); err != nil {
			t.Fatal(err)
		}
	}
	if !g.View(1).Market.Open {
		t.Fatal("missing market")
	}
	reject(1, Trade{Op: "unknown"})
	reject(1, reply)
	reject(1, Trade{Op: "offer", Peers: []int{1, 2, 3, 4}})
	reject(2, send)
	if g.ScoutTrade(3) == nil {
		t.Fatal("Scout acted for unauthorized seat")
	}
	submit(1, send)
	if g.View(4).Market.Offer != nil || g.View(2).Market.Offer == nil || g.Awaiting(1) != 2 {
		t.Fatal("offer audience")
	}
	reject(4, reply)
	reject(3, Trade{Op: "reply", Peer: 2, Give: wood, Take: stone})
	submit(2, reply)
	reject(2, reply)
	if len(g.View(3).Market.Offer.Replies) != 0 || len(g.View(3).Market.Offer.Peers) != 1 || len(g.View(2).Market.Offer.Replies) != 1 || len(g.View(1).Market.Offer.Replies) != 1 {
		t.Fatal("reply audience")
	}
	submit(3, Trade{Op: "pass"})
	if g.Awaiting(1) != 0 {
		t.Fatal("still pending")
	}
	accept := Trade{Op: "accept", Peer: 2}
	reject(2, accept)
	before := g.View(1)
	submit(1, accept)
	after := g.View(1)
	if after.Hand[0] != before.Hand[0]-1 || after.Hand[1] != before.Hand[1]+1 || len(g.View(4).Trades) != 1 || !slices.Equal(g.View(4).Trades[0].Take, stone) {
		t.Fatal("settlement")
	}
	reject(1, accept)
	submit(1, Trade{Op: "offer", Peers: []int{4}, Give: make([]int, 9), Take: stone, Flex: []int{1, 0}})
	submit(1, Trade{Op: "cancel"})
	if g.View(4).Market.Offer != nil {
		t.Fatal("stale offer")
	}
	// Fund a single bank lot without coupling the test to terrain income.
	marketFixture(t, &g.session, map[string]any{"bank": [][]int{{}, {8, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}}})
	pay := make([]int, 9)
	pay[0] = after.Market.Rates[0]
	submit(1, Trade{Op: "bank", Give: pay, Take: stone})
	if g.View(1).Hand[0] != 8-pay[0] || len(g.View(4).Trades) != 2 || g.View(4).Trades[1].Peer != 0 {
		t.Fatal("bank settlement")
	}
}

func TestPublicCardView(t *testing.T) {
	g := &Table{}
	if err := g.read(`{"p":2,"bank":[[],[1],[2]],"merchant":3,"merchantSeat":1,"revealed":[[],["charter"],[]],"progressPlayed":"steer","progressPhase":"inspection","progress":{"hands":[[],["hidden"],[]],"decks":[[1]]},"menu":[["secret"]]}`); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		v := g.View(i)
		if v.P != 2 || v.Phase != "inspection" || v.ProgressPlayed != "steer" || v.Merchant != 3 || v.MerchantSeat != 1 || v.Revealed[1][0] != "charter" || (i == 2) != (len(v.Menu) > 0) || (i == 1) != (len(v.ProgressCards) > 0) {
			t.Fatal("wrong visibility", i)
		}
	}
	var raw map[string]any
	data, _ := json.Marshal(g.View(0))
	_ = json.Unmarshal(data, &raw)
	if raw["Progress"] != nil || raw["ProgressRandom"] != nil {
		t.Fatal("authority state escaped")
	}
}

func TestScoutCanReplyOutOfOrder(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	g, err := OpenTable(sel, "standard", 4, 10, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	reject := func(n int) {
		t.Helper()
		prev := g.session.CommittedState()
		if g.ScoutTrade(n) == nil || g.session.CommittedState() != prev {
			t.Fatal("unexpected Scout decision", n)
		}
	}
	reject(2)
	for range 16 {
		if err = g.Step(0); err != nil {
			t.Fatal(err)
		}
	}
	offer := Trade{Op: "offer", Peers: []int{3, 2}, Give: []int{1, 0, 0, 0, 0, 0, 0, 0, 0}, Take: []int{0, 1, 0, 0, 0, 0, 0, 0, 0}}
	if err = g.Trade(1, offer); err != nil {
		t.Fatal(err)
	}
	reject(0)
	reject(4)
	reject(5)
	if err = g.ScoutTrade(2); err != nil {
		t.Fatal("second invitee could not answer first", err)
	}
	reject(2)
	if g.Awaiting(1) != 3 || len(g.View(3).Market.Offer.Replies) != 0 {
		t.Fatal("other recipient's reply changed")
	}
	if err = g.ScoutTrade(3); err != nil || g.Awaiting(1) != 0 {
		t.Fatal("first invitee", err)
	}
}

func TestPublicDiscardAndCombinedTotals(t *testing.T) {
	g := &Table{}
	if err := g.read(`{"p":2,"die":7,"discard":5,"bank":[[],[1,2,0,0,1,0],[4,2,0,0,1,0]],"goods":[[],[1,1,0],[1,1,2]],"stock":[0,13,12],"cards":[0,1,3],"menu":[["discard",0]]}`); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		v := g.View(i)
		raw, _ := json.Marshal(v)
		var public struct{ HandTotals []int }
		if err := json.Unmarshal(raw, &public); err != nil || !slices.Equal(public.HandTotals, []int{0, 6, 11}) || v.Phase != "discard" || v.P != 2 {
			t.Fatal("missing public discard facts", i, public.HandTotals, v.Phase)
		}
		if i != 2 && (v.Discard != 0 || len(v.Menu) != 0) {
			t.Fatal("private debt or menu leaked")
		}
		if i == 2 && (v.Discard != 5 || len(v.Menu) != 1) {
			t.Fatal("missing private response")
		}
	}
}
