package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

func world(t *testing.T) *Session {
	t.Helper()
	s, err := WithPacks(true, true, true)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// specscore:verifies feature/free-play#ac:start
func opening(t *testing.T, s *Session, n int, mode string, last bool) snapshot {
	t.Helper()
	x := run(t, s, "start", fmt.Sprintf(`["%s","on",%d,"place"]`, mode, n))
	for i := 0; i < 4*n; i++ {
		bad(t, s, "roll", "1")
		bad(t, s, "step", strconv.Itoa(len(x.Menu)))
		p := i/2 + 1
		if i >= 2*n {
			p = 2*n - p + 1
		}
		if x.P != p || x.Opening != i+1 || x.Turn != 1 || x.Won != 0 {
			t.Fatal(i, x.P, x.Opening)
		}
		idx := 0
		if last {
			idx = len(x.Menu) - 1
		}
		m := x.Menu[idx]
		expect := slices.Clone(x.Bank[p])
		a := int(m[1].(float64))
		if i%2 == 1 && i >= 2*n {
			for h, tile := range x.Tiles {
				if slices.Contains(tile, x.OpeningSite) && x.Terrain[h][0] >= 0 {
					expect[x.Terrain[h][0]]++
				}
			}
		}
		if i%2 == 0 {
			if (m[0] == "city") != (mode == "expansion" && i >= 2*n) {
				t.Fatal(m)
			}
		} else if m[0] != "road" || (a != x.OpeningSite && int(m[2].(float64)) != x.OpeningSite) {
			t.Fatal("wrong road", m)
		}
		x = run(t, s, "step", strconv.Itoa(idx))
		if !slices.Equal(x.Bank[p], expect) || (i%2 == 0 && x.OpeningSite != a) {
			t.Fatal(i, x.Bank, expect)
		}
		if mode == "expansion" && !slices.Equal(x.Goods[p], []int{0, 0, 0}) {
			t.Fatal("opening commodity")
		}
	}
	if x.Opening != 0 || x.P != 1 || x.Turn != 1 || len(x.Roads) != 2*n {
		t.Fatal("setup boundary")
	}
	bad(t, s, "step", "0")
	for p := 1; p <= n; p++ {
		want := 2
		if mode == "expansion" {
			want = 3
		}
		if x.Stock[p] != 13 || x.Score[p] != want {
			t.Fatal(x.Stock, x.Score)
		}
	}
	return x
}

func TestOpening(t *testing.T) {
	for n := 2; n <= 4; n++ {
		for _, mode := range []string{"standard", "expansion"} {
			s := world(t)
			x := opening(t, s, n, mode, true)
			for i := 1; i <= 24*n; i++ {
				x = move(t, s, finishDiscards(t, s, run(t, s, "roll", map[string]string{"standard": "[1,6]", "expansion": "[1,6,6]"}[mode])), "wait")
				if (x.Won != 0) != (i == 24*n) {
					t.Fatal(i, x.Won)
				}
			}
			if x.Won != n+1 {
				t.Fatal("draw", x.Won)
			}
		}
	}
}

type replaceProgram struct {
	packs.Selection
	name, src string
}

func (r replaceProgram) Program(k string) (string, string) {
	src, ok := r.Selection.Program(k)
	if r.name == k {
		src = r.src
	}
	return src, ok
}

// specscore:verifies feature/free-play#ac:economy
func TestFarmCornerOrder(t *testing.T) {
	x := run(t, world(t), "start", `["standard","on",2,"place"]`)
	// Clockwise from the north corner in Standard's integer grid.
	offsets := [6][2]int{{0, 0}, {1, 1}, {1, 3}, {0, 4}, {-1, 3}, {-1, 1}}
	for i, tile := range x.Tiles {
		if len(tile) != len(offsets) {
			t.Fatal("invalid hex", i)
		}
		top := x.Coords[tile[0]]
		for j, v := range tile {
			at := x.Coords[v]
			if at[0]-top[0] != offsets[j][0] || at[1]-top[1] != offsets[j][1] {
				t.Fatal("unexpected city selection order", i, j)
			}
		}
	}
}

// specscore:verifies feature/free-play#ac:economy
func TestFarmProvider(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights,conquestor,farm,iron-world")
	if err != nil {
		t.Fatal(err)
	}
	farm, _ := sel.Program("farm")
	for _, invalid := range []string{"[", "def propose():\n    pass\n",
		strings.Replace(farm, "def reconcile(", "def omitted(", 1),
		strings.Replace(farm, "def first_city(", "def omitted(", 1),
		strings.Replace(farm, "def validate_farms(", "def omitted(", 1)} {
		if _, err := bind(replaceProgram{sel, "farm", invalid}, bot, bridge); err == nil {
			t.Fatal("invalid provider accepted")
		}
	}
	for _, broken := range []string{
		strings.Replace(farm, `s["farms"] = [0] * len(s["tiles"])`, `s["farms"] = []`, 1),
		strings.Replace(farm, "[-1] *", "[False] *", 1),
		strings.Replace(farm, "[-1] *", "[0] *", 1),
	} {
		s, err := bind(replaceProgram{sel, "farm", broken}, bot, bridge)
		if err != nil {
			t.Fatal(err)
		}
		bad(t, s, "start", `["expansion","on",4]`)
	}
	for _, bonus := range []int{1, 2} {
		src := farm
		if bonus == 2 {
			src = strings.NewReplacer("[1, 1, 1, 0]", "[1, 1, 0, 0]", "[resource] += 1", "[resource] += 2").Replace(src)
		}
		s, err := bind(replaceProgram{sel, "farm", src}, bot, bridge)
		if err != nil {
			t.Fatal(err)
		}
		run(t, s, "start", `["expansion","on",4]`)
		start := s.state
		if find(run(t, s, "roll", "1"), "farm") != -1 {
			t.Fatal("settlement unlocked a farm")
		}
		var state map[string]any
		if err := json.Unmarshal([]byte(start), &state); err != nil {
			t.Fatal(err)
		}
		state["sites"].([]any)[22] = []any{1, 2, []any{}}
		state["score"].([]any)[1] = 2
		raw, _ := json.Marshal(state)
		s.state = starlark.String(raw)
		x := run(t, s, "roll", "1")
		idx := slices.IndexFunc(x.Menu, func(m []any) bool { return m[0] == "farm" && m[1] == float64(3) })
		y := run(t, s, "step", strconv.Itoa(idx))
		if y.Farms[3] != 1 || y.FarmSites[3] != 22 || !slices.Equal(y.Bank[1], []int{x.Bank[1][0] - 1, x.Bank[1][1] - 1, x.Bank[1][2] - (2 - bonus), x.Bank[1][3]}) {
			t.Fatal(x.Bank, y.Bank)
		}
		z := run(t, s, "roll", "4")
		if z.Bank[1][3] != y.Bank[1][3]+1+bonus {
			t.Fatal("wrong home or farm yield", z.Bank)
		}
		for _, m := range z.Menu {
			if m[0] == "farm" && m[1] == float64(3) {
				t.Fatal("occupied farm")
			}
		}
	}
}

func TestIron(t *testing.T) {
	for _, k := range []string{"city", "recruit"} {
		s := world(t)
		run(t, s, "start", `["expansion","on",4]`)
		x := move(t, s, run(t, s, "roll", "5"), k)
		if x.Bank[1][3] != 0 {
			t.Fatal(k, x.Bank)
		}
		for i := 0; i < 3; i++ {
			move(t, s, run(t, s, "roll", "1"), "wait")
		}
		x = run(t, s, "roll", "1")
		if find(x, "recruit") != -1 || find(x, "city") != -1 || (find(x, "promote") >= 0) != (k == "recruit") {
			t.Fatal(k, x.Menu)
		}
	}
}

func TestElimination(t *testing.T) {
	s := world(t)
	run(t, s, "start", `["expansion","on",4]`)
	var state map[string]any
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	state["p"] = 2
	state["sites"].([]any)[9] = []any{2, 0, [][]int{{7, 3}}}
	state["sites"].([]any)[14] = []any{3, 2, []any{}}
	state["score"].([]any)[3] = 2
	state["farms"].([]any)[2] = 3
	state["farmSites"].([]any)[2] = 14
	raw, _ := json.Marshal(state)
	s.state = starlark.String(raw)
	x := move(t, s, run(t, s, "roll", "2"), "attack")
	if x.P != 4 || x.Score[3] != 0 || x.Lost[3] != 1 || x.Farms[2] != 0 || x.FarmSites[2] != -1 || x.Score[1] != 1 || x.Score[4] != 1 {
		t.Fatal(x.P, x.Score, x.Lost, x.Farms)
	}
}

// specscore:verifies feature/free-play#ac:guilds
func TestGuidedMetropolis(t *testing.T) {
	for n := 2; n <= 4; n++ {
		s := world(t)
		x := opening(t, s, n, "expansion", false)
		tile := -1
		for i, tileSites := range x.Tiles {
			for _, v := range tileSites {
				if x.Guilds[i] >= 0 && x.Sites[v][0] == float64(1) && x.Sites[v][1] == float64(2) {
					tile = i
					break
				}
			}
			if tile >= 0 {
				break
			}
		}
		if tile < 0 {
			t.Fatal("no guild city", n, x.Sites)
		}
		j := x.Guilds[tile]
		total := x.Terrain[tile][1]
		white := min(total-1, 6)
		die := fmt.Sprintf("[%d,%d,6]", white, total-white)
		for x.Turn < 24*n {
			if x.Before {
				x = move(t, s, x, "wait")
			}
			x = run(t, s, "roll", die)
			if x.P == 1 {
				for x.Levels[1][j] < 2 {
					if find(x, "metropolis") >= 0 {
						t.Fatal("premature unlock")
					}
					idx := slices.IndexFunc(x.Menu, func(m []any) bool { return m[0] == "improve" && m[1] == float64(j) })
					if idx < 0 {
						break
					}
					y := run(t, s, "step", strconv.Itoa(idx))
					if y.Levels[1][j] != x.Levels[1][j]+1 || y.Goods[1][j] != x.Goods[1][j]-y.Levels[1][j] || y.Turn != x.Turn || y.Die != x.Die || y.Cards[1] != 0 {
						t.Fatal("wrong improvement", x, y)
					}
					x = y
				}
				if x.Levels[1][j] == 2 && find(x, "metropolis") >= 0 {
					y := move(t, s, x, "metropolis")
					if y.Score[1] != 4 || y.Bank[1][0] != x.Bank[1][0]-2 || y.Bank[1][1] != x.Bank[1][1]-4 {
						t.Fatal("upgrade")
					}
					if y.Cards[1] != 0 {
						t.Fatal("upgrade must not award cards")
					}
					z := move(t, s, y, "wait")
					for z.P != 1 {
						z = move(t, s, finishDiscards(t, s, run(t, s, "roll", fmt.Sprintf("[6,1,%d]", j+1))), "wait")
					}
					if !z.Before || z.Cards[1] != 1 {
						t.Fatal("event on seven lost window")
					}
					t.Logf("%d players, metropolis on turn %d", n, y.Turn)
					break
				}
			}
			x = move(t, s, x, "wait")
		}
		if x.Turn >= 24*n {
			t.Fatalf("no metropolis with %d players", n)
		}
	}
}

// specscore:verifies feature/free-play#ac:privacy
func TestBlindWindow(t *testing.T) {
	for _, wood := range []int{0, 1, 2, 20} {
		s := world(t)
		opening(t, s, 2, "expansion", false)
		finishDiscards(t, s, run(t, s, "roll", "[1,6,6]"))
		// The same public hand size with different private holdings.
		var state map[string]any
		if err := json.Unmarshal([]byte(s.state), &state); err != nil {
			t.Fatal(err)
		}
		state["cards"].([]any)[2] = 1
		state["bank"].([]any)[2].([]any)[0] = wood
		raw, _ := json.Marshal(state)
		s.state = starlark.String(raw)
		x := run(t, s, "step", "0")
		if !x.Before || x.Die != 0 || x.Clock["pre"] != 5 || x.Clock["turn"] != 60 || x.Clock["bonus"] != 10 || find(x, "wait") != 0 || (find(x, "timber") >= 0) != (wood < 2) {
			t.Fatal(wood, x)
		}
		bad(t, s, "roll", "1")
		if wood < 2 {
			x = move(t, s, x, "timber")
			if x.Cards[2] != 0 || x.Bank[2][0] != wood+2 {
				t.Fatal("card debit")
			}
		} else {
			bad(t, s, "step", "1")
			x = move(t, s, x, "wait")
			if x.Cards[2] != 1 || x.Bank[2][0] != wood {
				t.Fatal("pass spent stock")
			}
		}
		if x.Before || x.P != 2 || x.Turn != 2 || x.Die != 0 {
			t.Fatal("wrong transition")
		}
		bad(t, s, "step", "0")
		x = run(t, s, "roll", "[1,2,6]")
		bad(t, s, "roll", "3")
		if x.Die != 3 || x.Menu[0][0] != "wait" {
			t.Fatal("turn didn't start")
		}
	}
}

// specscore:verifies feature/farm#ac:city-link
func TestFarmPreviewWithTwoCities(t *testing.T) {
	s := world(t)
	x := run(t, s, "start", `["expansion","on",2]`)
	var state map[string]any
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	// Choose the third and sixth corners, so numeric sorting would also
	// choose the wrong one. Both are friendly and the latter is upgraded.
	first, last := x.Tiles[3][2], x.Tiles[3][5]
	sites := state["sites"].([]any)
	sites[22] = []any{0, 0, []any{}}
	sites[first] = []any{1, 2, []any{}}
	sites[last] = []any{1, 3, []any{}}
	state["score"].([]any)[1] = 5
	raw, _ := json.Marshal(state)
	s.state = starlark.String(raw)
	x = run(t, s, "roll", "1")
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	if got := state["farmOffers"].(map[string]any)["3"]; got != float64(first) {
		t.Fatalf("preview %v, want first clockwise city %d", got, first)
	}
	idx := slices.IndexFunc(x.Menu, func(m []any) bool { return m[0] == "farm" && m[1] == float64(3) })
	if got := run(t, s, "step", strconv.Itoa(idx)).FarmSites[3]; got != first {
		t.Fatalf("purchase changed supporting city to %d", got)
	}
}

// specscore:verifies feature/free-play#ac:economy
// specscore:verifies feature/farm#ac:city-link
func TestFarmAfterSiege(t *testing.T) {
	for _, scenario := range []string{"rebuy", "second-city", "unrelated"} {
		s := world(t)
		x := opening(t, s, 3, "expansion", false)
		var state map[string]any
		if err := json.Unmarshal([]byte(s.state), &state); err != nil {
			t.Fatal(err)
		}
		sites := state["sites"].([]any)
		for i := range x.Sites {
			sites[i] = []any{0, 0, []any{}}
		}
		// 11 and 17 are opposite corners of tile 3. Seat two keeps a
		// distant home in all cases so elimination cannot clear the slot.
		sites[22] = []any{1, 0, [][]int{{1, 3}}}
		sites[17] = []any{2, 2, []any{}}
		sites[31] = []any{2, 1, []any{}}
		sites[39] = []any{3, 1, []any{}}
		if scenario != "rebuy" {
			sites[11] = []any{2, 2, []any{}}
			sites[0] = []any{1, 2, []any{}}
			state["farms"].([]any)[0] = 1
			state["farmSites"].([]any)[0] = 0
			state["score"] = []int{0, 2, 5, 1}
		} else {
			sites[11] = []any{1, 2, []any{}}
			state["score"] = []int{0, 2, 3, 1}
		}
		state["serial"] = 1
		state["roads"] = [][]int{{17, 22, 2}}
		state["stock"] = []int{0, 12, 11, 12}
		// Site 17 touches all three. Test farm loss separately from losing
		// the entire seat. The unrelated farm on 11 must survive.
		for _, i := range []int{3, 4, 8} {
			state["farms"].([]any)[i] = 2
			state["farmSites"].([]any)[i] = 17
		}
		if scenario == "unrelated" {
			state["farmSites"].([]any)[3] = 11
		}
		raw, _ := json.Marshal(state)
		s.state = starlark.String(raw)
		before := marketRoll(t, s, true)
		after := move(t, s, before, "attack")
		if after.Won != 0 || after.Score[2] == 0 || !slices.Equal(before.Bank[2], after.Bank[2]) {
			t.Fatal("unexpected elimination, victory or refund", after.Score)
		}
		wantOwners, wantSites := slices.Clone(before.Farms), slices.Clone(before.FarmSites)
		for i, site := range before.FarmSites {
			if site == 17 {
				wantOwners[i], wantSites[i] = 0, -1
			}
		}
		if !slices.Equal(after.Farms, wantOwners) || !slices.Equal(after.FarmSites, wantSites) {
			t.Fatal(scenario, after.Farms, after.FarmSites)
		}
		if scenario == "rebuy" {
			idx := slices.IndexFunc(after.Menu, func(m []any) bool { return m[0] == "farm" && m[1] == float64(3) })
			if idx < 0 {
				t.Fatal("slot not freed before next menu", after.Menu)
			}
			built := run(t, s, "step", strconv.Itoa(idx))
			want := slices.Clone(after.Bank[1])
			for j, n := range after.Cost["farm"] {
				want[j] -= n
			}
			if built.Farms[3] != 1 || built.FarmSites[3] != 11 || !slices.Equal(built.Bank[1], want) {
				t.Fatal("repurchase must pay full price and establish a new link", built.Bank, built.FarmSites)
			}
		} else {
			// Tile 3 pays city 11 a stone and a coin on nine. Only a
			// surviving farm supported by this city adds a second stone.
			move(t, s, after, "wait")
			income := run(t, s, "roll", "[4,5,6]")
			want := slices.Clone(after.Bank[2])
			want[0]++
			want[1] += 3
			if scenario == "unrelated" {
				want[1]++
			}
			if income.P != 2 || !slices.Equal(income.Bank[2], want) || income.Goods[2][1] != after.Goods[2][1]+1 {
				t.Fatal(scenario, "post-siege income", income.Bank[2], "want", want)
			}
		}
	}
}

// specscore:verifies feature/farm#ac:city-link
func TestFarmCannotChangeOwner(t *testing.T) {
	// Conquestor razes cities. Simulate a provider that instead transfers
	// one intact so the old owner's links must still be invalidated.
	s := world(t)
	run(t, s, "start", `["expansion","on",2]`)
	var state map[string]any
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	state["sites"].([]any)[22] = []any{2, 2, []any{}}
	state["farms"].([]any)[3] = 1
	state["farmSites"].([]any)[3] = 22
	raw, _ := json.Marshal(state)
	s.state = starlark.String(raw)
	// Without reconciliation this snapshot must fail closed.
	bad(t, s, "roll", "1")
	sel, err := packs.Compose("standard,cities-and-knights,conquestor,farm,iron-world")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := bind(sel, bot, `
def invoke(raw, op, data):
    s = json.decode(raw)
    extras[0]["reconcile"](s)
    return json.encode(s)
`)
	if err != nil {
		t.Fatal(err)
	}
	probe.state = s.state
	if fixed := run(t, probe, "step", "0"); fixed.Farms[3] != 0 || fixed.FarmSites[3] != -1 {
		t.Fatal("an intact city changing hands retained its farm")
	}
}

func TestEliminationInPlacedTurn(t *testing.T) {
	s := world(t)
	x := opening(t, s, 3, "expansion", false)
	var state map[string]any
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	// Focus on a single siege with three living seats. Seat two owns one farm.
	for i := range x.Sites {
		state["sites"].([]any)[i] = []any{0, 0, []any{}}
	}
	sites := state["sites"].([]any)
	var army [][]int
	for i := 1; i <= 17; i++ {
		army = append(army, []int{i, 3})
	}
	sites[22] = []any{1, 1, army}
	sites[17] = []any{2, 2, [][]int{}}
	sites[39] = []any{3, 1, [][]int{}}
	state["walls"].([]any)[17] = 2
	state["score"] = []int{0, 1, 2, 1}
	state["serial"] = 17
	state["roads"] = [][]int{{17, 22, 2}}
	state["stock"] = []int{0, 12, 11, 12}
	state["farms"].([]any)[3] = 2
	state["farmSites"].([]any)[3] = 17
	raw, _ := json.Marshal(state)
	s.state = starlark.String(raw)
	x = finishDiscards(t, s, run(t, s, "roll", "[1,6,6]"))
	idx := find(x, "attack")
	if idx < 0 || x.Menu[idx][3] != float64(51) || x.Walls[17] != 2 || x.Limits[2] != 9 {
		t.Fatal("placed game capped army at fixture grid", x.Menu)
	}
	x = move(t, s, x, "attack")
	if x.Turn != 1 || x.Die != 7 || x.P != 1 || !x.Maneuvered || x.Walls[17] != 0 || x.Limits[2] != 7 || x.Farms[3] != 0 || x.FarmSites[3] != -1 || x.Lost[2] != 1 || find(x, "wait") != 0 || find(x, "attack") >= 0 {
		t.Fatal(x)
	}
	x = move(t, s, x, "wait")
	if x.P != 3 || x.Turn != 2 || x.Die != 0 || x.Maneuvered {
		t.Fatal(x)
	}
}

// The upstream finite grid ends at 48. A live army is not capped there.
func TestArmyBeyondFixtureGrid(t *testing.T) {
	s, _ := New(true)
	var army [][]int
	for i := 1; i <= 17; i++ {
		army = append(army, []int{i, 3})
	}
	set(t, s, map[int][]any{18: {1, 2, [][]int{}}, 23: {2, 0, army}}, [][]int{{18, 23, 1}})
	x := run(t, s, "roll", "1")
	i := find(x, "attack")
	if i < 0 || x.Menu[i][3] != float64(51) {
		t.Fatal(x.Menu)
	}
}

// specscore:verifies feature/local-match#ac:production
// Independently trace income from each building across its adjacent tiles.
// Do not derive expected hands from the production code or a set of owners.
func TestBuildingPayouts(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		for n := 2; n <= 4; n++ {
			for _, last := range []bool{false, true} {
				s := world(t)
				x := opening(t, s, n, mode, last)
				saved := s.state
				for white := 1; white <= 6; white++ {
					for red := 1; red <= 6; red++ {
						s.state = saved
						faces := []int{white, red}
						if mode == "expansion" {
							faces = append(faces, 1)
						}
						raw, _ := json.Marshal(faces)
						got := run(t, s, "roll", string(raw))
						if !slices.Equal(got.Dice, faces) || got.Die != red+white || len(got.Awards) != 0 {
							t.Fatal("dice", got.Dice, got.Die, got.Awards)
						}
						for p := 1; p <= n; p++ {
							expect := slices.Clone(x.Bank[p])
							goods := make([]int, 3)
							if p == x.P && white+red != 7 {
								expect[0]++
								expect[1]++
								expect[(white-1)/3]++
							}
							for v, site := range x.Sites {
								if int(site[0].(float64)) != p || site[1].(float64) == 0 {
									continue
								}
								for i, tile := range x.Tiles {
									if slices.Contains(tile, v) && x.Terrain[i][1] == white+red {
										k := x.Terrain[i][0]
										expect[k]++
										if site[1].(float64) >= 2 {
											if mode == "standard" || x.Guilds[i] < 0 {
												expect[k]++
											} else {
												goods[x.Guilds[i]]++
											}
										}
									}
								}
							}
							if !slices.Equal(got.Bank[p], expect) || mode == "expansion" && !slices.Equal(got.Goods[p], goods) {
								t.Fatal(mode, n, last, faces, p, got.Bank[p], expect, got.Goods, goods)
							}
						}
					}
				}
			}
		}
	}
}

