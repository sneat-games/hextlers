package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"go.starlark.net/starlark"
)

const scoutGuilds = `["expansion","off",3,"place",{"untilWon":13},["center",0,-1]]`

func scoutGuildsOpening(t *testing.T, profile, orders string) (*Session, snapshot) {
	t.Helper()
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	x := run(t, s, "start", progressStart(profile, orders))
	for x.Opening > 0 {
		x = run(t, s, "step", "0")
	}
	return s, x
}

type scenarioSite struct {
	owner, base int
	army        [][2]int
}

// Use real island corners and the normal turn entry point. The pieces and
// wallets describe a reachable late position without replaying setup rolls.
func stageScoutBoard(t *testing.T, s *Session, x snapshot, corners map[int]scenarioSite, roads [][]int, award RouteAward) {
	t.Helper()
	sites := make([][]any, len(x.Sites))
	stock, scores, wallets := make([]int, len(x.Score)), make([]int, len(x.Score)), make([][]int, len(x.Score))
	for seat := 1; seat < len(wallets); seat++ {
		stock[seat] = 15
		wallets[seat] = make([]int, 6)
	}
	wallets[0] = []int{}
	for v := range sites {
		site := corners[v]
		army := site.army
		if army == nil {
			army = [][2]int{}
		}
		sites[v] = []any{site.owner, site.base, army}
		scores[site.owner] += site.base
	}
	for _, road := range roads {
		stock[road[2]]--
	}
	if award.Holder > 0 {
		scores[award.Holder] += award.Points
	}
	marketFixture(t, s, map[string]any{"sites": sites, "roads": roads, "stock": stock, "score": scores, "bank": wallets, "route": award})
}

func stageScoutCards(t *testing.T, s *Session, serial int, active map[string]bool, cards ...string) {
	t.Helper()
	var state struct {
		Progress map[string]any
		Score    []int
	}
	if err := json.Unmarshal([]byte(s.CommittedState()), &state); err != nil {
		t.Fatal(err)
	}
	hands, counts := make([][]string, len(state.Score)), make([]int, len(state.Score))
	for seat := range hands {
		hands[seat] = []string{}
	}
	hands[1], counts[1] = append([]string{}, cards...), len(cards)
	state.Progress["hands"] = hands
	state.Progress["active"] = active
	marketFixture(t, s, map[string]any{"progress": state.Progress, "cards": counts, "serial": serial})
}

func scoutGuildsRoll(t *testing.T, s *Session) snapshot {
	t.Helper()
	run(t, s, "step", "0")
	return marketRoll(t, s, true)
}

func scoutProgressStep(t *testing.T, s *Session, x snapshot, want ...string) snapshot {
	t.Helper()
	answer := decide(t, s, x.P)
	index, err := strconv.Atoi(answer)
	if err != nil || index < 0 || index >= len(x.Menu) {
		t.Fatalf("seat %d returned %s for %v", x.P, answer, x.Menu)
	}
	selected, err := json.Marshal(x.Menu[index])
	if err != nil || !slices.Contains(want, string(selected)) {
		t.Fatalf("seat %d chose %s, expected %v, from %v", x.P, selected, want, x.Menu)
	}
	return run(t, s, "step", answer)
}

func scoutRoute(t *testing.T, x snapshot, holder int, lengths, scores []int) {
	t.Helper()
	if x.Route == nil || x.Route.Holder != holder || !slices.Equal(x.Route.Lengths, lengths) || !slices.Equal(x.Score, scores) {
		t.Fatalf("route = %+v, scores %v, want holder %d, lengths %v, scores %v", x.Route, x.Score, holder, lengths, scores)
	}
}

