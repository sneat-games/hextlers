package match

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func finishDiscards(t *testing.T, s *Session, x snapshot) snapshot {
	t.Helper()
	for i := 0; x.Discard > 0; i++ {
		if i >= 300 {
			t.Fatal("discard loop")
		}
		x = move(t, s, x, "discard")
	}
	return x
}

// specscore:verifies feature/free-play#ac:defense
func TestSevenDiscards(t *testing.T) {
	s := world(t)
	// Coastal homes keep iron in hand available to discard without producing more.
	opening(t, s, 4, "expansion", true)
	hands := [][]int{{}, {1, 0, 0, 4, 0, 0}, {7, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}}
	goods := [][]int{{}, {0, 0, 4}, {0, 0, 0}, {3, 5, 0}, {2, 2, 2}}
	// The event awards a progress card before seat two's seven-card boundary is evaluated.
	marketFixture(t, s, map[string]any{"bank": hands, "goods": goods, "levels": [][]int{{}, {0, 0, 0}, {1, 0, 0}, {0, 0, 0}, {0, 0, 0}}})
	x := run(t, s, "roll", "[6,1,1]")
	if x.Roller != 1 || x.P != 1 || x.Discard != 4 || x.Cards[2] != 1 || !reflect.DeepEqual(hands, x.Bank) || !reflect.DeepEqual(goods, x.Goods) {
		t.Fatal("unexpected roll", x.P, x.Roller, x.Discard, x.Cards)
	}
	if !reflect.DeepEqual(x.Menu, [][]any{{"discard", float64(3)}, {"discard", float64(8)}, {"discard", float64(0)}}) {
		t.Fatal(x.Menu)
	}
	bad(t, s, "decide", "[2,2,2,2]")
	bad(t, s, "step", "3")
	bad(t, s, "roll", "[1,2,3]")
	b := table(t, s)
	bad(t, s, "market", b.cmd("bank", basket{3: b.Market.Rates[3]}, basket{1}))
	bad(t, s, "market", b.cmd("offer", basket{1}, basket{0, 1}, []int{2}))
	for l := 1; l <= 3; l++ {
		for r := 1; r <= 3; r++ {
			for a := 1; a <= 3; a++ {
				if got, err := s.Run("decide", fmt.Sprintf("[%d,%d,%d,1]", l, r, a)); err != nil || got != "0" {
					t.Fatal("discard choice", got, err)
				}
			}
		}
	}
	// Choose cloth over iron. Amount owed is fixed even after falling below the limit.
	for i := 0; i < 4; i++ {
		idx := slices.IndexFunc(x.Menu, func(m []any) bool { return m[0] == "discard" && m[1] == float64(8) })
		x = run(t, s, "step", strconv.Itoa(idx))
		if x.Goods[1][2] != 3-i || x.Turn != 1 || x.Die != 7 {
			t.Fatal(i, x.Goods, x.Turn)
		}
	}
	if x.Discard != 4 || x.P != 3 || x.Menu[0][1] != float64(7) || decide(t, s, 3) != "0" {
		t.Fatal(x.Discard, x.P, x.Menu)
	}
	x = finishDiscards(t, s, x)
	if x.P != 1 || x.Turn != 1 || x.Roller != 0 || x.Die != 7 || find(x, "wait") != 0 || !slices.Equal(x.Goods[3], []int{2, 2, 0}) || !slices.Equal(x.Bank[2], hands[2]) || x.Cards[2] != 1 {
		t.Fatal("wrong recovery", x.P, x.Goods, x.Cards)
	}
}

// specscore:verifies feature/local-match#ac:discard
// specscore:verifies feature/free-play#ac:defense
func TestIronSeven(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		for _, over := range []int{0, 1} {
			// The same roll leaves every hand exactly safe or one over.
			// In order from the roller: settlement, city or metropolis,
			// distant home and a farmed city (walled in the expansion).
			s := world(t)
			x := opening(t, s, 4, mode, true)
			for v := range x.Sites {
				x.Sites[v] = []any{0, 0, []any{}}
			}
			a, b, c := x.Tiles[9][0], x.Tiles[9][2], x.Tiles[9][4]
			x.Sites[a], x.Sites[b] = []any{1, 2, []any{}}, []any{2, 1, []any{}}
			x.Sites[c], x.Sites[0] = []any{3, 2, []any{}}, []any{4, 1, []any{}}
			x.Farms[9], x.FarmSites[9] = 1, a
			hands := [][]int{{}, {4 + over, 0, 0, 0, 0, 0}, {6 + over, 0, 0, 0, 0, 0},
				{5 + over, 0, 0, 0, 0, 0}, {7 + over, 0, 0, 0, 0, 0}}
			score := []int{0, 2, 1, 2, 1}
			patch := map[string]any{"bank": hands, "sites": x.Sites, "score": score,
				"p": 2, "farms": x.Farms, "farmSites": x.FarmSites}
			dice, limit := "[6,1]", 7
			if mode == "expansion" {
				dice, limit = "[6,1,1]", 9
				x.Sites[c][1], score[3] = 3, 3
				x.Goods[1][0], x.Walls[a], x.Levels[2][0] = 2, 1, 1
				patch["goods"], patch["walls"], patch["levels"] = x.Goods, x.Walls, x.Levels
			}
			marketFixture(t, s, patch)
			y := run(t, s, "roll", dice)
			hands[1][3], hands[2][3], hands[3][3] = 3, 1, 2
			if !reflect.DeepEqual(y.Bank, hands) || !reflect.DeepEqual(y.Goods, x.Goods) ||
				!slices.Equal(y.Limits, []int{0, limit, 7, 7, 7}) || mode == "expansion" && y.Cards[2] != 1 {
				t.Fatal(mode, over, "wrong iron, other income, limit or event", y.Bank, y.Goods, y.Limits, y.Cards)
			}
			if over == 1 {
				want := [][2]int{{3, 4}, {4, 4}, {1, (limit + 1) / 2}}
				if y.P != 2 || y.Roller != 2 || y.Discard != 4 || !slices.Equal(y.Queue, want) {
					t.Fatal(mode, "debts before first choice", y.P, y.Roller, y.Discard, y.Queue)
				}
				// The newly earned iron is immediately available to discard.
				i := slices.IndexFunc(y.Menu, func(m []any) bool { return m[0] == "discard" && m[1] == float64(3) })
				y = run(t, s, "step", strconv.Itoa(i))
				if y.Bank[2][3] != 0 || y.Discard != 3 || !slices.Equal(y.Queue, want) {
					t.Fatal(mode, "changed debts after discarding iron", y.Bank, y.Discard, y.Queue)
				}
				y = finishDiscards(t, s, y)
				// Timeout defaults discard from the largest pile, with wood
				// first on ties. Seat one keeps both paper behind its wall.
				final := [][]int{{}, {2, 0, 0, 2, 0, 0}, {4, 0, 0, 0, 0, 0},
					{2, 0, 0, 2, 0, 0}, {4, 0, 0, 0, 0, 0}}
				if mode == "expansion" {
					final[1][0] = 1
				}
				if !reflect.DeepEqual(y.Bank, final) || !reflect.DeepEqual(y.Goods, x.Goods) {
					t.Fatal(mode, "wrong final hands after timeout", y.Bank, y.Goods, "want", final, x.Goods)
				}
			}
			if y.P != 2 || y.Roller != 0 || y.Discard != 0 || len(y.Queue) != 0 || find(y, "wait") != 0 {
				t.Fatal(mode, over, "expected roller's action phase", y.P, y.Roller, y.Discard, y.Queue)
			}
		}
	}
}

