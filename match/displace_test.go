package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

func displacing(menu [][]any) int {
	return slices.IndexFunc(menu, func(m []any) bool { return m[0] == "displace" })
}

// Every offered displacement is taken, so that whole games reach the retreat,
// also in the turn of another seat.
// specscore:verifies feature/free-play#ac:knights
func TestDisplacementsInWholeGames(t *testing.T) {
	seen := map[string]int{}
	for _, ids := range []string{"standard,cities-and-knights", "standard,cities-and-knights,conquestor"} {
		sel, err := packs.Compose(ids)
		if err != nil {
			t.Fatal(err)
		}
		combat := ids != "standard,cities-and-knights"
		// Most games never offer one. These seeds do.
		games := [][2]byte{{4, 9}, {4, 8}}
		if combat {
			games = [][2]byte{{3, 9}}
		}
		for _, game := range games {
			seats, seed := int(game[0]), game[1]
			table, err := OpenTableWith(sel, "expansion", seats, 13, [32]byte{seed, byte(seats)}, TableOptions{Classic: true})
			if err != nil {
				t.Fatal(err)
			}
			before := readKnights(t, table)
			for i := 1; table.pos.Won == 0; i++ {
				if i > 5000 {
					t.Fatal("stuck game", ids, seats, seed)
				}
				kind, move := "market", []any{}
				if index := displacing(before.Menu); index >= 0 {
					if err := table.Step(index); err != nil {
						t.Fatal(err)
					}
					move = before.Menu[index]
				} else if _, action := scoutTableAction(t, table, i); action[0] != '[' && action[0] != '{' {
					if index, err := strconv.Atoi(action); err == nil {
						move = before.Menu[index]
					}
				}
				if len(move) > 0 {
					kind = move[0].(string)
				}
				after := readKnights(t, table)
				checkKnights(t, combat, kind, before, after, seen)
				if kind == "displace" {
					checkDisplaced(t, move, before, after)
					seen[fmt.Sprint("displace ", combat)]++
				}
				if kind == "progress-retreat" {
					if after.P != table.pos.P || after.ProgressPhase != "" || after.Turn != before.Turn {
						t.Fatal("the turn did not go on", after.ProgressPhase)
					}
					if move[1] == float64(-1) {
						seen["supply"]++
					} else {
						seen["corner"]++
					}
				}
				before = after
			}
		}
	}
	for _, want := range []string{"displace false", "displace true", "corner", "supply"} {
		if seen[want] == 0 {
			t.Fatal("no game reached", want, seen)
		}
	}
	t.Log(seen)
}

func checkDisplaced(t *testing.T, move []any, before, after knightState) {
	t.Helper()
	at := func(s knightState, corner any) knight {
		i := slices.IndexFunc(s.knights(), func(k knight) bool { return float64(k.corner) == corner })
		if i < 0 {
			return knight{}
		}
		return s.knights()[i]
	}
	old, now := at(before, move[2]), at(after, move[2])
	if float64(now.id) != move[3] || now.seat != before.P || old.seat == before.P || old.home > 0 || now.rank <= old.rank {
		t.Fatal("wrong displacement", move, old, now)
	}
	if after.Progress.Active[strconv.Itoa(now.id)] || after.Progress.Active[strconv.Itoa(old.id)] != before.Progress.Active[strconv.Itoa(old.id)] {
		t.Fatal("wrong readiness", move, after.Progress.Active)
	}
	if after.ProgressPhase != "retreat" || after.P != old.seat || after.Turn != before.Turn || fmt.Sprint(after.Bank) != fmt.Sprint(before.Bank) {
		t.Fatal("the owner of the displaced knight does not decide", after.ProgressPhase, after.P)
	}
}