func rivalAwardBoard() (map[int]scenarioSite, [][]int) {
	corners := map[int]scenarioSite{
		22: {owner: 1, base: 2}, 53: {owner: 1, base: 1},
		0: {owner: 2, base: 2}, 32: {owner: 2, base: 1},
		41: {owner: 3, base: 2}, 6: {owner: 3, base: 1},
	}
	roads := [][]int{
		{8, 12, 1}, {12, 17, 1}, {17, 22, 1}, {49, 53, 1},
		{0, 4, 2}, {4, 8, 2}, {8, 13, 2}, {13, 18, 2}, {18, 24, 2}, {32, 37, 2},
		{36, 41, 3}, {2, 6, 3},
	}
	return corners, roads
}

func TestScoutCutsLongestRouteWithKnight(t *testing.T) {
	for _, recruit := range []bool{false, true} {
		t.Run(fmt.Sprintf("recruit=%t", recruit), func(t *testing.T) {
			s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
			corners, roads := rivalAwardBoard()
			if !recruit {
				corners[12] = scenarioSite{owner: 1, army: [][2]int{{1, 2}}}
			}
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Holder: 2, Lengths: []int{0, 3, 5, 1}, Minimum: 5, Points: 2})
			if recruit {
				marketFixture(t, s, map[string]any{"bank": [][]int{{}, {0, 1, 0, 0, 0, 1}, make([]int, 6), make([]int, 6)}})
			} else {
				stageScoutCards(t, s, 1, map[string]bool{"1": true})
			}
			x = scoutGuildsRoll(t, s)
			scoutRoute(t, x, 2, []int{0, 3, 5, 1}, []int{0, 3, 5, 3})
			decoy, cut := `["move",12,17,1]`, `["move",12,8,1]`
			if recruit {
				decoy, cut = `["recruit",17]`, `["recruit",8]`
			}
			if !containsMove(x, decoy) {
				t.Fatal("expected a legal alternative that leaves the route open", x.Menu)
			}
			x = scoutProgressStep(t, s, x, cut)
			scoutRoute(t, x, 0, []int{0, 3, 3, 1}, []int{0, 3, 3, 3})
		})
	}
}

func containsMove(x snapshot, want string) bool {
	for _, move := range x.Menu {
		encoded, _ := json.Marshal(move)
		if string(encoded) == want {
			return true
		}
	}
	return false
}

func TestScoutRightOfWayChangesLongestRoute(t *testing.T) {
	t.Run("remove the rival open end", func(t *testing.T) {
		s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
		corners, roads := rivalAwardBoard()
		stageScoutBoard(t, s, x, corners, roads, RouteAward{Holder: 2, Lengths: []int{0, 3, 5, 1}, Minimum: 5, Points: 2})
		stageScoutCards(t, s, 0, map[string]bool{}, "right-of-way")
		x = scoutGuildsRoll(t, s)
		x = scoutProgressStep(t, s, x, `["progress-play","right-of-way"]`)
		if !containsMove(x, `["progress-remove",32,37]`) {
			t.Fatal("expected a legal decoy road, disconnected from the award")
		}
		x = scoutProgressStep(t, s, x, `["progress-remove",18,24]`)
		scoutRoute(t, x, 0, []int{0, 3, 4, 1}, []int{0, 3, 3, 3})
		if x.Stock[2] != 10 || find(x, "progress-build") >= 0 {
			t.Fatal("rival removal should return its piece without a free build", x.Stock, x.Menu)
		}
	})
	t.Run("redeploy own spur and claim the award", func(t *testing.T) {
		s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
		corners := map[int]scenarioSite{
			0: {owner: 1, base: 2}, 53: {owner: 1, base: 1},
			22: {owner: 2, base: 2}, 32: {owner: 2, base: 1},
			41: {owner: 3, base: 2}, 6: {owner: 3, base: 1},
		}
		roads := [][]int{{0, 4, 1}, {4, 8, 1}, {8, 13, 1}, {13, 18, 1}, {49, 53, 1}, {17, 22, 2}, {32, 37, 2}, {36, 41, 3}, {2, 6, 3}}
		stageScoutBoard(t, s, x, corners, roads, RouteAward{Lengths: []int{0, 4, 1, 1}, Minimum: 5, Points: 2})
		stageScoutCards(t, s, 0, map[string]bool{}, "right-of-way")
		x = scoutGuildsRoll(t, s)
		x = scoutProgressStep(t, s, x, `["progress-play","right-of-way"]`)
		x = scoutProgressStep(t, s, x, `["progress-remove",49,53]`)
		scoutRoute(t, x, 0, []int{0, 4, 1, 1}, []int{0, 3, 3, 3})
		wallet := x.Bank[1]
		x = scoutProgressStep(t, s, x, `["progress-build",18,23]`, `["progress-build",18,24]`)
		scoutRoute(t, x, 1, []int{0, 5, 1, 1}, []int{0, 5, 3, 3})
		if x.Stock[1] != 10 || !slices.Equal(x.Bank[1], wallet) {
			t.Fatal("free road used a paid build", x.Stock, x.Bank[1])
		}
	})
}

