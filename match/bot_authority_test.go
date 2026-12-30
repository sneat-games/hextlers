package match

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

func TestTableRejectsBotDecisionsOutsideItsRole(t *testing.T) {
	const wood = "[1,0,0,0,0,0,0,0,0]"
	const stone = "[0,1,0,0,0,0,0,0,0]"
	for _, scenario := range []struct {
		name, decision string
		seat           int
		offer          bool
	}{
		{"bank-only-peer-offer", "[\"offer\",rev," + wood + "," + stone + ",[2]]", 0, false},
		{"active-peer-pass", "[\"pass\",rev,2]", 1, false},
		{"responder-active-choice", "0", 2, true},
		{"responder-active-cancel", "[\"cancel\",rev]", 2, true},
		{"responder-other-seat-pass", "[\"pass\",rev,3]", 2, true},
		{"responder-other-seat-reply", "[\"reply\",rev,3," + wood + "," + stone + "]", 2, true},
		{"responder-missing-seat", "[\"pass\",rev]", 2, true},
		{"unknown-command", "[\"unsupported\",rev]", 1, false},
		{"missing-header", "[]", 1, false},
		{"non-string-command", "[0,rev]", 1, false},
		{"oversize-command", "[\"bank\",rev,[0]*140,[0]*9]", 0, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			table := tradeBotTable(t, scenario.decision)
			if scenario.offer {
				submitBotTestOffer(t, table)
			}
			before, rng := table.session.CommittedState(), table.random
			view, events := table.View(0), table.RuleEvents()
			var err error
			if scenario.seat == 0 {
				err = table.Scout()
			} else {
				err = table.ScoutTrade(scenario.seat)
			}
			if err == nil {
				t.Fatalf("committed %s for seat %d", scenario.decision, scenario.seat)
			}
			if table.session.CommittedState() != before || table.random != rng ||
				!reflect.DeepEqual(table.View(0), view) || !reflect.DeepEqual(table.RuleEvents(), events) {
				t.Fatal("a rejected action changed state, random draws, trades or events")
			}
		})
	}
}

func TestTableSettlesCustomBotBankTrade(t *testing.T) {
	table := tradeBotTable(t, "[\"bank\",rev,[view[\"market\"][\"rates\"][0]]+[0]*8,[0,1]+[0]*7]")
	rate := table.View(1).Market.Rates[0]
	marketFixture(t, &table.session, map[string]any{"bank": [][]int{
		{}, {8, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1},
	}})
	if err := table.Scout(); err != nil {
		t.Fatal("custom bank trade failed", err)
	}
	view := table.View(1)
	if view.Hand[0] != 8-rate || view.Hand[1] != 2 || len(view.Trades) != 1 || view.Trades[0].Peer != 0 {
		t.Fatalf("wrong bank settlement: hand %v, trades %+v", view.Hand, view.Trades)
	}
}

func TestTableSettlesCustomBotCounter(t *testing.T) {
	table := tradeBotTable(t, "[\"reply\",rev,view[\"seat\"],[2,0,0,0,0,0,0,0,0],[0,1,0,0,0,0,0,0,0]]")
	marketFixture(t, &table.session, map[string]any{"bank": [][]int{
		{}, {4, 1, 1, 0, 1, 1}, {1, 4, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1},
	}})
	submitBotTestOffer(t, table)
	if err := table.ScoutTrade(3); err != nil {
		t.Fatal("seat three's own counter failed", err)
	}
	if table.Awaiting(1) != 2 || table.View(2).Market.Offer == nil || len(table.View(2).Market.Offer.Replies) != 0 {
		t.Fatal("counter modified another invitee's position")
	}
	if err := table.Trade(2, Trade{Op: "pass"}); err != nil {
		t.Fatal(err)
	}
	if err := table.Trade(1, Trade{Op: "accept", Peer: 3}); err != nil {
		t.Fatal("active seat could not accept custom counter", err)
	}
	trades := table.View(1).Trades
	if len(trades) != 1 || trades[0].Peer != 3 || trades[0].Give[0] != 2 || trades[0].Take[1] != 1 {
		t.Fatalf("wrong counter settlement: %+v", trades)
	}
}