// specscore:verifies feature/free-play#ac:knights
func TestDisplaceThroughRestoredStates(t *testing.T) {
	pin, err := EmbeddedStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	for _, classic := range []bool{true, false} {
		game := pin.Open()
		start := withCards(guildsStart, "second")
		if classic {
			start = withClassic(guildsStart, "second")
		}
		run(t, &game, "start", start)
		read := func() (s knightState) {
			t.Helper()
			if err := json.Unmarshal([]byte(game.CommittedState()), &s); err != nil {
				t.Fatal(err)
			}
			return s
		}
		restore := func(state string) {
			t.Helper()
			if game, err = pin.Restore(state); err != nil {
				t.Fatal(err)
			}
		}
		for range 8 {
			run(t, &game, "step", scoutChoice(t, &game))
		}
		run(t, &game, "step", "0")
		var state map[string]any
		if err := json.Unmarshal([]byte(game.CommittedState()), &state); err != nil {
			t.Fatal(err)
		}
		// One road of each seat between free corners: the rival can return to
		// the corner that the attacker leaves.
		s := read()
		free := func(v int) bool { return string(s.Sites[v][0]) == "0" }
		var edges [][]int
		raw, _ := json.Marshal(state["edges"])
		_ = json.Unmarshal(raw, &edges)
		edge := edges[slices.IndexFunc(edges, func(e []int) bool { return free(e[0]) && free(e[1]) })]
		state["roads"] = []any{[]any{edge[0], edge[1], 1}, []any{edge[0], edge[1], 2}}
		state["sites"].([]any)[edge[0]] = []any{1, 0, []any{[]any{1, 2}}}
		state["sites"].([]any)[edge[1]] = []any{2, 0, []any{[]any{2, 1}}}
		state["serial"] = 2
		state["progress"].(map[string]any)["active"] = map[string]bool{"1": true, "2": true}
		raw, _ = json.Marshal(state)
		restore(string(raw))
		run(t, &game, "roll", "[1,3,1]")
		s = read()
		index := displacing(s.Menu)
		if !classic {
			if index >= 0 {
				t.Fatal("an earlier game offers a displacement")
			}
			continue
		}
		if index < 0 || fmt.Sprint(s.Menu[index]) != fmt.Sprint([]any{"displace", edge[0], edge[1], 1}) {
			t.Fatal("no displacement", s.Menu)
		}
		run(t, &game, "step", strconv.Itoa(index))
		restore(game.CommittedState())
		s = read()
		if s.P != 2 || s.ProgressPhase != "retreat" || fmt.Sprint(s.Menu) != fmt.Sprint([]any{[]any{"progress-retreat", edge[0]}}) {
			t.Fatal("wrong retreat", s.P, s.ProgressPhase, s.Menu)
		}
		bad(t, &game, "roll", "[1,3,1]")
		run(t, &game, "step", scoutChoice(t, &game))
		s = read()
		if string(s.Sites[edge[0]][2]) != "[[2,1]]" || string(s.Sites[edge[1]][2]) != "[[1,2]]" ||
			fmt.Sprint(s.Progress.Active) != "map[2:true]" || s.P != 1 || s.Turn != 1 || s.ProgressPhase != "" || displacing(s.Menu) >= 0 {
			t.Fatal("wrong position after the retreat", s)
		}
	}
}

// One road trail of seat one is cut by a knight of seat two at corner 8.
func cutTrail(t *testing.T, classic bool, corners map[int]scenarioSite, roads [][]int, active map[string]bool, cards ...string) (*Session, snapshot) {
	t.Helper()
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	start := progressStart(scoutGuilds, progressOrders)
	if classic {
		start = withClassic(start, "second")
	}
	x := run(t, s, "start", start)
	for x.Opening > 0 {
		x = run(t, s, "step", "0")
	}
	board := map[int]scenarioSite{0: {owner: 1, base: 2}, 53: {owner: 1, base: 1}, 22: {owner: 2, base: 2}, 32: {owner: 2, base: 1},
		41: {owner: 3, base: 2}, 6: {owner: 3, base: 1}, 8: {owner: 2, army: [][2]int{{1, 2}}}}
	for v, site := range corners {
		board[v] = site
	}
	roads = append([][]int{{0, 4, 1}, {4, 8, 1}, {8, 13, 1}, {13, 18, 1}, {18, 24, 1}, {36, 41, 3}, {2, 6, 3}}, roads...)
	stageScoutBoard(t, s, x, board, roads, RouteAward{Lengths: []int{0, 3, len(roads) - 7, 1}, Minimum: 5, Points: 2})
	stageScoutCards(t, s, 3, active, cards...)
	return s, scoutGuildsRoll(t, s)
}

