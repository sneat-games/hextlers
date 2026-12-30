package match

import (
	"encoding/json"
	"fmt"
	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
	"strconv"
	"strings"
	"testing"
)

type snapshot struct {
	Before, Maneuvered, Recruited bool
	Clock                         map[string]int
	Cards, Dice, Awards, Odds     []int
	Die, Serial, Discard, Roller  int
	Limits, Walls                 []int
	Queue                         [][2]int

	P, Won, Turn                int
	Bank                        [][]int
	Score, Stock, Lost          []int
	Roads, Edges, Tiles, Coords [][]int
	Sites, Menu                 [][]any
	Farms, FarmSites, Guilds    []int
	Terrain, Goods, Levels      [][]int
	Opening, OpeningSite        int
	Cost                        map[string][]int
	Route                       *RouteAward
}

func run(t *testing.T, s *Session, op, arg string) snapshot {
	t.Helper()
	v, err := s.Run(op, arg)
	if err != nil {
		t.Fatal(op, arg, err)
	}
	var x snapshot
	if err = json.Unmarshal([]byte(v), &x); err != nil {
		t.Fatal(err)
	}
	return x
}
func find(x snapshot, kind string) int {
	for i, m := range x.Menu {
		if m[0] == kind {
			return i
		}
	}
	return -1
}
func move(t *testing.T, s *Session, x snapshot, kind string) snapshot {
	t.Helper()
	i := find(x, kind)
	if i < 0 {
		t.Fatal("missing", kind, x.Menu)
	}
	return run(t, s, "step", strconv.Itoa(i))
}
func bad(t *testing.T, s *Session, op, arg string) {
	t.Helper()
	before := s.state
	if _, e := s.Run(op, arg); e == nil || s.state != before {
		t.Fatal("bad rejection", op, arg)
	}
}

// specscore:verifies feature/free-play#ac:offline
func TestGame(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		for _, combat := range []string{"on", "off"} {
			s, err := New(combat == "on")
			if err != nil {
				t.Fatal(err)
			}
			x := run(t, s, "start", fmt.Sprintf(`["%s","%s"]`, mode, combat))
			bad(t, s, "step", "0")
			for x.Won == 0 {
				x = run(t, s, "roll", "5")
				if x.Turn > 48 || x.Menu[0][0] != "wait" {
					t.Fatal(x)
				}
				if x.Turn == 1 && ((find(x, "city") < 0) || (find(x, "recruit") >= 0) != (mode == "expansion" || combat == "on") || (find(x, "remove") >= 0) != (combat == "on")) {
					t.Fatal(x)
				}
				if mode == "standard" && find(x, "metropolis") >= 0 {
					t.Fatal(x)
				}
				bad(t, s, "roll", "1")
				bad(t, s, "step", "-1")
				index, e := s.Run("bot", "[2,2,2]")
				if e != nil {
					t.Fatal(e)
				}
				x = run(t, s, "step", index)
				for p := 1; p <= 2; p++ {
					count := x.Stock[p] + x.Lost[p]
					for _, r := range x.Roads {
						if r[2] == p {
							count++
						}
					}
					if count != 12 || x.Bank[p][0] < 0 || x.Bank[p][1] < 0 {
						t.Fatal(x)
					}
				}
			}
			bad(t, s, "roll", "4")
		}
	}
}
func TestEconomy(t *testing.T) {
	s, _ := New(true)
	run(t, s, "start", `["expansion","on"]`)
	// A new home must be two edges from the starting settlement.
	move(t, s, run(t, s, "roll", "4"), "road")
	move(t, s, run(t, s, "roll", "4"), "wait")
	for i, k := range []string{"settle", "wait", "city", "road", "recruit", "wait", "promote", "wait", "metropolis"} {
		x := run(t, s, "roll", "4")
		after := move(t, s, x, k)
		switch i {
		case 0:
			if after.Score[1] != 2 || after.Bank[1][0] != 0 || after.Bank[1][1] != 4 {
				t.Fatal(after)
			}
		case 1:
			if after.Bank[2][1] != 5 || after.Bank[2][0] != 3 {
				t.Fatal(after)
			}
		case 2:
			if after.Score[1] != 3 || after.Bank[1][1] != 3 {
				t.Fatal(after)
			}
		case 3:
			if after.Stock[2] != 10 || len(after.Roads) != 4 {
				t.Fatal(after)
			}
		}
		bad(t, s, "step", "0")
	}
}

type deny struct{ packs.Selection }

func (d deny) Program(name string) (string, string) {
	if name == "attack" {
		return "def propose(*args):\n    return 'level'\n", "declared"
	}
	return d.Selection.Program(name)
}
func set(t *testing.T, s *Session, sites map[int][]any, roads [][]int) {
	run(t, s, "start", `["standard","on"]`)
	var obj map[string]any
	if err := json.Unmarshal([]byte(s.state), &obj); err != nil {
		t.Fatal(err)
	}
	for i, v := range sites {
		obj["sites"].([]any)[i] = v
	}
	obj["roads"] = roads
	obj["p"] = 2
	obj["turn"] = 32
	raw, _ := json.Marshal(obj)
	s.state = starlark.String(raw)
}