// specscore:verifies feature/scout#ac:routes
// specscore:verifies feature/local-match#ac:longest-route
func TestScoutDoesNotGiveAwayVacantLongestRoute(t *testing.T) {
	const profile = `["expansion","off",4,"place",{"untilWon":6},["center",0,-1]]`
	for _, direct := range []bool{false, true} {
		name := "tied rivals leave the award vacant"
		if direct {
			name = "unique five-road rival takes the award and wins"
		}
		t.Run(name, func(t *testing.T) {
			s, x := scoutGuildsOpening(t, profile, progressOrders)
			corners := map[int]scenarioSite{
				17: {owner: 1, base: 2}, 11: {owner: 1, base: 1},
				12: {owner: 1, army: [][2]int{{1, 2}}},
				0:  {owner: 2, base: 2}, 2: {owner: 2, base: 1},
				16: {owner: 3, base: 2}, 26: {owner: 3, base: 1},
				40: {owner: 4, base: 2}, 46: {owner: 4, base: 2},
			}
			roads := [][]int{
				{8, 12, 1}, {12, 17, 1}, {17, 22, 1}, {7, 11, 1},
				{0, 4, 2}, {4, 8, 2}, {8, 13, 2}, {13, 18, 2}, {18, 24, 2}, {24, 30, 2}, {2, 5, 2},
				{16, 21, 3}, {21, 27, 3}, {27, 33, 3}, {33, 38, 3}, {38, 43, 3}, {26, 32, 3},
				{40, 45, 4}, {45, 49, 4}, {49, 53, 4}, {50, 53, 4}, {46, 50, 4},
			}
			lengths, scores := []int{0, 3, 6, 5, 5}, []int{0, 3, 5, 3, 4}
			if direct {
				delete(corners, 11)
				corners[16], corners[39] = scenarioSite{owner: 1, base: 2}, scenarioSite{owner: 3, base: 2}
				for _, road := range roads {
					if road[2] == 3 && road[0] != 26 {
						road[2] = 1
					}
				}
				roads = slices.Delete(roads[:len(roads)-1], 3, 4)
				roads = append(roads, []int{42, 46, 4}, []int{39, 43, 3})
				lengths, scores = []int{0, 5, 6, 1, 4}, []int{0, 4, 5, 3, 4}
			}
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Holder: 2, Lengths: lengths, Minimum: 5, Points: 2})
			stageScoutCards(t, s, 1, map[string]bool{"1": true}, "right-of-way")
			x = scoutGuildsRoll(t, s)
			scoutRoute(t, x, 2, lengths, scores)
			x = scoutProgressStep(t, s, x, `["move",12,8,1]`)
			if direct {
				scoutRoute(t, x, 1, []int{0, 5, 4, 1, 4}, []int{0, 6, 3, 3, 4})
				if x.Won != 1 {
					t.Fatal("the knight should transfer the award and win", x.Won)
				}
				return
			}
			scoutRoute(t, x, 0, []int{0, 3, 4, 5, 5}, []int{0, 3, 3, 3, 4})
			if x.Won != 0 {
				t.Fatal("equal longest routes should leave the award vacant", x.Won)
			}
			x = move(t, s, x, "progress-play")
			const gift = `["progress-remove",38,43]`
			if !containsMove(x, gift) {
				t.Fatal("the exposed end of the red route should be legal to remove", x.Menu)
			}
			forced := *s
			safe := run(t, s, "step", decide(t, s, x.P))
			if safe.Won != 0 || safe.Route.Holder == 4 {
				t.Fatal("Scout should avoid handing Green the vacant award", safe.Won, safe.Route)
			}
			for i, choice := range x.Menu {
				raw, _ := json.Marshal(choice)
				if string(raw) == gift {
					other := run(t, &forced, "step", strconv.Itoa(i))
					scoutRoute(t, other, 4, []int{0, 3, 4, 4, 5}, []int{0, 3, 3, 3, 6})
					if other.Won != 4 {
						t.Fatal("removing red's open road should award green the winning points", other.Won)
					}
					return
				}
			}
			t.Fatal("missing red road")
		})
	}
}

