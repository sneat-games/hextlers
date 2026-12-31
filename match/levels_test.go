package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type levelState struct {
	Metropolises  []int
	ProgressPhase string
	Market        struct{ Rates []int }
	CityRules     struct{ Reward [][]int }
}

func levelsOf(t *testing.T, s *Session) levelState {
	t.Helper()
	var x levelState
	if err := json.Unmarshal([]byte(s.CommittedState()), &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func classicGuilds(t *testing.T, profile string, combat, farm, iron bool) *Session {
	t.Helper()
	s, err := WithPacks(combat, farm, iron)
	if err != nil {
		t.Fatal(err)
	}
	start := withClassic(progressStart(profile, progressOrders), "second")
	if iron {
		start = strings.TrimSuffix(start, "}]") + `,"ironPort":0}]`
	}
	x := run(t, s, "start", start)
	for x.Opening > 0 {
		x = run(t, s, "step", "0")
	}
	return s
}

// stepMove submits exactly the named move of the current menu.
func stepMove(t *testing.T, s *Session, x snapshot, want string) snapshot {
	t.Helper()
	for i, move := range x.Menu {
		if raw, _ := json.Marshal(move); string(raw) == want {
			return run(t, s, "step", fmt.Sprint(i))
		}
	}
	t.Fatalf("missing %s in %v", want, x.Menu)
	return x
}

// The last resource goes to one opponent. A later one reopens the offers.
// specscore:verifies feature/cities-and-knights#ac:card-effects
func TestClassicBarterWaitsForResources(t *testing.T) {
	s := classicGuilds(t, scoutGuilds, false, false, false)
	x := run(t, s, "step", "0")
	stageScoutBoard(t, s, x, map[int]scenarioSite{22: {owner: 1, base: 2}, 0: {owner: 2, base: 2}, 53: {owner: 3, base: 2}}, [][]int{}, RouteAward{Lengths: []int{0, 0, 0, 0}, Minimum: 5, Points: 2})
	stageScoutCards(t, s, 0, map[string]bool{}, "quayside-barter")
	marketRoll(t, s, true)
	marketFixture(t, s, map[string]any{"bank": [][]int{{}, {0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}}, "goods": [][]int{{}, {0, 0, 4}, {1, 0, 0}, {1, 0, 0}}, "levels": [][]int{{}, {0, 0, 3}, {0, 0, 0}, {0, 0, 0}}})
	buy := func(take string) snapshot {
		t.Helper()
		var rev struct{ Market struct{ Rev int } }
		if err := json.Unmarshal([]byte(s.CommittedState()), &rev); err != nil {
			t.Fatal(err)
		}
		return run(t, s, "market", fmt.Sprintf(`["bank",%d,[0,0,0,0,0,0,0,0,2],%s]`, rev.Market.Rev, take))
	}
	x = buy("[1,0,0,0,0,0,0,0,0]")
	x = stepMove(t, s, x, `["progress-play","quayside-barter"]`)
	stepMove(t, s, x, `["progress-offer",3,0]`)
	x = run(t, s, "step", "0")
	if x.P != 1 || levelsOf(t, s).ProgressPhase != "" || find(x, "progress-barter") >= 0 {
		t.Fatal("an empty hand should return to the turn without an offer", x.P, x.Menu)
	}
	x = buy("[0,1,0,0,0,0,0,0,0]")
	x = stepMove(t, s, x, `["progress-barter"]`)
	x = stepMove(t, s, x, `["progress-offer",2,1]`)
	x = run(t, s, "step", "0")
	if x.P != 1 || x.Goods[1][0] != 2 || find(x, "progress-barter") >= 0 {
		t.Fatal("both opponents should have traded once", x.P, x.Goods)
	}
}

// specscore:verifies feature/cities-and-knights#ac:card-effects
func TestClassicMerchantOnDesert(t *testing.T) {
	for _, classic := range []bool{true, false} {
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
		desert := slices.IndexFunc(x.Terrain, func(tile []int) bool { return tile[0] == -1 })
		home := x.Tiles[desert][0]
		stageScoutBoard(t, s, x, map[int]scenarioSite{home: {owner: 1, base: 2}, 0: {owner: 2, base: 2}, 53: {owner: 3, base: 2}}, [][]int{}, RouteAward{Lengths: []int{0, 0, 0, 0}, Minimum: 5, Points: 2})
		stageScoutCards(t, s, 0, map[string]bool{}, "market-steward")
		x = scoutGuildsRoll(t, s)
		x = stepMove(t, s, x, `["progress-play","market-steward"]`)
		if answer := decide(t, s, 1); answer == "" {
			t.Fatal("Scout has no answer")
		}
		move := fmt.Sprintf(`["progress-merchant",%d]`, desert)
		if !classic {
			if containsMove(x, move) {
				t.Fatal("an earlier game offers the desert")
			}
			continue
		}
		score := x.Score[1]
		x = stepMove(t, s, x, move)
		if x.Score[1] != score+1 || x.P != 1 {
			t.Fatal("the merchant on the desert is worth one point", x.Score, x.P)
		}
		if answer := decide(t, s, 1); answer == "" {
			t.Fatal("Scout has no answer beside the merchant")
		}
	}
}

// specscore:verifies feature/cities-and-knights#ac:metropolis
// specscore:verifies feature/cities-and-knights#ac:level-three
func TestClassicLevelsInPlay(t *testing.T) {
	for _, tc := range []struct {
		name, profile      string
		combat, farm, iron bool
	}{
		{"base", `["expansion","off",3,"place",13,["center",0,-1]]`, false, false, false},
		{"packs", `["expansion","on",3,"place",13,["center",0,-1]]`, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := classicGuilds(t, tc.profile, tc.combat, tc.farm, tc.iron)
			x := run(t, s, "step", "0")
			// Homes away from every five. Seat two owns the only paid corner.
			fives := map[int]bool{}
			paid := -1
			for i, tile := range x.Terrain {
				if tile[1] == 5 {
					for _, v := range x.Tiles[i] {
						fives[v] = true
						paid = v
					}
				}
			}
			taken := map[int]bool{paid: true}
			free := func() int {
				for v := range x.Sites {
					near := fives[v] || taken[v]
					for _, e := range x.Edges {
						near = near || (e[0] == v && taken[e[1]]) || (e[1] == v && taken[e[0]])
					}
					if !near {
						taken[v] = true
						return v
					}
				}
				t.Fatal("no free corner")
				return -1
			}
			a, b, c := free(), free(), free()
			stageScoutBoard(t, s, x, map[int]scenarioSite{a: {owner: 1, base: 2}, b: {owner: 1, base: 2}, paid: {owner: 2, base: 2}, c: {owner: 3, base: 2}}, [][]int{}, RouteAward{Lengths: []int{0, 0, 0, 0}, Minimum: 5, Points: 2})
			marketFixture(t, s, map[string]any{"levels": [][]int{{}, {3, 0, 3}, {3, 0, 0}, {3, 0, 0}}, "goods": [][]int{{}, {4, 0, 3}, {0, 0, 0}, {0, 0, 0}}})
			stageScoutCards(t, s, 0, map[string]bool{}, "quayside-barter")
			var staged struct{ Bank [][]int }
			if err := json.Unmarshal([]byte(s.CommittedState()), &staged); err != nil {
				t.Fatal(err)
			}
			staged.Bank[1][0] = 3
			marketFixture(t, s, map[string]any{"bank": staged.Bank})
			x = run(t, s, "roll", "[2,3,6]")
			// Seats one and three got nothing, seat two did.
			for _, seat := range []int{1, 3} {
				got := levelsOf(t, s)
				if got.ProgressPhase != "relief" || x.P != seat {
					t.Fatalf("seat %d should choose a card, got phase %q for %d", seat, got.ProgressPhase, x.P)
				}
				bad(t, s, "roll", "[2,3,6]")
				if answer := decide(t, s, x.P); answer == "" {
					t.Fatal("Scout has no answer")
				}
				x = stepMove(t, s, x, `["progress-kind",4]`)
				if x.Bank[seat][4] == 0 {
					t.Fatal("no card received")
				}
			}
			if x.P != 1 || x.Die != 5 || find(x, "wait") != 0 {
				t.Fatal("the roller did not get the turn back", x.P, x.Die, x.Menu)
			}
			if got := levelsOf(t, s); !slices.Equal(got.Market.Rates[6:], []int{2, 2, 2}) || !slices.Equal(got.Metropolises, []int{-1, -1, -1}) {
				t.Fatalf("wrong rates or metropolises %+v", got)
			}
			var rev struct{ Market struct{ Rev int } }
			if err := json.Unmarshal([]byte(s.CommittedState()), &rev); err != nil {
				t.Fatal(err)
			}
			x = run(t, s, "market", fmt.Sprintf(`["bank",%d,[0,0,0,0,0,0,0,0,2],[0,0,0,0,0,0,0,1,0]]`, rev.Market.Rev))
			if !slices.Equal(x.Goods[1], []int{4, 1, 1}) {
				t.Fatal("two cloth should buy one coin", x.Goods[1])
			}
			// The offers of one barter are spread over the turn.
			x = stepMove(t, s, x, `["progress-play","quayside-barter"]`)
			x = stepMove(t, s, x, `["progress-offer",3,0]`)
			if x.P != 3 {
				t.Fatal("seat three should answer", x.P)
			}
			x = run(t, s, "step", "0")
			x = stepMove(t, s, x, `["progress-later"]`)
			x = stepMove(t, s, x, `["progress-barter"]`)
			x = stepMove(t, s, x, `["progress-offer",2,0]`)
			x = run(t, s, "step", "0")
			if x.P != 1 || levelsOf(t, s).ProgressPhase != "" || find(x, "progress-barter") >= 0 || x.Cards[1] != 0 {
				t.Fatal("the barter did not end after both offers", x.P, x.Menu)
			}
			claim := fmt.Sprintf(`["improve",0,4,%d]`, b)
			for i, m := range x.Menu {
				if raw, _ := json.Marshal(m); string(raw) == claim {
					if price, err := s.Run("quote", fmt.Sprint(i)); err != nil || price != "[0,0,0,0,0,0,4,0,0]" {
						t.Fatal("wrong price", price, err)
					}
				}
			}
			bank := slices.Clone(x.Bank[1])
			score := x.Score[1]
			x = stepMove(t, s, x, claim)
			if got := levelsOf(t, s); got.Metropolises[0] != b || x.Score[1] != score+2 || !slices.Equal(x.Bank[1], bank) || x.Goods[1][0] != 0 {
				t.Fatalf("wrong metropolis: %+v, score %d, bank %v", got, x.Score[1], x.Bank[1])
			}
			if find(x, "metropolis") >= 0 {
				t.Fatal("a metropolis is still for sale")
			}
		})
	}
}