// The audit fixture places two of seat two's homes around the same brick tile.
// All commands use the actual menu, including the upgrade on turn two.
func TestSharedBrickTile(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		s, err := WithPacks(false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		x := run(t, s, "start", fmt.Sprintf(`["%s","off",2,"place"]`, mode))
		selectSite := func(v int, kind string) {
			i := slices.IndexFunc(x.Menu, func(m []any) bool { return m[0] == kind && m[1] == float64(v) })
			if i < 0 {
				t.Fatal("missing choice", kind, v, x.Menu)
			}
			x = run(t, s, "step", strconv.Itoa(i))
		}
		for i, v := range []int{41, 8, 17, 49} {
			k := "settle"
			if i >= 2 && mode == "expansion" {
				k = "city"
			}
			selectSite(v, k)
			x = run(t, s, "step", "0")
		}
		payout := func(want int) {
			before := x.Bank[2][2]
			dice := "[5,6]"
			if mode == "expansion" {
				dice = "[5,6,6]"
			}
			x = run(t, s, "roll", dice)
			if x.Bank[2][2]-before != want {
				t.Fatal(mode, x.Bank[2], before, want)
			}
		}
		if mode == "standard" {
			payout(2)
		} else {
			payout(3)
		}
		x = move(t, s, x, "wait")
		dice := "[4,6]"
		if mode == "expansion" {
			dice = "[4,6,6]"
		}
		x = run(t, s, "roll", dice)
		if x.Bank[2][4] < 2 {
			b := table(t, s)
			x = exchange(t, s, b.cmd("bank", basket{2: b.Market.Rates[2]}, basket{4: 1})).snapshot
		}
		selectSite(8, "city")
		x = move(t, s, x, "wait")
		if mode == "standard" {
			payout(3)
		} else {
			payout(4)
		}
	}
}