// specscore:verifies feature/scout#ac:progress
func TestScoutDecisionBudgetOnDenseFourSeatBoard(t *testing.T) {
	profiles := []struct {
		name, mode  string
		knightStart int
	}{
		{"standard", "standard", -1},
		{"expansion", "expansion", -1},
		{"expansion-knights-0", "expansion", 0},
		{"expansion-knights-3", "expansion", 3},
		{"expansion-knights-6", "expansion", 6},
	}
	for _, profileCase := range profiles {
		t.Run(profileCase.name, func(t *testing.T) {
			mode := profileCase.mode
			profile := fmt.Sprintf(`[%q,"off",4,"place",{"untilWon":30},["center",0,-1]]`, mode)
			var s *Session
			var x snapshot
			if mode == "expansion" {
				s, x = scoutGuildsOpening(t, profile, progressOrders)
			} else {
				var err error
				s, err = New(false)
				if err != nil {
					t.Fatal(err)
				}
				x = run(t, s, "start", progressStart(profile, `"robber"`))
				for x.Opening > 0 {
					x = run(t, s, "step", "0")
				}
			}
			corners := map[int]scenarioSite{
				0: {owner: 1, base: 2}, 35: {owner: 1, base: 1},
				2: {owner: 2, base: 2}, 25: {owner: 2, base: 1},
				21: {owner: 3, base: 2}, 47: {owner: 3, base: 1},
				44: {owner: 4, base: 2}, 50: {owner: 4, base: 1},
			}
			tilePairs := [][2]int{{0, 4}, {2, 6}, {7, 12}, {17, 18}}
			spurs := [][][2]int{
				{{18, 24}, {24, 30}, {30, 35}},
				{{20, 26}, {26, 32}, {32, 37}, {31, 37}},
				{{43, 47}, {47, 51}, {48, 51}, {39, 44}},
				{{30, 36}, {36, 41}, {41, 45}, {35, 40}},
			}
			seen, roads := map[[2]int]int{}, [][]int{}
			add := func(a, b, seat int) {
				edge := [2]int{min(a, b), max(a, b)}
				owner := seen[edge]
				if owner == seat {
					return
				}
				if owner != 0 {
					t.Fatalf("road %v belongs to seats %d and %d", edge, owner, seat)
				}
				seen[edge] = seat
				roads = append(roads, []int{edge[0], edge[1], seat})
			}
			for i, pair := range tilePairs {
				for _, tile := range pair {
					cycle := x.Tiles[tile]
					for j, v := range cycle {
						add(v, cycle[(j+1)%len(cycle)], i+1)
					}
				}
				for _, edge := range spurs[i] {
					add(edge[0], edge[1], i+1)
				}
			}
			ready := map[string]bool{}
			if profileCase.knightStart >= 0 {
				ends := map[int]bool{}
				for _, road := range roads {
					if road[2] == 1 {
						ends[road[0]], ends[road[1]] = true, true
					}
				}
				index := 0
				for v := range x.Sites {
					if !ends[v] || corners[v].owner != 0 {
						continue
					}
					if index >= profileCase.knightStart && len(ready) < 6 {
						id := len(ready) + 1
						corners[v] = scenarioSite{owner: 1, army: [][2]int{{id, 1 + (id-1)/2}}}
						ready[strconv.Itoa(id)] = true
					}
					index++
				}
				if len(ready) < 5 {
					t.Fatal("dense fixture should have five or six ready knights", len(ready))
				}
				// Rank-three knights require the third Politics improvement.
				x.Levels[1][1] = 3
				marketFixture(t, s, map[string]any{"levels": x.Levels})
			}
			award := RouteAward{Lengths: make([]int, 5), Minimum: 5, Points: 2}
			stageScoutBoard(t, s, x, corners, roads, award)
			pinned := EmbeddedStandardBundle()
			program, err := loadMatchModule("standard", pinned.Standard, false)
			if err != nil {
				t.Fatal(err)
			}
			committed := parseTestCardState(t, s.CommittedState())
			for seat := 1; seat <= 4; seat++ {
				args := starlark.Tuple{stateField(committed, "roads"), stateField(committed, "sites"), starlark.MakeInt(seat)}
				length, err := starlark.Call(thread(transitionSteps), program["route_length"], args, nil)
				if err != nil || starlark.AsInt(length, &award.Lengths[seat]) != nil {
					t.Fatal("fixture's routes could not be evaluated", length, err)
				}
				if award.Lengths[seat] > award.Lengths[award.Holder] {
					award.Holder = seat
				}
			}
			stageScoutBoard(t, s, x, corners, roads, award)
			marketFixture(t, s, map[string]any{"bank": [][]int{{}, {2, 3, 2, 0, 2, 1}, {2, 1, 0, 0, 0, 3}, {1, 0, 2, 0, 2, 1}, {0, 3, 0, 0, 2, 1}}})
			if mode == "expansion" {
				stageScoutCards(t, s, len(ready), ready, "right-of-way", "paver-crews", "contour-survey", "market-steward")
				x = scoutGuildsRoll(t, s)
			} else {
				x = marketRoll(t, s, false)
			}
			if len(ready) > 0 {
				moves := 0
				for _, move := range x.Menu {
					if move[0] == "move" {
						moves++
					}
				}
				if moves < len(ready) {
					t.Fatal("dense fixture is missing knight maneuvers", moves, len(ready))
				}
				t.Logf("%d ready knights with %d legal maneuvers", len(ready), moves)
			}
			for _, op := range []string{"bot", "decide"} {
				t.Run(op, func(t *testing.T) {
					assertScoutBudget(t, s, x, op)
				})
			}
			if mode == "expansion" {
				for _, card := range []string{"right-of-way", "paver-crews", "contour-survey", "market-steward"} {
					for i, move := range x.Menu {
						if move[0] != "progress-play" || move[1] != card {
							continue
						}
						t.Run(card, func(t *testing.T) {
							pending := *s
							y := run(t, &pending, "step", strconv.Itoa(i))
							assertScoutBudget(t, &pending, y, "decide")
						})
					}
				}
			}
		})
	}
}