func tradeBotTable(t *testing.T, decision string) *Table {
	t.Helper()
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	strategy := fmt.Sprintf("def choose(menu, level, risk, aggression, pending=False, board=None): return 0\n"+
		"def trade(view, level, risk, aggression):\n    rev = view[\"market\"][\"rev\"]\n    return %s\n", decision)
	table, err := OpenTableWithBot(selection, "standard", 4, 10, [32]byte{1}, strategy)
	if err != nil {
		t.Fatal(err)
	}
	for table.View(0).Opening > 0 {
		if err := table.Step(0); err != nil {
			t.Fatal("opening", err)
		}
	}
	if v := table.View(1); v.P != 1 || !v.Market.Open {
		t.Fatalf("trade window missing: active %d, market %+v", v.P, v.Market)
	}
	return table
}

func submitBotTestOffer(t *testing.T, table *Table) {
	t.Helper()
	if err := table.Trade(1, Trade{
		Op: "offer", Peers: []int{2, 3}, Give: []int{1, 0, 0, 0, 0, 0, 0, 0, 0}, Take: []int{0, 1, 0, 0, 0, 0, 0, 0, 0},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBotScratchMatchesJSONRunner(t *testing.T) {
	const strategy = `
def choose(menu, level, risk, aggression, pending=False, board=None):
    if len(menu) > 1:
        menu[0][0] = "scratch"
        menu.pop()
    return len(menu) - 1
def trade(view, level, risk, aggression):
    return None
`
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	const mode, seats, goal = "standard", 2, 4
	seed := [32]byte{1}
	native, err := OpenTableWithBot(selection, mode, seats, goal, seed, strategy)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := openOracleTable(selection, strategy, mode, seats, goal, seed)
	if err != nil {
		t.Fatal(err)
	}
	before, rng := native.session.CommittedState(), native.random
	want, err := oracle.scoutDecision("bankbot", 1)
	if err != nil || want == "" {
		t.Fatal("JSON choice", want, err)
	}
	for range 2 {
		got, err := native.scoutDecision("bankbot", 1)
		if err != nil || got != want {
			t.Fatalf("native choice %q (%v), JSON choice %q", got, err, want)
		}
	}
	if native.session.CommittedState() != before || native.random != rng {
		t.Fatal("bot scratch data reached committed state")
	}
	if err := native.Scout(); err != nil {
		t.Fatal("applying native choice", err)
	}
	if err := oracle.Scout(); err != nil || native.session.CommittedState() != oracle.session.CommittedState() || native.random != oracle.random {
		t.Fatal("scratch calculation changed replay", err)
	}
}

func TestAdapterScratchMatchesJSONRunner(t *testing.T) {
	const src = `
def invoke(raw, op, data):
    state = json.decode(raw)
    if op in ("bot", "decide", "bankbot", "progress-number-tiles"):
        state["items"].append(1)
        state["privateScratch"] = state["items"]
        return json.encode(state["privateScratch"])
    return json.encode({"items": []})
`
	bundle := EmbeddedStandardBundle()
	native, err := bindAdapter(bundle, bundle.Scout, src, true)
	if err != nil || !native.nativeAdapter {
		t.Fatal("native bind", err)
	}
	oracle, err := bindAdapter(bundle, bundle.Scout, src, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Session{native, oracle} {
		if _, err := s.Run("start", "null"); err != nil {
			t.Fatal(err)
		}
	}
	before := native.CommittedState()
	for _, op := range []string{"bot", "decide", "bankbot", "progress-number-tiles"} {
		want, wantErr := oracle.Run(op, "null")
		got, gotErr := native.Run(op, "null")
		if wantErr != nil || gotErr != nil || got != want || got != "[1]" {
			t.Fatalf("%s: native %q (%v), JSON %q (%v)", op, got, gotErr, want, wantErr)
		}
	}
	if native.CommittedState() != before || oracle.CommittedState() != before {
		t.Fatal("a read-only adapter operation modified the committed snapshot")
	}
}
