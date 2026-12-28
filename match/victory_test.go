package match

import (
	"encoding/json"
	"fmt"
	"go.starlark.net/starlark"
	"slices"
	"testing"
)

// specscore:verifies feature/local-match#ac:victory
// Compare externally chosen expected scores and hand debits with the
// *running* host pack. A correct settings field alone cannot satisfy this.
func TestVictoryUpgrade(t *testing.T) {
	for _, test := range []struct {
		mode, suffix, roll string
		target             int
	}{
		{"standard", "", "[1,5]", 10}, {"expansion", "", "[1,5,6]", 13},
		{"standard", ",6", "[1,5]", 6}, {"expansion", ",8", "[1,5,6]", 8},
	} {
		for _, score := range []int{test.target - 2, test.target - 1} {
			s, err := New(false)
			if err != nil {
				t.Fatal(err)
			}
			run(t, s, "start", fmt.Sprintf(`["%s","off",2,"place"%s]`, test.mode, test.suffix))
			for range 8 {
				run(t, s, "step", "0")
			}
			var state map[string]any
			if err := json.Unmarshal([]byte(s.state), &state); err != nil {
				t.Fatal(err)
			}
			// A synthetic near-win state, not a reachability assertion. The actual
			// turn, legal actions, price debit and victory decision run in Starlark.
			sites := state["sites"].([]any)
			for i := range sites {
				who := 0
				if i < score {
					who = 1
				} else if i == len(sites)-1 {
					who = 2
				}
				level := 0
				if who != 0 {
					level = 1
				}
				sites[i] = []any{who, level, []any{}}
			}
			state["score"] = []int{0, score, 1}
			state["bank"].([]any)[1] = []int{0, 3, 0, 0, 2, 0}
			raw, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			s.state = starlark.String(raw)
			start := run(t, s, "roll", test.roll)
			after := move(t, s, start, "city")
			expected := slices.Clone(start.Bank[1])
			expected[1] -= 3
			expected[4] -= 2
			if !slices.Equal(after.Bank[1], expected) || after.Score[1] != score+1 || (after.Won == 1) != (score+1 == test.target) || after.Won > 1 {
				t.Fatalf("%v score %d, won %d, hand %v", test, score, after.Won, after.Bank[1])
			}
		}
	}
}
