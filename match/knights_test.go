package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

type knightState struct {
	Sites         [][]json.RawMessage
	Roads         [][]int
	Tiles         [][]int
	Menu          [][]any
	P, Turn, Die  int
	Robber        int
	ProgressPhase string
	Bank          [][]int
	Progress      struct{ Active map[string]bool }
}

type knight struct{ corner, home, seat, id, rank int }

func (s knightState) knights() []knight {
	var out []knight
	for v, row := range s.Sites {
		var seat, home int
		var army [][2]int
		_ = json.Unmarshal(row[0], &seat)
		_ = json.Unmarshal(row[1], &home)
		_ = json.Unmarshal(row[2], &army)
		for _, unit := range army {
			out = append(out, knight{v, home, seat, unit[0], unit[1]})
		}
	}
	return out
}

func readKnights(t *testing.T, g *Table) (s knightState) {
	t.Helper()
	if err := json.Unmarshal([]byte(g.session.CommittedState()), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Whole games with the real packs. Every step keeps the places of knights,
// and only a named move changes their number.
// specscore:verifies feature/free-play#ac:knights
func TestKnightsInWholeGames(t *testing.T) {
	seen := map[string]int{}
	for _, ids := range []string{"standard,cities-and-knights", "standard,cities-and-knights,conquestor,farm,iron-world"} {
		sel, err := packs.Compose(ids)
		if err != nil {
			t.Fatal(err)
		}
		combat := strings.Contains(ids, "conquestor")
		for seed := range byte(5) {
			table, err := OpenTableWith(sel, "expansion", 2+int(seed)%3, 13, [32]byte{seed}, TableOptions{StartingCards: SecondBuilding})
			if err != nil {
				t.Fatal(err)
			}
			before := readKnights(t, table)
			for i := 1; table.pos.Won == 0; i++ {
				if i > 5000 {
					t.Fatal("stuck game", ids, seed)
				}
				_, action := scoutTableAction(t, table, i)
				after := readKnights(t, table)
				kind := "market"
				if index, err := strconv.Atoi(action); err == nil {
					kind = before.Menu[index][0].(string)
				}
				checkKnights(t, combat, kind, before, after, seen)
				before = after
			}
		}
	}
	for _, want := range []string{"chase", "recruit", "inside", "guard", "barbarians"} {
		if seen[want] == 0 {
			t.Fatal("no game reached", want, seen)
		}
	}
}

func checkKnights(t *testing.T, combat bool, kind string, before, after knightState, seen map[string]int) {
	t.Helper()
	inside := map[int]int{}
	old := map[int]knight{}
	for _, k := range before.knights() {
		old[k.id] = k
	}
	for _, k := range after.knights() {
		if k.home > 0 {
			seen["inside"]++
			inside[k.corner]++
			if !combat {
				t.Fatal("a knight stands in a home without Conquestor", kind, k)
			}
			if after.Progress.Active[strconv.Itoa(k.id)] {
				t.Fatal("a knight at home kept its paid readiness", kind, k)
			}
			if slices.ContainsFunc(after.Menu, func(m []any) bool {
				return m[0] == "activate" && m[2] == float64(k.id) || m[0] == "chase" && m[2] == float64(k.id)
			}) {
				t.Fatal("a knight at home got an offer", after.Menu)
			}
			// Only the barbarians can leave more knights than a home holds.
			if inside[k.corner] > k.home && kind != "progress-pillage" && old[k.id].corner != k.corner {
				t.Fatal("too many knights in a home", kind, k)
			}
		}
		if _, known := old[k.id]; !known {
			if k.home > 0 || !slices.Contains([]string{"recruit", "progress-replace", "progress-retreat"}, kind) {
				t.Fatal("unexpected new knight", kind, k)
			}
			seen[kind]++
		}
		delete(old, k.id)
	}
	if len(old) > 0 && !slices.Contains([]string{"attack", "defeat", "capture", "progress-knight", "progress-displace", "progress-retreat", "displace"}, kind) {
		t.Fatal("a knight disappeared", kind, old)
	}
	if kind == "chase" {
		seen["chase"]++
		if after.ProgressPhase != "robber-seven" || after.P != before.P || after.Robber != before.Robber || after.Die != before.Die ||
			fmt.Sprint(after.Bank) != fmt.Sprint(before.Bank) || len(after.Progress.Active) != len(before.Progress.Active)-1 {
			t.Fatal("a chase changed more than the knight", after)
		}
	}
	if len(before.Progress.Active) > 0 && len(after.Progress.Active) == 0 && kind == "wait" {
		seen["barbarians"]++
	}
	if combat && len(inside) > 0 {
		seen["guard"]++
	}
}

// One chase from the offer to the stolen card, through a restored state.
// specscore:verifies feature/free-play#ac:knights
func TestChaseThroughRestoredStates(t *testing.T) {
	pin, err := EmbeddedStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	run(t, &game, "start", guildsStart)
	step := func(arg string) knightState {
		t.Helper()
		if game, err = pin.Restore(game.CommittedState()); err != nil {
			t.Fatal(err)
		}
		op := "step"
		if strings.HasPrefix(arg, "roll") {
			op, arg = "roll", strings.TrimPrefix(arg, "roll")
		}
		run(t, &game, op, arg)
		var s knightState
		if err := json.Unmarshal([]byte(game.CommittedState()), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	var s knightState
	for range 8 {
		s = step(scoutChoice(t, &game))
	}
	s = step("0")
	// Place the robber and a ready knight of seat one at its tile.
	var state map[string]any
	if err := json.Unmarshal([]byte(game.CommittedState()), &state); err != nil {
		t.Fatal(err)
	}
	tile := slices.IndexFunc(s.Tiles, func(corners []int) bool {
		return !slices.ContainsFunc(corners, func(v int) bool { return string(s.Sites[v][0]) != "0" })
	})
	corner := s.Tiles[tile][0]
	state["sites"].([]any)[corner] = []any{1, 0, []any{[]any{1, 2}}}
	state["robber"], state["robberOnline"], state["serial"] = tile, true, 1
	state["progress"].(map[string]any)["active"] = map[string]bool{"1": true}
	raw, _ := json.Marshal(state)
	if game, err = pin.Restore(string(raw)); err != nil {
		t.Fatal(err)
	}
	s = step("roll[1,3,1]")
	at := slices.IndexFunc(s.Menu, func(m []any) bool { return m[0] == "chase" })
	if at < 0 || fmt.Sprint(s.Menu[at]) != fmt.Sprint([]any{"chase", corner, 1}) {
		t.Fatal("no chase", s.Menu)
	}
	turn, bank := s.Turn, fmt.Sprint(s.Bank)
	s = step(strconv.Itoa(at))
	if s.ProgressPhase != "robber-seven" || len(s.Menu) != 18 || s.Robber != tile || len(s.Progress.Active) != 0 {
		t.Fatal("wrong robber choice", s.ProgressPhase, s.Menu)
	}
	rival := slices.IndexFunc(s.Menu, func(m []any) bool {
		return slices.ContainsFunc(s.Tiles[int(m[1].(float64))], func(v int) bool { return string(s.Sites[v][0]) == "2" })
	})
	target := int(s.Menu[rival][1].(float64))
	s = step(strconv.Itoa(rival))
	if s.ProgressPhase != "robber-victim" || s.Robber != target {
		t.Fatal("wrong victim choice", s.ProgressPhase)
	}
	s = step("0")
	s = step("[0,[0]]")
	if s.ProgressPhase != "" || s.Turn != turn || s.P != 1 || s.Die != 4 || fmt.Sprint(s.Bank) == bank {
		t.Fatal("the turn did not go on after the theft", s.ProgressPhase, s.Bank)
	}
	if slices.ContainsFunc(s.Menu, func(m []any) bool { return m[0] == "chase" }) {
		t.Fatal("an inactive knight chased again")
	}
}