// Classic games count Longest Route after the retreat, earlier games also
// before it. The knight goes back to the corner that it had left.
// specscore:verifies feature/local-match#ac:displace
func TestBorderWritCountsRoutes(t *testing.T) {
	for _, classic := range []bool{true, false} {
		s, x := cutTrail(t, classic, nil, [][]int{{8, 12, 2}, {12, 17, 2}, {17, 22, 2}}, map[string]bool{}, "border-writ")
		scoutRoute(t, x, 0, []int{0, 3, 3, 1}, []int{0, 3, 3, 3})
		x = stepMove(t, s, x, `["progress-play","border-writ"]`)
		x = stepMove(t, s, x, `["progress-displace",8,1]`)
		if classic {
			scoutRoute(t, x, 0, []int{0, 3, 3, 1}, []int{0, 3, 3, 3})
		} else {
			scoutRoute(t, x, 1, []int{0, 5, 3, 1}, []int{0, 5, 3, 3})
		}
		x = stepMove(t, s, x, `["progress-retreat",12]`)
		scoutRoute(t, x, 1, []int{0, 5, 3, 1}, []int{0, 5, 3, 3})
	}
}

// specscore:verifies feature/local-match#ac:displace
func TestDisplacedKnightWithoutCorner(t *testing.T) {
	s, x := cutTrail(t, true, map[int]scenarioSite{4: {owner: 1, army: [][2]int{{2, 3}}}}, [][]int{{12, 17, 2}, {17, 22, 2}}, map[string]bool{"1": true, "2": true})
	x = stepMove(t, s, x, `["displace",4,8,2]`)
	if x.P != 2 || fmt.Sprint(x.Menu) != "[[progress-retreat -1]]" {
		t.Fatal("wrong retreat", x.P, x.Menu)
	}
	scoutRoute(t, x, 0, []int{0, 3, 2, 1}, []int{0, 3, 3, 3})
	x = run(t, s, "step", "0")
	scoutRoute(t, x, 1, []int{0, 5, 2, 1}, []int{0, 5, 3, 3})
	var state knightState
	if err := json.Unmarshal([]byte(s.CommittedState()), &state); err != nil {
		t.Fatal(err)
	}
	if got := state.knights(); len(got) != 1 || got[0] != (knight{8, 0, 1, 2, 3}) || len(state.Progress.Active) != 0 || x.P != 1 {
		t.Fatal("the knight did not go back to the supply", got, state.Progress.Active)
	}
}

// A knight of seat one leaves the trail of seat two to displace another. Seat
// two gains Longest Route and enough points, and wins when its turn begins.
// specscore:verifies feature/local-match#ac:displace
func TestRouteFromDisplacementWinsNextTurn(t *testing.T) {
	corners := map[int]scenarioSite{0: {owner: 2, base: 2}, 53: {owner: 2, base: 1}, 22: {owner: 1, base: 2}, 32: {owner: 1, base: 1},
		8: {owner: 1, army: [][2]int{{1, 2}}}, 17: {owner: 3, army: [][2]int{{2, 1}}}}
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	x := run(t, s, "start", withClassic(progressStart(scoutGuilds, progressOrders), "second"))
	for x.Opening > 0 {
		x = run(t, s, "step", "0")
	}
	corners[41], corners[6] = scenarioSite{owner: 3, base: 2}, scenarioSite{owner: 3, base: 1}
	roads := [][]int{{0, 4, 2}, {4, 8, 2}, {8, 13, 2}, {13, 18, 2}, {18, 24, 2}, {8, 12, 1}, {12, 17, 1}, {17, 22, 1}, {36, 41, 3}}
	stageScoutBoard(t, s, x, corners, roads, RouteAward{Lengths: []int{0, 2, 3, 1}, Minimum: 5, Points: 2})
	stageScoutCards(t, s, 2, map[string]bool{"1": true})
	marketFixture(t, s, map[string]any{"goal": 5})
	x = scoutGuildsRoll(t, s)
	x = stepMove(t, s, x, `["displace",8,17,1]`)
	scoutRoute(t, x, 0, []int{0, 2, 3, 1}, []int{0, 3, 3, 3})
	x = stepMove(t, s, x, `["progress-retreat",-1]`)
	scoutRoute(t, x, 2, []int{0, 3, 5, 1}, []int{0, 3, 5, 3})
	if x.Won != 0 || x.P != 1 {
		t.Fatal("a rival won in the turn of seat one", x.Won)
	}
	if x = stepMove(t, s, x, `["wait"]`); x.Won != 2 {
		t.Fatal("seat two did not win at the start of its turn", x.Won, x.P)
	}
}
