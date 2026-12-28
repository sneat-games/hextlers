package match

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"go.starlark.net/starlark"
)

func TestLocalProgressQuotes(t *testing.T) {
	s, err := WithPacks(false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !s.SupportsProgress() {
		if os.Getenv("HEXTLERS_REQUIRE_PROGRESS") == "1" {
			t.Fatal("the qualified build must support local progress quotes")
		}
		if _, err := s.Run("quote", "0"); err == nil {
			t.Fatal("quoted the legacy profile")
		}
		t.Skip("progress pins are exercised in the qualification build")
	}
	step := func(op, arg string) {
		t.Helper()
		if _, err := s.Run(op, arg); err != nil {
			t.Fatalf("%s %s: %v", op, arg, err)
		}
	}
	const order = "[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]"
	step("start", fmt.Sprintf(`["expansion","off",2,"place",13,["center",0,-1],[%s,%s,%s]]`, order, order, order))
	if _, err := s.Run("quote", "0"); err == nil {
		t.Fatal("quoted free opening placement")
	}
	for i := 0; i < 9; i++ {
		step("step", "0")
	}
	step("roll", "[2,3,1]")
	// Seed a trusted local fixture with both played modifiers and funds.
	// Use a real bank action to rebuild the current legal menu.
	var board map[string]any
	if err := json.Unmarshal([]byte(s.state), &board); err != nil {
		t.Fatal(err)
	}
	player := int(board["p"].(float64))
	board["bank"].([]any)[player] = []int{20, 20, 20, 20, 20, 20}
	progress := board["progress"].(map[string]any)
	progress["crane"] = 1
	progress["clinic"] = [][]int{{1, 2}, {4, 1}}
	state, err := json.Marshal(board)
	if err != nil {
		t.Fatal(err)
	}
	s.state = starlark.String(state)
	market := board["market"].(map[string]any)
	rate := int(market["rates"].([]any)[0].(float64))
	rev := int(market["rev"].(float64))
	step("market", fmt.Sprintf(`["bank",%d,[%d,0,0,0,0,0,0,0,0],[0,1,0,0,0,0,0,0,0]]`, rev, rate))
	if err := json.Unmarshal([]byte(s.state), &board); err != nil {
		t.Fatal(err)
	}
	index := map[string]int{}
	for i, entry := range board["menu"].([]any) {
		index[entry.([]any)[0].(string)] = i
	}
	before := s.state
	for _, want := range []struct{ kind, price string }{
		{"city", "[0,2,0,1,1,0,0,0,0]"},
		{"improve", "[0,0,0,0,0,0,0,0,0]"},
	} {
		i, ok := index[want.kind]
		if !ok {
			t.Fatalf("no legal %s in fixture", want.kind)
		}
		got, err := s.Run("quote", fmt.Sprint(i))
		if err != nil || got != want.price || s.state != before {
			t.Fatalf("quote %s: got %q, want %q (%v), changed state %v", want.kind, got, want.price, err, s.state != before)
		}
	}
	for _, arg := range []string{"-1", "99", "true", fmt.Sprint(index["wait"])} {
		if _, err := s.Run("quote", arg); err == nil || s.state != before {
			t.Fatalf("accepted invalid quote %s or changed the snapshot", arg)
		}
	}
	// A provider price with the wrong shape must never reach the caller.
	progress = board["progress"].(map[string]any)
	progress["clinic"] = []int{}
	board["cost"].(map[string]any)["city"] = []int{1}
	corrupt, err := json.Marshal(board)
	if err != nil {
		t.Fatal(err)
	}
	s.state = starlark.String(corrupt)
	if _, err := s.Run("quote", fmt.Sprint(index["city"])); err == nil {
		t.Fatal("accepted irregular provider quote")
	}
}
