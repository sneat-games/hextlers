package match

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// The spiral runs over the eighteen numbers from a corner tile inwards.
var spiralNumbers = []int{5, 2, 6, 3, 8, 10, 9, 12, 11, 4, 8, 10, 9, 4, 5, 6, 3, 11}

// islandBox holds the nineteen terrain tiles, the desert first.
var islandBox = []int{-1, wood, wood, wood, wood, stone, stone, stone, brick, brick, brick,
	grain, grain, grain, grain, wool, wool, wool, wool}

type hexCell struct{ q, r int }

// Counterclockwise from the right, rows run from the top.
var hexSteps = []hexCell{{1, 0}, {1, -1}, {0, -1}, {-1, 0}, {-1, 1}, {0, 1}}

func hexIndex() map[hexCell]int {
	at := map[hexCell]int{}
	for r := -2; r <= 2; r++ {
		for q := -2; q <= 2; q++ {
			if q+r >= -2 && q+r <= 2 {
				at[hexCell{q, r}] = len(at)
			}
		}
	}
	return at
}

func spiral(at map[hexCell]int, corner int) []int {
	var path []int
	for _, ring := range []int{2, 1} {
		for k := range 6 {
			a, b := hexSteps[(corner+k)%6], hexSteps[(corner+k+1)%6]
			for i := range ring {
				path = append(path, at[hexCell{a.q*(ring-i) + b.q*i, a.r*(ring-i) + b.r*i}])
			}
		}
	}
	return append(path, at[hexCell{}])
}

func shuffledTerrain(at map[hexCell]int, order []int, corner int) ([][]int, int) {
	terrain, desert := make([][]int, 19), 0
	for i := range terrain {
		terrain[i] = []int{islandBox[order[i]], 0}
		if terrain[i][0] < 0 {
			desert = i
		}
	}
	next := 0
	for _, tile := range spiral(at, corner) {
		if tile != desert {
			terrain[tile][1] = spiralNumbers[next]
			next++
		}
	}
	return terrain, desert
}

// checklist: board.01 board.02 board.03 board.04 board.05 board.06 board.07 board.10 board.11 board.12 board.13 board.14
// checklist: board.15 robber.01 robber.02 opening.02 opening.03 opening.04 opening.05 opening.06 opening.07 opening.08
// checklist: opening.09 opening.10 opening.11 opening.12 opening.13 opening.14 opening.15 opening.18 turn.01 turn.03
// checklist: turn.06 turn.09 score.01 score.02 levels.01 ship.01
func TestRulebookOpening(t *testing.T) {
	r, at, harbours := rulebookRand(1), hexIndex(), map[string]bool{}
	red := func(n int) bool { return n == 6 || n == 8 }
	for i := range rounds(t, 60) {
		seats, cities := 2+i%3, i/3%2 == 1
		order, corner, coast, first := r.Perm(19), r.IntN(6), r.Perm(6), 1+r.IntN(seats)
		g, err := startRulebook(t, cities, seats, []any{"shuffled", order, corner, coast}, fields{"first": first})
		if err != nil {
			t.Fatal(err)
		}
		s, a := g.state(), g.atlas()
		if g.try("roll", "[1,2]") == nil || g.try("roll", "[1,2,3]") == nil {
			t.Fatal("rolled before the pieces stand")
		}
		terrain, desert := shuffledTerrain(at, order, corner)
		if text(s["terrain"]) != text(terrain) {
			t.Fatal("terrain", text(s["terrain"]), "want", terrain)
		}
		for i, odds := range wholes(s["odds"]) {
			ways := 0
			for dice := range 36 {
				if terrain[i][1] == dice/6+dice%6+2 {
					ways++
				}
			}
			if odds != ways {
				t.Fatal("dots on", terrain[i], odds, ways)
			}
		}
		edges := 0
		for _, around := range a.beside {
			edges += len(around)
		}
		if len(a.tiles) != 19 || len(a.beside) != 54 || edges != 2*72 {
			t.Fatal("shape", len(a.tiles), len(a.beside), edges)
		}
		for cell, tile := range at {
			for _, step := range hexSteps {
				if next, ok := at[hexCell{cell.q + step.q, cell.r + step.r}]; ok && red(terrain[tile][1]) && red(terrain[next][1]) {
					t.Fatal("two red numbers touch", corner, desert)
				}
			}
		}
		checkPorts(t, s, a)
		if want := map[bool]int{false: desert, true: -1}[cities]; whole(s["robber"]) != want {
			t.Fatal("robber", s["robber"], "want", want)
		}
		if cities && text(s["levels"]) != text(append([][]int{{}}, slices.Repeat([][]int{{0, 0, 0}}, seats)...)) {
			t.Fatal("levels", s["levels"])
		}
		if cities && whole(s["barbarians"]) != 0 {
			t.Fatal("ship", s["barbarians"])
		}
		harbours[text(s["market"].(fields)["ports"])] = true
		playOpening(t, r, g, a, terrain, first)
	}
	if len(harbours) < 2 {
		t.Fatal("the coast is always the same")
	}
}