func assertScoutBudget(t *testing.T, s *Session, x snapshot, op string) {
	t.Helper()
	args := "[2,2,2]"
	if op == "decide" {
		args = fmt.Sprintf("[2,2,2,%d]", x.P)
	}
	worker := thread(decisionSteps)
	answer, err := starlark.Call(worker, s.runner, starlark.Tuple{s.state, starlark.String(op), starlark.String(args)}, nil)
	t.Logf("%s used %d of %d Starlark steps", op, worker.ExecutionSteps(), decisionSteps)
	if err != nil {
		t.Fatal(err)
	}
	decision := string(answer.(starlark.String))
	trial := *s
	if _, err := strconv.Atoi(decision); err == nil {
		run(t, &trial, "step", decision)
	} else {
		run(t, &trial, "market", decision)
	}
}

func TestScoutDisplacedKnightReopensLongestRoute(t *testing.T) {
	for _, card := range []string{"border-writ", "pledge-levy"} {
		t.Run(card, func(t *testing.T) {
			s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
			corners, roads := rivalAwardBoard()
			corners[22], corners[53] = scenarioSite{owner: 2, base: 2}, scenarioSite{owner: 1, base: 1}
			corners[0] = scenarioSite{owner: 1, base: 2}
			corners[8] = scenarioSite{owner: 2, army: [][2]int{{1, 2}}}
			for _, road := range roads {
				if road[0] != 49 && road[0] != 32 && road[2] != 3 {
					road[2] = 3 - road[2]
				}
			}
			if card == "border-writ" {
				corners[24] = scenarioSite{owner: 2, army: [][2]int{{2, 1}}}
			} else {
				corners[6] = scenarioSite{owner: 3, base: 1, army: [][2]int{{2, 1}}}
			}
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Lengths: []int{0, 3, 3, 1}, Minimum: 5, Points: 2})
			stageScoutCards(t, s, 2, map[string]bool{"1": true}, card)
			x = scoutGuildsRoll(t, s)
			x = scoutProgressStep(t, s, x, fmt.Sprintf(`["progress-play",%q]`, card))
			if card == "border-writ" {
				if !containsMove(x, `["progress-displace",24,2]`) {
					t.Fatal("expected a legal decoy knight that leaves the route blocked", x.Menu)
				}
				x = scoutProgressStep(t, s, x, `["progress-displace",8,1]`)
				scoutRoute(t, x, 1, []int{0, 5, 3, 1}, []int{0, 5, 3, 3})
				if x.P != 2 {
					t.Fatal("retreat should belong to the displaced knight's owner", x.P)
				}
				x = scoutProgressStep(t, s, x, `["progress-retreat",12]`, `["progress-retreat",17]`)
				if x.P != 1 || x.Sites[8][0] != float64(0) ||
					!slices.Contains([]int{12, 17}, knightCorner(x, 2, 1, 2)) {
					t.Fatal("retreat changed the knight's ownership or rank", x.Sites)
				}
			} else {
				x = scoutProgressStep(t, s, x, `["progress-seat",2]`)
				if x.P != 2 {
					t.Fatal("surrender should belong to the challenged knight's owner", x.P)
				}
				x = scoutProgressStep(t, s, x, `["progress-knight",8,1]`)
				scoutRoute(t, x, 1, []int{0, 5, 3, 1}, []int{0, 5, 3, 3})
				replacements := []string{
					`["progress-replace",4,2]`, `["progress-replace",8,2]`, `["progress-replace",13,2]`,
					`["progress-replace",18,2]`, `["progress-replace",24,2]`, `["progress-replace",49,2]`,
				}
				x = scoutProgressStep(t, s, x, replacements...)
				if x.P != 1 || x.Serial != 3 || knightCorner(x, 1, 3, 2) < 0 || knightCorner(x, 2, 1, 2) != -1 {
					t.Fatal("expected a new rank-two knight in the card player's network", x.Serial, x.Sites)
				}
			}
			scoutRoute(t, x, 1, []int{0, 5, 3, 1}, []int{0, 5, 3, 3})
		})
	}
}