// specscore:verifies feature/free-play#ac:economy
func TestCentreOpening(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		for _, iron := range []bool{false, true} {
			s, err := WithPacks(false, true, iron)
			if err != nil {
				t.Fatal(err)
			}
			x := run(t, s, "start", fmt.Sprintf(`["%s","off",2,"place"]`, mode))
			// Reserve the centre for seat two's second home. The other
			// three buildings touch only a single coastal hex each.
			for j := 0; j < 4; j++ {
				i := slices.IndexFunc(x.Menu, func(m []any) bool {
					v := int(m[1].(float64))
					if j == 2 {
						return slices.Contains(x.Tiles[9], v)
					}
					n := 0
					for k, tile := range x.Tiles {
						if slices.Contains(tile, v) {
							if x.Terrain[k][1] == 5 {
								return false
							}
							n++
						}
					}
					return n == 1
				})
				if i < 0 {
					t.Fatal(mode, iron, j, "missing opening site")
				}
				v := int(x.Menu[i][1].(float64))
				want := slices.Clone(x.Bank[2])
				if j == 2 {
					for k, tile := range x.Tiles {
						if k != 9 && slices.Contains(tile, v) {
							want[x.Terrain[k][0]]++
						}
					}
					if iron {
						want[3]++
					}
				}
				before := x.Bank[2]
				x = run(t, s, "step", strconv.Itoa(i))
				if !slices.Equal(x.Bank[2], before) {
					t.Fatal("opening income arrived before the road", mode, iron, j)
				}
				x = run(t, s, "step", "0")
				if !slices.Equal(x.Bank[2], want) {
					t.Fatal(mode, iron, j, x.Bank[2], want)
				}
			}
			five, seven := "[2,3]", "[2,5]"
			if mode == "expansion" {
				five, seven = "[2,3,6]", "[2,5,6]"
			}
			// Compare seven and five from the same opening, before any
			// discard choice. The ordinary fives are out of range.
			trial := *s
			paid := run(t, &trial, "roll", seven)
			stock := slices.Clone(x.Bank[2])
			if iron {
				stock[3]++
				if mode == "expansion" {
					stock[3]++
				}
			}
			if !slices.Equal(paid.Bank[2], stock) || mode == "expansion" && !slices.Equal(paid.Goods[2], []int{0, 0, 0}) {
				t.Fatal(mode, iron, "centre payout on seven", paid.Bank[2], stock, paid.Goods)
			}
			before := x.Bank[2]
			x = run(t, s, "roll", five)
			if !slices.Equal(x.Bank[2], before) || mode == "expansion" && !slices.Equal(x.Goods[2], []int{0, 0, 0}) {
				t.Fatal(mode, iron, "unexpected centre payout on five", x.Bank[2], before, x.Goods)
			}
			x = move(t, s, x, "wait")
			x = run(t, s, "roll", five)
			offer := slices.ContainsFunc(x.Menu, func(m []any) bool { return m[0] == "farm" && m[1] == float64(9) })
			if offer != (mode == "expansion" && iron) {
				t.Fatal(mode, iron, "centre farm", offer)
			}
		}
	}
}