func checkPorts(t *testing.T, s fields, a atlas) {
	t.Helper()
	kinds, corners := map[int]int{}, map[int]bool{}
	for _, raw := range s["market"].(fields)["ports"].([]any) {
		port, coast := wholes(raw), 0
		for _, tile := range a.tiles {
			if slices.Contains(tile, port[0]) && slices.Contains(tile, port[1]) {
				coast++
			}
		}
		if coast != 1 || !slices.Contains(a.beside[port[0]], port[1]) {
			t.Fatal("port away from the coast", port)
		}
		kinds[port[2]]++
		corners[port[0]], corners[port[1]] = true, true
	}
	if text(kinds) != text(map[int]int{-1: 4, wood: 1, stone: 1, brick: 1, grain: 1, wool: 1}) || len(corners) != 18 {
		t.Fatal("ports", kinds, len(corners))
	}
}

// playOpening places by random choice and predicts every menu and hand.
func playOpening(t *testing.T, r *rand.Rand, g *rulebookGame, a atlas, terrain [][]int, first int) {
	t.Helper()
	p, hands, order := newLayout(), make([][]int, g.seats+1), []int{}
	for i := range g.seats {
		order = append(order, (first-1+i)%g.seats+1)
	}
	for seat := range hands {
		hands[seat] = make([]int, cardKinds)
	}
	back := slices.Clone(order)
	slices.Reverse(back)
	for i, seat := range append(order, back...) {
		second := i >= g.seats
		kind, level := "settle", 1
		if second && g.cities {
			kind, level = "city", 2
		}
		var want []string
		for v := range p.owner {
			if p.level[v] == 0 && !slices.ContainsFunc(a.beside[v], func(w int) bool { return p.level[w] > 0 }) {
				want = append(want, text([]any{kind, v}))
			}
		}
		if g.turn() != seat || !sameMoves(g.menu(), want) {
			t.Fatal("place", i, "seat", g.turn(), "want", seat, g.menu())
		}
		pick := want[r.IntN(len(want))]
		var corner int
		scan(t, pick, &corner)
		g.must(pick)
		p.home(corner, seat, level)
		want = nil
		for _, w := range a.beside[corner] {
			if e := side(corner, w); p.roads[e] == 0 {
				want = append(want, text([]any{"road", e[0], e[1]}))
			}
		}
		if g.turn() != seat || !sameMoves(g.menu(), want) || text(g.hand(seat)) != text(hands[seat]) {
			t.Fatal("first road", i, g.menu(), want, g.hand(seat), hands[seat])
		}
		pick = want[r.IntN(len(want))]
		var x, y int
		scan(t, pick, &x, &y)
		g.must(pick)
		p.road(seat, x, y)
		for tile, around := range a.tiles {
			if kind := terrain[tile][0]; second && kind >= 0 && slices.Contains(around, corner) {
				hands[seat][kind]++
			}
		}
	}
	for seat := 1; seat <= g.seats; seat++ {
		if text(g.hand(seat)) != text(hands[seat]) || wholes(g.state()["stock"])[seat] != 13 {
			t.Fatal("after the opening", seat, g.hand(seat), hands[seat], g.state()["stock"])
		}
	}
	if g.turn() != first || !slices.Equal(wholes(g.state()["score"]), p.score(g.seats, 0)) {
		t.Fatal("first turn", g.turn(), "want", first, g.state()["score"])
	}
	if got := g.menu(); len(got) > 0 && !slices.Equal(got, []string{`["wait"]`}) {
		t.Fatal("actions before the roll", got)
	}
	if g.state()["before"] == true {
		g.must(`["wait"]`)
	}
	for _, dice := range [][]int{{0, 3, 1}, {3, 7, 1}, {7, 1, 1}} {
		if g.try("roll", text(dice[:len(dice)-map[bool]int{true: 0, false: 1}[g.cities]])) == nil {
			t.Fatal("rolled", dice)
		}
	}
	g.roll(1, 1, 1)
	g.must(`["wait"]`)
	if g.turn() != first%g.seats+1 {
		t.Fatal("second turn", g.turn())
	}
}

