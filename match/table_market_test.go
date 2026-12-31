package match

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

func scoutTableAction(t *testing.T, g *Table, action int) (int, string) {
	t.Helper()
	// Give invitations deterministic timing: service the first unanswered
	// responder before letting the active seat resolve the offer.
	seat := g.Awaiting(1)
	if seat == 0 {
		seat = g.pos.P
	}
	decision, err := g.scoutDecision("decide", seat)
	if err != nil {
		t.Fatalf("action %d turn %d seat %d: choosing: %v", action, g.pos.Turn, seat, err)
	}
	if err := g.ScoutTrade(seat); err != nil {
		t.Fatalf("action %d turn %d seat %d: applying %s: %v", action, g.pos.Turn, seat, decision, err)
	}
	return seat, decision
}

func nativeSnapshot(t *testing.T, g *Table) string {
	t.Helper()
	if g.session.native == nil {
		t.Fatal("expected native state")
	}
	state, err := encodeValue(thread(transitionSteps), g.session.native)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func openOracleTable(sel packs.Selection, strategy, mode string, seats, goal int, seed [32]byte) (*Table, error) {
	session, err := bindAdapter(sel, strategy, bridge, false)
	if err != nil {
		return nil, err
	}
	return startTable(sel, mode, seats, goal, seed, *session, BothStartingCards)
}

func TestScoutNativeStateIsCanonicalAndTransactional(t *testing.T) {
	value := starlark.NewDict(2)
	child := starlark.NewList([]starlark.Value{starlark.MakeInt(1)})
	_ = value.SetKey(starlark.String("z"), child)
	_ = value.SetKey(starlark.String("a"), starlark.Tuple{child})
	copy, err := copySnapshot(value)
	if err != nil {
		t.Fatal(err)
	}
	if got := copy.String(); got != `{"a": [[1]], "z": [1]}` {
		t.Fatal("state was not canonicalized", got)
	}
	if err := child.SetIndex(0, starlark.MakeInt(2)); err != nil || copy.String() != `{"a": [[1]], "z": [1]}` {
		t.Fatal("copy shared a nested mutable value", err)
	}
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	g, err := OpenTable(selection, "standard", 4, 10, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	before, random := nativeSnapshot(t, g), g.random
	if err := g.apply("step", strings.Repeat("1", 129)); err == nil {
		t.Fatal("headless runner accepted an oversize argument")
	}
	failure := errors.New("test rule failure after mutation")
	g.session.runner = starlark.NewBuiltin("mutate", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		state := args[0].(nativeInput).Value.(*starlark.Dict)
		if err := state.SetKey(starlark.String("won"), starlark.MakeInt(4)); err != nil {
			return nil, err
		}
		return nil, failure
	})
	if err := g.apply("step", "0"); !errors.Is(err, failure) {
		t.Fatal("expected the writable transaction to fail after mutation", err)
	}
	if result, err := g.Simulate(1, true); err == nil || result.Decisions != 0 {
		t.Fatal("read-only decision could mutate committed state", result, err)
	}
	if nativeSnapshot(t, g) != before || g.random != random {
		t.Fatal("failed decision or transition changed the committed state or RNG")
	}
}

// specscore:verifies feature/scout#ac:market
func TestSeededScoutTablesReproduceGames(t *testing.T) {
	for _, profile := range []struct {
		mode string
		goal int
	}{{"standard", 10}, {"expansion", 13}} {
		t.Run(profile.mode, func(t *testing.T) {
			t.Parallel()
			selection, err := packs.Compose("standard,cities-and-knights")
			if err != nil {
				t.Fatal(err)
			}
			open := func(seed [32]byte, native bool) *Table {
				t.Helper()
				start := OpenTable
				if !native {
					start = func(selection packs.Selection, mode string, seats, goal int, seed [32]byte) (*Table, error) {
						return openOracleTable(selection, bot, mode, seats, goal, seed)
					}
				}
				table, err := start(selection, profile.mode, 4, profile.goal, seed)
				if err != nil {
					t.Fatal(err)
				}
				return table
			}
			first, second, control := open([32]byte{1}, false), open([32]byte{1}, true), open([32]byte{2}, false)
			if first.session.CommittedState() != nativeSnapshot(t, second) {
				t.Fatal("same seed produced different openings")
			}
			var offers, replies int
			diceDiffer := false
			for action := 1; action <= 3000; action++ {
				responder := first.Awaiting(1)
				firstSeat, firstDecision := scoutTableAction(t, first, action)
				secondSeat, secondDecision := scoutTableAction(t, second, action)
				if firstSeat != secondSeat || firstDecision != secondDecision {
					t.Fatalf("action %d: Scout decisions diverged: seat %d chose %s; seat %d chose %s", action, firstSeat, firstDecision, secondSeat, secondDecision)
				}
				if first.session.CommittedState() != nativeSnapshot(t, second) {
					t.Fatalf("action %d turn %d seat %d after %s: committed states diverged", action, first.pos.Turn, firstSeat, firstDecision)
				}
				if !reflect.DeepEqual(first.log, second.log) {
					t.Fatalf("action %d turn %d seat %d after %s: trade logs diverged", action, first.pos.Turn, firstSeat, firstDecision)
				}
				if responder != 0 {
					replies++
				}
				if responder == 0 && first.pos.Market.Offer != nil && len(first.pos.Market.Offer.Replies) == 0 {
					offers++
				}
				if !diceDiffer && control.pos.Won == 0 {
					scoutTableAction(t, control, action)
					diceDiffer = len(first.pos.Dice) > 0 && len(control.pos.Dice) > 0 && !slices.Equal(first.pos.Dice, control.pos.Dice)
				}
				if first.pos.Won != 0 {
					if first.pos.Won != second.pos.Won || offers == 0 || replies == 0 || !diceDiffer {
						t.Fatalf("outcome after action %d: winners %d and %d, offers %d, replies %d, different control dice %t", action, first.pos.Won, second.pos.Won, offers, replies, diceDiffer)
					}
					if first.random != second.random {
						t.Fatalf("action %d: normal and headless runners consumed different random streams", action)
					}
					t.Logf("winner %d after %d actions, %d peer offers and %d replies", first.pos.Won, action, offers, replies)
					return
				}
			}
			t.Fatalf("bot-only game did not finish in 3000 actions; turn %d, scores %v", first.pos.Turn, first.pos.Score)
		})
	}
}

func BenchmarkFourScoutGames(b *testing.B) {
	for _, profile := range []struct {
		mode string
		goal int
	}{{"standard", 10}, {"expansion", 13}} {
		b.Run(profile.mode, func(b *testing.B) {
			selection, err := packs.Compose("standard,cities-and-knights")
			if err != nil {
				b.Fatal(err)
			}
			var actions, offers int
			for iteration := uint64(1); b.Loop(); iteration++ {
				var seed [32]byte
				binary.LittleEndian.PutUint64(seed[:], iteration)
				game, err := simulateScouts(selection, profile.mode, 4, profile.goal, 3000, seed)
				if err != nil {
					b.Fatal(err)
				}
				if game.Winner == 0 {
					b.Fatalf("seed %d did not finish in 3000 actions; scores %v", iteration, game.Score)
				}
				actions += game.Decisions
				offers += game.PeerOffers
			}
			b.ReportMetric(float64(actions)/float64(b.N), "actions/game")
			b.ReportMetric(float64(offers)/float64(b.N), "offers/game")
		})
	}
}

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