func knightCorner(x snapshot, owner, kid, rank int) int {
	for v, site := range x.Sites {
		if site[0] != float64(owner) {
			continue
		}
		for _, raw := range site[2].([]any) {
			unit := raw.([]any)
			if unit[0] == float64(kid) && unit[1] == float64(rank) {
				return v
			}
		}
	}
	return -1
}

func TestScoutCollectsTwoResourcesPerProductiveTile(t *testing.T) {
	for _, tc := range []struct {
		card        string
		kind        int
		city, house int
	}{
		{"catchment", 4, 14, 33}, {"quarry-charter", 1, 4, 7},
	} {
		t.Run(tc.card, func(t *testing.T) {
			s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
			corners := map[int]scenarioSite{
				tc.city: {owner: 1, base: 2}, tc.house: {owner: 1, base: 1},
				35: {owner: 2, base: 2}, 50: {owner: 2, base: 1},
				23: {owner: 3, base: 2}, 42: {owner: 3, base: 1},
			}
			roads := [][]int{{29, 35, 2}, {46, 50, 2}, {18, 23, 3}, {37, 42, 3}}
			for _, v := range []int{tc.city, tc.house} {
				for _, edge := range x.Edges {
					if slices.Contains(edge, v) {
						roads = append(roads, []int{edge[0], edge[1], 1})
						break
					}
				}
			}
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Lengths: []int{0, 1, 1, 1}, Minimum: 5, Points: 2})
			stageScoutCards(t, s, 0, map[string]bool{}, tc.card)
			x = scoutGuildsRoll(t, s)
			bank := x.Bank[1][tc.kind]
			x = scoutProgressStep(t, s, x, fmt.Sprintf(`["progress-play",%q]`, tc.card))
			if x.Bank[1][tc.kind] != bank+4 || x.Cards[1] != 0 {
				t.Fatal("expected two resource cards from each of two adjoining tiles", x.Bank[1], x.Cards)
			}
		})
	}
}