// checklist: board.08 board.09
func TestRulebookFirstIslands(t *testing.T) {
	for _, cities := range []bool{false, true} {
		g, err := startRulebook(t, cities, 4, []any{"intro", 0, -1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Rows from the top. The numbers were read from the printed boards.
		want := `[[-1,0],[4,8],[5,11],[2,6],[5,3],[0,4],[1,9],[0,10],[4,5],[2,12],[0,11],[5,5],[4,2],[2,9],[1,4],[0,8],[1,6],[4,3],[5,10]]`
		if cities {
			want = `[[2,6],[1,2],[2,5],[0,3],[1,9],[-1,0],[0,10],[0,8],[4,4],[2,11],[5,3],[4,8],[5,10],[4,5],[1,6],[5,4],[4,9],[5,12],[0,11]]`
		}
		if text(g.state()["terrain"]) != want {
			t.Fatal(cities, text(g.state()["terrain"]))
		}
		checkPorts(t, g.state(), g.atlas())
	}
	g, err := startRulebook(t, false, 4, []any{"intro", 1, -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The cards of the second homes, as the printed setup hands them out.
	for seat, want := range [][]int{1: {wood, grain, wool}, 2: {stone, brick, grain}, 3: {brick, grain, wool}, 4: {brick, brick, grain}} {
		hand := make([]int, cardKinds)
		for _, kind := range want {
			hand[kind]++
		}
		if seat > 0 && !slices.Equal(g.hand(seat), hand) {
			t.Fatal("seat", seat, g.hand(seat), hand)
		}
	}
	if !slices.Equal(wholes(g.state()["score"]), []int{0, 2, 2, 2, 2}) {
		t.Fatal(g.state()["score"])
	}
}

// randomRoads grows a network for every seat around one home.
func randomRoads(r *rand.Rand, a atlas, p *layout, seats, count int) {
	for seat := 1; seat <= seats; seat++ {
		v := r.IntN(54)
		for p.owner[v] != 0 {
			v = r.IntN(54)
		}
		p.home(v, seat, 1)
		ends := []int{v}
		for range count {
			from := ends[len(ends)-1-r.IntN(min(3, len(ends)))]
			to := a.beside[from][r.IntN(len(a.beside[from]))]
			if _, taken := p.roads[side(from, to)]; !taken {
				p.road(seat, from, to)
				ends = append(ends, to)
			}
		}
	}
}

// checklist: build.06 build.07 build.08 build.10 build.11 build.12 score.03 score.05 route.01 route.02 route.04
// checklist: route.05 route.06 route.07 route.08 route.09
func TestRulebookRoads(t *testing.T) {
	r := rulebookRand(2)
	moved, cut := 0, 0
	tables := map[string]*rulebookGame{}
	for i := range rounds(t, 900) {
		seats, cities := 2+i%3, i/3%2 == 1
		key := fmt.Sprint(seats, cities)
		if tables[key] == nil {
			tables[key] = openRulebook(t, cities, seats, nil)
		}
		g := tables[key].fork()
		a, p := tables["2 false"].atlas(), newLayout()
		randomRoads(r, a, p, seats, 12)
		before := p.lengths(a, seats)
		holder := awarded(before, r.IntN(seats+1), 5)
		g.lay(p, func(s fields) {
			give(s, 1, 4, 0, 4, 0, 1, 1)
			s["route"] = fields{"holder": holder, "lengths": before, "minimum": 5, "points": 2}
			s["goal"] = 30
		})
		g.roll(1, 2, 3)
		var want []string
		reached := func(v int) bool {
			return slices.ContainsFunc(a.beside[v], func(w int) bool { return p.roads[side(v, w)] == 1 })
		}
		for v := range p.owner {
			free := p.owner[v] == 0 && reached(v)
			for _, w := range a.beside[v] {
				free = free && p.level[w] == 0
				if e := side(v, w); p.roads[e] == 0 && (p.owner[v] == 1 || p.owner[v] == 0 && reached(v)) {
					want = append(want, text([]any{"road", e[0], e[1]}))
				}
			}
			if free {
				want = append(want, text([]any{"settle", v}))
			}
		}
		if got := g.menu("road", "settle"); !sameMoves(got, want) {
			t.Fatal("places to build", i, got, want)
		}
		if len(want) == 0 {
			continue
		}
		pick := want[r.IntN(len(want))]
		if homes := g.menu("settle"); len(homes) > 0 && r.IntN(2) == 0 {
			pick = homes[r.IntN(len(homes))]
		}
		g.must(pick)
		var x, y int
		if n, _ := fmt.Sscanf(pick, `["road",%d,%d]`, &x, &y); n == 2 {
			p.road(1, x, y)
		} else {
			scan(t, pick, &x)
			p.home(x, 1, 1)
		}
		after := p.lengths(a, seats)
		next := awarded(after, holder, 5)
		route := g.state()["route"].(fields)
		if !slices.Equal(wholes(route["lengths"]), after) || whole(route["holder"]) != next ||
			!slices.Equal(wholes(g.state()["score"]), p.score(seats, next)) {
			t.Fatal("route", i, text(route), after, next, g.state()["score"])
		}
		if next != holder {
			moved++
		}
		for seat := range after {
			if after[seat] < before[seat] {
				cut++
			}
		}
	}
	if moved == 0 || cut == 0 {
		t.Fatal("the positions never moved the award or cut a road", moved, cut)
	}
}

// checklist: score.06 score.07 score.08 score.09 score.11 development.11 development.12
func TestRulebookWinner(t *testing.T) {
	r := rulebookRand(3)
	now, later := 0, 0
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a := table.atlas()
		ring := a.tiles[9]
		corners := a.apart(t, 12, ring[0], ring[1])
		goal := map[bool]int{false: 10, true: 13}[table.cities]
		if whole(table.state()["goal"]) != goal {
			t.Fatal("goal", table.state()["goal"])
		}
		for i := range rounds(t, 40) {
			g, p, seats := table.fork(), newLayout(), table.seats
			active, next := 1+r.IntN(seats), 0
			shown, hidden, defence := make([]int, seats+1), make([]int, seats+1), make([]int, seats+1)
			for seat := 1; seat <= seats; seat++ {
				for range 1 + r.IntN(12/seats) {
					level := 1 + r.IntN(2)
					p.home(corners[next], seat, level)
					shown[seat] += level
					next++
				}
				missing := max(0, goal-shown[seat]-2+r.IntN(4))
				if g.cities {
					defence[seat] = min(missing, 6)
					shown[seat] += defence[seat]
				} else {
					hidden[seat] = min(missing, 5)
				}
			}
			p.road(active, ring[0], ring[1])
			g.lay(p, func(s fields) {
				onTurn(s, active)
				give(s, active, plenty...)
				if g.cities {
					s["progress"].(fields)["defence"] = defence
					return
				}
				hands := make([][]string, seats+1)
				for seat := range hands {
					hands[seat] = slices.Repeat([]string{"charter"}, hidden[seat])
				}
				s["development"].(fields)["hands"], s["cards"] = hands, hidden
			})
			g.roll(1, 2, 3)
			wins := func(seat int) int {
				if shown[seat]+hidden[seat] >= goal {
					return seat
				}
				return 0
			}
			if g.choose(`["road"`); whole(g.state()["won"]) != wins(active) {
				t.Fatal("own turn", i, active, shown, hidden, g.state()["won"])
			}
			if wins(active) > 0 {
				now++
				continue
			}
			if !slices.Equal(wholes(g.state()["score"]), shown) {
				t.Fatal("the open score tells hidden points", g.state()["score"], shown)
			}
			g.must(`["wait"]`)
			follower := active%seats + 1
			if whole(g.state()["won"]) != wins(follower) || g.turn() != follower {
				t.Fatal("start of the next turn", i, follower, shown, hidden, g.state()["won"])
			}
			if wins(follower) > 0 {
				later++
				if len(g.menu()) > 0 {
					t.Fatal("moves after the end", g.menu())
				}
			}
		}
	})
	if now == 0 || later == 0 {
		t.Fatal("no game was won", now, later)
	}
}

// Points that a rival gains in my turn win only when that rival is on turn.
//
// checklist: turn.05 score.08 score.09
func TestRulebookPointsInAnotherTurn(t *testing.T) {
	for _, hero := range []int{1, 2} {
		g := openRulebook(t, true, 3, nil)
		corners, p := g.atlas().apart(t, 6), newLayout()
		for seat := 1; seat <= 3; seat++ {
			p.home(corners[seat], seat, 1)
		}
		p.home(corners[5], hero, 1)
		p.post(corners[4], hero, 1, 2)
		g.lay(p, func(s fields) {
			points := make([]int, 4)
			points[hero] = 5
			s["progress"].(fields)["defence"], s["goal"] = points, 8
			s["progress"].(fields)["active"], s["barbarians"] = fields{"1": true}, 6
		})
		g.roll(1, 2, 6)
		if want := map[int]int{1: 1, 2: 0}[hero]; whole(g.state()["won"]) != want {
			t.Fatal("seat", hero, "won", g.state()["won"])
		}
		if hero == 2 {
			if g.must(`["wait"]`); whole(g.state()["won"]) != 2 {
				t.Fatal("seat 2 did not win at the start of its turn", g.state()["score"])
			}
		}
	}
}