// specscore:verifies feature/free-play#ac:defense
func TestCityWalls(t *testing.T) {
	s := world(t)
	// Keep the wall boundary independent of the iron mountain.
	opening(t, s, 2, "expansion", true)
	marketFixture(t, s, map[string]any{"bank": [][]int{{}, {4, 6, 4, 0, 1, 1}, {0, 0, 0, 0, 0, 0}}, "levels": [][]int{{}, {2, 0, 0}, {0, 0, 0}}})
	x := run(t, s, "roll", "[1,2,6]")
	i := find(x, "wall")
	if i < 0 || x.Limits[1] != 7 || !slices.Equal(x.Cost["wall"], []int{0, 0, 2, 0, 0, 0}) {
		t.Fatal("wall missing", x.Menu, x.Limits)
	}
	v := int(x.Menu[i][1].(float64))
	y := move(t, s, x, "wall")
	x.Bank[1][2] -= 2
	if y.Walls[v] != 1 || y.Limits[1] != 9 || y.Limits[2] != 7 || !reflect.DeepEqual(x.Bank, y.Bank) || find(y, "wall") >= 0 || y.Turn != x.Turn || find(y, "wait") != 0 {
		t.Fatal(y.Walls, y.Bank, y.Limits)
	}
	upgraded := *s
	z := move(t, &upgraded, y, "metropolis")
	if z.Sites[v][1] != float64(3) || z.Walls[v] != 1 || z.Limits[1] != 9 {
		t.Fatal("wall lost on upgrade", z.Sites[v], z.Walls, z.Limits)
	}
	move(t, s, y, "wait")
	saved := s.state
	for _, n := range []int{9, 10, 11} {
		s.state = saved
		marketFixture(t, s, map[string]any{"bank": [][]int{{}, {n, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}}})
		z := run(t, s, "roll", "[2,5,6]")
		if n == 9 && (z.P != 2 || z.Discard != 0) || n > 9 && (z.P != 1 || z.Discard != 5) {
			t.Fatal(n, z.P, z.Discard)
		}
		if z = finishDiscards(t, s, z); z.P != 2 || z.Turn != 2 || z.Walls[v] != 1 {
			t.Fatal(n, z.P, z.Turn)
		}
	}
}

// specscore:verifies feature/free-play#ac:defense
func TestWallSupply(t *testing.T) {
	s := world(t)
	x := opening(t, s, 2, "expansion", false)
	for v := range x.Sites {
		x.Sites[v] = []any{0, 0, []any{}}
	}
	for _, v := range []int{0, 11, 22, 53} {
		x.Sites[v] = []any{1, 2, []any{}}
	}
	x.Sites[22][1] = 3
	x.Sites[39] = []any{2, 2, []any{}}
	marketFixture(t, s, map[string]any{"sites": x.Sites, "score": []int{0, 9, 2},
		"bank":  [][]int{{}, {0, 0, 8, 0, 0, 0}, {0, 0, 0, 0, 0, 0}},
		"goods": [][]int{{}, {1, 0, 0}, {0, 0, 0}}})
	x = marketRoll(t, s, true)
	if find(x, "improve") < 0 {
		t.Fatal("missing track zero")
	}
	for i, v := range []int{0, 11, 22} {
		x = move(t, s, x, "wall")
		if x.Limits[1] != 9+i*2 || x.Walls[v] != 1 || x.Bank[1][2] != 6-i*2 {
			t.Fatal("bad wall", v, x.Walls, x.Limits)
		}
	}
	if find(x, "wall") >= 0 || x.Walls[53] != 0 || x.Walls[39] != 0 {
		t.Fatal("fourth wall", x.Menu)
	}
}