func TestScoutProgressSurrenders(t *testing.T) {
	for _, card := range []string{"tribute-feast", "seizure-order"} {
		t.Run(card, func(t *testing.T) {
			s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
			corners, roads := rivalAwardBoard()
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Holder: 2, Lengths: []int{0, 3, 5, 1}, Minimum: 5, Points: 2})
			stageScoutCards(t, s, 0, map[string]bool{}, card)
			x = scoutGuildsRoll(t, s)
			// Start at the card window after trading. The active seat has
			// nothing to offer and the high-scoring seats still owe cards.
			x.Bank = [][]int{{}, make([]int, 6), {0, 0, 0, 0, 0, 4}, {0, 0, 2, 0, 0, 0}}
			x.Goods = [][]int{{}, make([]int, 3), make([]int, 3), make([]int, 3)}
			marketFixture(t, s, map[string]any{"bank": x.Bank, "goods": x.Goods})
			wool := x.Bank[1][5]
			woolOwed := x.Bank[2][5]
			brickOwed := x.Bank[3][2]
			x = scoutProgressStep(t, s, x, fmt.Sprintf(`["progress-play",%q]`, card))
			for range 2 {
				if x.P != 2 {
					t.Fatal("higher scoring player owes two cards", x.P, x.Menu)
				}
				x = scoutProgressStep(t, s, x, `["progress-give",5]`)
			}
			if card == "seizure-order" {
				if x.P != 3 {
					t.Fatal("tied score also discards", x.P, x.Menu)
				}
				x = scoutProgressStep(t, s, x, `["progress-give",2]`)
				brickOwed--
			} else {
				wool += 2
			}
			if x.P != 1 || x.Bank[1][5] != wool || x.Bank[2][5] != woolOwed-2 || x.Bank[3][2] != brickOwed {
				t.Fatal("unexpected recipient, debt or destination", x.P, x.Bank)
			}
		})
	}
}