// specscore:verifies feature/free-play#ac:siege
func TestArmies(t *testing.T) {
	sel, _ := packs.Compose(packs.Default + ",standard")
	// Both attackers have one road to the lower-numbered enemy site.
	for _, blocked := range []bool{false, true} {
		var c catalogue = sel
		if blocked {
			c = deny{sel}
		}
		s, _ := bind(c, bot, bridge)
		set(t, s, map[int][]any{18: {1, 1, [][]int{}}, 23: {2, 0, [][]int{{5, 1}}}, 24: {2, 0, [][]int{{7, 1}}}}, [][]int{{18, 23, 1}, {18, 24, 2}})
		x := run(t, s, "roll", "1")
		if (find(x, "attack") < 0) != blocked {
			t.Fatal(x.Menu)
		}
		if blocked {
			continue
		}
		after := move(t, s, x, "remove")
		if after.Lost[2] != 1 || after.Lost[1] != 0 || after.Stock[2] != x.Stock[2] || after.Roads[0][2] != 1 {
			t.Fatal(after)
		}
		move(t, s, run(t, s, "roll", "1"), "wait")
		if find(run(t, s, "roll", "1"), "attack") >= 0 {
			t.Fatal("broken road")
		}
	}
	for _, r := range []int{0, 1, 2, 3} {
		s, _ := New(true)
		defenders := [][]int{}
		if r != 0 {
			defenders = [][]int{{1, r}}
		}
		set(t, s, map[int][]any{18: {1, 2, defenders}, 23: {2, 0, [][]int{{6, 3}, {4, 3}}}}, [][]int{{18, 23, 1}})
		after := move(t, s, run(t, s, "roll", "4"), "attack")
		army := after.Sites[18][2].([]any)
		expected := []int{1, r - 1}
		if r < 2 {
			expected = []int{4, 3}
		}
		if fmt.Sprint(army) != fmt.Sprint([][]int{expected}) || after.Sites[18][1] != float64(0) {
			t.Fatal(after.Sites)
		}
	}
	// Split, join a guard post, wait for the other seat, then dispatch the army.
	s, _ := New(true)
	set(t, s, map[int][]any{18: {2, 1, [][]int{}}, 23: {2, 0, [][]int{{7, 1}, {8, 2}}}}, [][]int{{18, 23, 1}})
	x := run(t, s, "roll", "1")
	y := move(t, s, x, "move")
	if len(y.Sites[18][2].([]any)) != 1 || y.P != 1 {
		t.Fatal(y)
	}
	bad(t, s, "step", "0")
}
func TestInvalid(t *testing.T) {
	if _, err := WithRules(false, false, false, "missing"); err == nil {
		t.Fatal("missing")
	}
	sel, _ := packs.Compose("standard,cities-and-knights")
	for _, row := range [][2]string{{"print('bad')", bridge}, {"", bridge}, {bot, "not=["}} {
		if _, err := bind(sel, row[0], row[1]); err == nil {
			t.Fatal(row)
		}
	}
	s, _ := New(false)
	bad(t, s, "start", `["standard","on"]`)
	bad(t, s, "bot", strings.Repeat("x", 130))
	run(t, s, "start", `["standard","off"]`)
	bad(t, s, "bot", "[3,4,0]")
}

func TestDefence(t *testing.T) {
	for _, tc := range []struct {
		name              string
		base, guard       int
		action, remaining int
	}{
		{"3 versus 3", 2, 1, 0, 0}, {"metropolis", 3, 0, 0, 0},
		{"field defeat", 0, 1, 1, 3}, {"field capture", 0, 2, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := New(true)
			army := [][]int{}
			if tc.guard > 0 {
				army = [][]int{{3, tc.guard}}
			}
			set(t, s, map[int][]any{18: {1, tc.base, army}, 23: {2, 0, [][]int{{6, 3}}}}, [][]int{{18, 23, 1}})
			x := run(t, s, "roll", "2")
			if tc.action == 0 {
				for _, k := range []string{"attack", "defeat", "capture"} {
					if find(x, k) >= 0 {
						t.Fatal(x.Menu)
					}
				}
				return
			}
			id := 6
			if tc.action == 2 {
				id = 3
			}
			after := move(t, s, x, []string{"", "defeat", "capture"}[tc.action])
			if after.Sites[18][0] != float64(2) || fmt.Sprint(after.Sites[18][2]) != fmt.Sprint([][]int{{id, tc.remaining}}) {
				t.Fatal(after.Sites)
			}
		})
	}
}

// specscore:verifies feature/free-play#ac:corners
// specscore:verifies feature/local-match#ac:intersections
func TestSharedJunction(t *testing.T) {
	s, _ := New(true)
	// Both road networks reach the same vacant intersection, 17.
	set(t, s, map[int][]any{}, [][]int{{12, 17, 1}, {17, 23, 2}})
	x := run(t, s, "roll", "5")
	if len(x.Coords) != 54 || len(x.Sites) != 54 || len(x.Edges) != 72 || len(x.Tiles) != 19 {
		t.Fatal("island topology")
	}
	continuation := false
	for _, m := range x.Menu {
		if m[0] != "road" {
			continue
		}
		a, b := int(m[1].(float64)), int(m[2].(float64))
		for _, built := range x.Roads {
			if min(a, b) == min(built[0], built[1]) && max(a, b) == max(built[0], built[1]) {
				t.Fatal("occupied road available for overbuilding", built, m)
			}
		}
		if a == 17 && b == 22 {
			continuation = true
		}
	}
	if !continuation {
		t.Fatal("no free continuation via shared endpoint", x.Menu)
	}
}

func TestCityKeepsIntersection(t *testing.T) {
	s, _ := New(false)
	run(t, s, "start", `["standard","off"]`)
	x := run(t, s, "roll", "5")
	y := move(t, s, x, "city")
	if x.Sites[22][1] != float64(1) || y.Sites[22][1] != float64(2) || fmt.Sprint(y.Roads) != fmt.Sprint(x.Roads) {
		t.Fatal("upgrade moved the city or its roads")
	}
}
