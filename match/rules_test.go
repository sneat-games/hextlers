package match

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

func openStorm(t *testing.T, dirs ...string) packs.Selection {
	t.Helper()
	sel, err := packs.OpenLocal(append([]string{"../packs/storm-ports"}, dirs...)...)
	if err != nil {
		t.Fatal(err)
	}
	return sel
}

// Play whole games between Scouts. Count positions that quote a price below
// four, on sevens and on other rolls, so that a rule which never runs cannot
// pass. No settled bank trade may beat the quoted price.
// specscore:verifies feature/house-rules#ac:bot-games
// specscore:verifies feature/house-rules#ac:record
func TestStormPortsBotGames(t *testing.T) {
	plain, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode string
		sel        packs.Selection
		closes     bool
	}{
		{"plain", "standard", plain, false},
		{"storm", "standard", openStorm(t), true},
		{"storm with farms", "standard", openStorm(t, "../packs/farm"), true},
		{"storm with cities", "expansion", openStorm(t), true},
	} {
		var cheap, trades [2]int
		counted := 0
		for seed := range 9 {
			game, err := OpenTable(tc.sel, tc.mode, 2+seed%3, 8, [32]byte{byte(seed)})
			if err != nil {
				t.Fatal(tc.name, err)
			}
			sevens, held := map[int]int{}, map[int]bool{}
			for i := 0; game.View(0).Won == 0; i++ {
				v := game.View(game.View(0).P)
				seven := 0
				if game.pos.Die == 7 {
					seven = 1
					if _, ok := sevens[v.Turn]; !ok {
						sevens[v.Turn] = roller(v)
						held[v.Turn] = holdsPort(v, roller(v))
					}
				}
				want := [][]string(nil)
				if tc.closes && seven == 1 {
					want = [][]string{{"storm-ports", "Closed this turn"}}
				}
				if !slices.EqualFunc(v.Market.Closed, want, slices.Equal) {
					t.Fatal(tc.name, seed, v.Dice, v.Market.Closed)
				}
				merchant := v.Merchant >= 0 && v.MerchantSeat == v.Seat
				if v.Market.Open && !merchant && slices.ContainsFunc(v.Market.Rates, func(n int) bool { return n == 2 || n == 3 }) {
					cheap[seven]++
				}
				if i == 4000 {
					t.Fatal(tc.name, seed, "did not finish")
				}
				game.log = nil
				if err := game.Scout(); err != nil {
					t.Fatal(tc.name, seed, i, err)
				}
				for _, trade := range game.log {
					trades[seven]++
					if paid := slices.Max(trade.Give); paid < slices.Max(trade.Take)*v.Market.Rates[slices.Index(trade.Give, paid)] {
						t.Fatal(tc.name, seed, trade, v.Market.Rates)
					}
				}
			}
			// The game's own counts must equal what an onlooker saw.
			v := game.View(0)
			if !tc.closes {
				// Games without house rules look exactly as before.
				raw, _ := json.Marshal(v)
				if s := string(raw); strings.Contains(s, "Rules") || strings.Contains(s, "Events") || strings.Contains(s, "Closed") {
					t.Fatal(tc.name, s)
				}
				continue
			}
			turns, ports := make([]int, len(v.Score)), make([]int, len(v.Score))
			for turn, seat := range sevens {
				turns[seat]++
				if held[turn] {
					ports[seat]++
				}
				counted++
			}
			got := v.Rules[0]
			if len(v.Rules) != 1 || got.Rule != "storm-ports" || got.Text != "Turns with closed ports" || !slices.Equal(got.Turns, turns) || !slices.Equal(got.Held, ports) {
				t.Fatal(tc.name, seed, got, turns, ports)
			}
			var events []RuleEvent
			for _, turn := range slices.Sorted(maps.Keys(sevens)) {
				events = append(events, RuleEvent{turn, sevens[turn], "storm-ports", "Ports closed"})
			}
			if all := game.RuleEvents(); !slices.Equal(all, events) || !slices.Equal(v.Events, events[max(0, len(events)-16):]) {
				t.Fatal(tc.name, seed, v.Events, all, events)
			}
		}
		t.Logf("%s: %d turns counted", tc.name, counted)
		t.Logf("%s: port prices quoted on other rolls %d, on sevens %d; bank trades %d and %d", tc.name, cheap[0], cheap[1], trades[0], trades[1])
		if cheap[0] == 0 || trades[0] == 0 || tc.closes != (cheap[1] == 0) || tc.closes != (counted > 0) {
			t.Fatal(tc.name, cheap, trades)
		}
	}
}