// specscore:verifies feature/free-play#ac:guilds
// Check every terrain after optional overrides, independently of the providers.
func TestPlacedSupplies(t *testing.T) {
	base := []int{0, 1, 4, 1, 2, 2, 0, 0, 5, -1, 0, 2, 4, 1, 5, 4, 5, 5, 4}
	numbers := []int{8, 5, 10, 9, 11, 2, 6, 8, 4, 0, 11, 3, 12, 3, 9, 6, 4, 10, 5}
	guild := []int{0, 1, -1, -1, -1, 2}
	for _, mode := range []string{"standard", "expansion"} {
		for flags := 0; flags < 8; flags++ {
			combat, farm, iron := flags&1 != 0, flags&2 != 0, flags&4 != 0
			s, err := WithPacks(combat, farm, iron)
			if err != nil {
				t.Fatal(err)
			}
			battle := "off"
			if combat {
				battle = "on"
			}
			x := run(t, s, "start", fmt.Sprintf(`["%s","%s",2,"place"]`, mode, battle))
			if len(x.Terrain) != 19 || (mode == "expansion" && len(x.Guilds) != 19) || (mode == "standard" && len(x.Guilds) != 0) {
				t.Fatal(mode, flags, x.Terrain, x.Guilds)
			}
			for i, r := range base {
				pip, bonus := numbers[i], -1
				if iron && i == 9 {
					r, pip = 3, 7
				}
				if r >= 0 {
					bonus = guild[r]
				}
				ways := 0
				for white := 1; white <= 6; white++ {
					if red := pip - white; red >= 1 && red <= 6 {
						ways++
					}
				}
				if !slices.Equal(x.Terrain[i], []int{r, pip}) || x.Odds[i] != ways || (mode == "expansion" && x.Guilds[i] != bonus) {
					t.Fatal(mode, flags, i, x.Terrain[i], x.Guilds)
				}
			}
			extra := 0
			if iron {
				extra = 1
			}
			want := map[string][]int{
				"road": {1, 0, 1, 0, 0, 0}, "settle": {1, 0, 1, 0, 1, 1}, "city": {0, 3, 0, extra, 2, 0},
				"recruit": {0, 1, 0, extra, 0, 1}, "promote": {0, 1, 0, 0, 0, 1}, "metropolis": {2, 4, 0, 0, 0, 0},
			}
			if farm {
				want["farm"] = []int{1, 1, 1, 0, 0, 0}
			}
			for action, cost := range want {
				if !slices.Equal(x.Cost[action], cost) {
					t.Fatal(mode, flags, action, x.Cost)
				}
			}
		}
	}
}