func TestScoutTargetsMonopolyFromPublicProduction(t *testing.T) {
	for _, tc := range []struct {
		card string
		kind int
	}{
		{"bulk-requisition", 1}, {"guild-requisition", 6},
	} {
		t.Run(tc.card, func(t *testing.T) {
			s, x := scoutGuildsOpening(t, scoutGuilds, progressOrders)
			corners := map[int]scenarioSite{
				35: {owner: 1, base: 2}, 53: {owner: 1, base: 1},
				14: {owner: 2, base: 2}, 16: {owner: 2, base: 1},
				27: {owner: 3, base: 2}, 0: {owner: 3, base: 1},
			}
			roads := [][]int{{29, 35, 1}, {49, 53, 1}, {10, 14, 2}, {16, 21, 2}, {27, 33, 3}, {0, 4, 3}}
			stageScoutBoard(t, s, x, corners, roads, RouteAward{Lengths: []int{0, 1, 1, 1}, Minimum: 5, Points: 2})
			stageScoutCards(t, s, 0, map[string]bool{}, tc.card)
			x = scoutGuildsRoll(t, s)
			// Scout needs stone for a city and rivals' cities produce paper.
			// Two private compositions have the same visible totals.
			for _, visibleYield := range []bool{true, false} {
				trial := *s
				bank := [][]int{{}, make([]int, 6), {1, 3, 0, 0, 0, 4}, {1, 1, 2, 0, 0, 4}}
				goods := [][]int{{}, make([]int, 3), {2, 0, 0}, {1, 0, 0}}
				if !visibleYield {
					for seat := 2; seat <= 3; seat++ {
						bank[seat][5] += bank[seat][1]
						bank[seat][1] = 0
						goods[seat][2], goods[seat][0] = goods[seat][0], 0
					}
				}
				marketFixture(t, &trial, map[string]any{"bank": bank, "goods": goods})
				y := scoutProgressStep(t, &trial, x, fmt.Sprintf(`["progress-play",%q]`, tc.card))
				y = scoutProgressStep(t, &trial, y, fmt.Sprintf(`["progress-kind",%d]`, tc.kind))
				want := 0
				if visibleYield {
					want = 3
					if tc.kind == 6 {
						want = 2
					}
				}
				got := append(y.Bank[1], y.Goods[1]...)[tc.kind]
				if got != want || y.Cards[1] != 0 {
					t.Fatal("expected transfer capped per rival", got, want, y.Bank, y.Goods, y.Cards)
				}
			}
		})
	}
}

func TestPublicProgressPointsScoreOnDraw(t *testing.T) {
	const profile = `["expansion","off",3,"place",{"untilWon":4},["center",0,-1]]`
	for _, tc := range []struct {
		card, dice  string
		deck, index int
	}{
		{"public-archive", "[1,2,1]", 0, 17}, {"civic-charter", "[1,2,2]", 1, 15},
	} {
		t.Run(tc.card, func(t *testing.T) {
			var orders [][]int
			if err := json.Unmarshal([]byte(progressOrders), &orders); err != nil {
				t.Fatal(err)
			}
			order := orders[tc.deck]
			i := slices.Index(order, tc.index)
			order[0], order[i] = order[i], order[0]
			deal, err := json.Marshal(orders)
			if err != nil {
				t.Fatal(err)
			}
			s, x := scoutGuildsOpening(t, profile, string(deal))
			x.Levels[1][tc.deck] = 1
			marketFixture(t, s, map[string]any{"levels": x.Levels})
			x = scoutProgressStep(t, s, x, `["wait"]`)
			x = run(t, s, "roll", tc.dice)
			var board Board
			if err := json.Unmarshal([]byte(s.CommittedState()), &board); err != nil {
				t.Fatal(err)
			}
			if x.Score[1] != 4 || x.Won != 1 || x.Cards[1] != 0 || len(x.Menu) != 0 ||
				!slices.Equal(board.Revealed[1], []string{tc.card}) {
				t.Fatal("draw should reveal a point and win without a Scout play", x.Score, x.Won, x.Cards, x.Menu, board.Revealed)
			}
		})
	}
}