// Work these out from public facts, not from the recorded ones.
func roller(v SeatView) int { return (v.Turn-1)%(len(v.Score)-1) + 1 }

func holdsPort(v SeatView, seat int) bool {
	return slices.ContainsFunc(v.Market.Ports, func(port []int) bool {
		return slices.ContainsFunc(port[:2], func(corner int) bool {
			var owner, level int
			_, _ = fmt.Sscanf(string(v.Sites[corner]), "[%d,%d", &owner, &level)
			return owner == seat && level > 0
		})
	})
}

// specscore:verifies feature/house-rules#ac:load
func TestHouseRuleFaults(t *testing.T) {
	good, _ := os.ReadFile("../packs/storm-ports/storm.star")
	for _, tc := range []struct{ source, want string }{
		{"", `storm: its manifest records "ports", so define ports(facts)`},
		{"ports = 1", "so define ports(facts)"},
		{"def ports():\n    return None", "so define ports(facts)"},
		{"def ports(facts:", "storm:"},
		{"load('x.star','y')", "storm:"},
		{"def ports(facts):\n    return facts['hands']", "hands"},
		{"def ports(facts):\n    return 7 if facts['roll'] else None", "invalid ports answer"},
		{"def ports(facts):\n    for a in range(9999999):\n        pass", "too many steps"},
		{string(good), ""},
	} {
		sel := faulty{openStorm(t), tc.source}
		s, err := bind(sel, bot, bridge)
		if err == nil {
			game := &Table{session: *s}
			for _, call := range [][2]string{{"start", `["standard","off",2,"place",{"untilWon":6},["center",0,-1],"robber"]`}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"step", "0"}, {"roll", "[1,1]"}} {
				if _, err = game.session.Run(call[0], call[1]); err != nil {
					break
				}
			}
		}
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%q: %v", tc.source, err)
		}
	}
}

type faulty struct {
	packs.Selection
	source string
}

func (f faulty) HouseRules() []packs.HouseRule {
	return []packs.HouseRule{{ID: "storm", Source: f.source, Records: map[string]packs.Label{"ports": {Event: "Closed", Stat: "Closed"}}}}
}

// specscore:verifies feature/house-rules#ac:official
func TestWithRules(t *testing.T) {
	s, err := WithRules(false, true, false, "storm-ports")
	if err != nil {
		t.Fatal(err)
	}
	run(t, s, "start", `["standard","off",3,"place",{"untilWon":10},["center",0,-1],"robber"]`)
	if state := s.CommittedState(); !strings.Contains(state, `"rules":["storm-ports"]`) || !strings.Contains(state, `"ruleStats":{"storm-ports":`) {
		t.Fatal(state)
	}
	for _, id := range []string{"farm", "conquestor", "missing", "storm-ports,farm", ""} {
		if _, err := WithRules(false, false, false, id); err == nil {
			t.Error("accepted", id)
		}
	}
	if _, err := WithRules(false, false, false, "storm-ports", "storm-ports"); err == nil {
		t.Error("accepted the same rule twice")
	}
}

// A shared rule plays exactly like the pack it was read from, for whole games
// with the same dice and Scouts.
// specscore:verifies feature/house-rules#ac:shared
func TestWithAnswers(t *testing.T) {
	metadata, err := os.ReadFile("../packs/storm-ports/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := os.ReadFile("../packs/storm-ports/storm.star")
	if err != nil {
		t.Fatal(err)
	}
	read, err := packs.ReadRule(metadata, policy)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := WithAnswers(false, false, false, nil, read)
	if err != nil {
		t.Fatal(err)
	}
	closed := 0
	for seed := range byte(6) {
		var games [2]*Table
		for i := range games {
			if games[i], err = OpenTable(openStorm(t), "standard", 3, 6, [32]byte{seed}); err != nil {
				t.Fatal(err)
			}
		}
		// The second game continues with the answers instead of the policy.
		games[1].session.runner = shared.runner
		games[1].session.state = starlark.String(strings.ReplaceAll(games[1].session.CommittedState(), `"storm-ports"`, `"shared/storm-ports"`))
		for i := 0; games[0].View(0).Won == 0; i++ {
			for _, game := range games {
				if err := game.Scout(); err != nil {
					t.Fatal(seed, i, err)
				}
			}
			// A shared rule keeps its own ID, also when a bundled one has the same.
			if strings.ReplaceAll(games[1].session.CommittedState(), `"shared/storm-ports"`, `"storm-ports"`) != games[0].session.CommittedState() {
				t.Fatal("different games after decision", i, "with seed", seed)
			}
		}
		for _, turns := range games[1].pos.RuleStats["shared/storm-ports"]["ports"].Turns {
			closed += turns
		}
	}
	if closed < 5 {
		t.Fatal("only", closed, "sevens")
	}
	// Both rules play side by side under their own IDs.
	both, err := WithAnswers(false, false, false, []string{"storm-ports"}, read)
	if err != nil {
		t.Fatal(err)
	}
	run(t, both, "start", `["standard","off",3,"place",{"untilWon":10},["center",0,-1],"robber"]`)
	if state := both.CommittedState(); !strings.Contains(state, `"rules":["storm-ports","shared/storm-ports"]`) {
		t.Fatal(state)
	}
	if _, err := WithAnswers(false, false, false, nil, packs.Answers{}); err == nil {
		t.Fatal("accepted no answers")
	}
	if _, err := WithAnswers(false, false, false, []string{"missing"}, read); err == nil {
		t.Fatal("accepted an unknown bundled rule")
	}
}

// Every character that a shared rule may use in a reason must also pass the
// check that Standard makes during the game.
// specscore:verifies feature/house-rules#ac:shared
func TestStandardAcceptsEveryReason(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	source, _ := sel.Program("standard")
	code, err := loadMatchModule("standard", source, false)
	if err != nil {
		t.Fatal(err)
	}
	answers := func(reason string) error {
		said := make([]string, 12)
		said[6] = reason
		_, err := packs.Answers{ID: "x", Revision: 1, Records: map[string]packs.Label{"ports": {Event: "a", Stat: "b"}}, Said: map[string][]string{"ports": said}}.Rule()
		return err
	}
	standard := func(reason string) bool {
		ok, err := starlark.Call(thread(1000000), code["plain_line"], starlark.Tuple{starlark.String(reason)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ok == starlark.True
	}
	if standard("a \u2014 b") || answers("a \u2014 b") == nil || !standard("Häfen zu") || answers("Häfen zu") != nil {
		t.Fatal("unexpected contract")
	}
	// TestReadRule covers characters that do not print.
	batch := []rune{}
	for r := rune(1); r <= unicode.MaxRune+1; r++ {
		if unicode.IsPrint(r) && answers("a"+string(r)+"a") == nil {
			batch = append(batch, r)
		}
		if len(batch) == 50 || r > unicode.MaxRune {
			if text := strings.ReplaceAll("a"+string(batch)+"a", " ", "a"); !standard(text) {
				t.Fatalf("Standard refuses one of %q", text)
			}
			batch = batch[:0]
		}
	}
}
