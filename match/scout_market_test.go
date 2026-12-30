package match

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"
)

func scoutMarket(t *testing.T) *Session {
	t.Helper()
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func scoutExchange(t *testing.T, s *Session, seat int, want string) tradeBoard {
	t.Helper()
	got := decide(t, s, seat)
	if got != want {
		t.Fatalf("seat %d decision %s, want %s", seat, got, want)
	}
	return exchange(t, s, got)
}

// specscore:verifies feature/scout#ac:market
func TestScoutMixedBasketFundsBothBuilds(t *testing.T) {
	s := scoutMarket(t)
	marketPlacement(t, s, "standard", "off", 22, 39)
	b := table(t, s)
	// Give seat two a settlement route from home 13 through 8 to 4. The
	// opening roads leave seat one with no settlement site within reach.
	stock := slices.Clone(b.Stock)
	stock[2]--
	marketFixture(t, s, map[string]any{
		"bank":  [][]int{{}, {0, 0, 1, 0, 0, 0}, {0, 2, 0, 0, 3, 5}, {0, 0, 0, 0, 0, 0}},
		"roads": append(b.Roads, []int{4, 8, 2}),
		"stock": stock,
	})
	marketRollEight(t, s, "[4,4]")
	b = table(t, s)
	if find(b.snapshot, "city") >= 0 || find(b.snapshot, "settle") >= 0 {
		t.Fatal("fixture already has a funded development", b.Menu)
	}
	answer, err := s.Run("bankbot", "[2,2,2,1]")
	if _, indexErr := strconv.Atoi(answer); err != nil || indexErr != nil {
		t.Fatal("bank-only Scout entered peer negotiation", answer, err)
	}
	give := basket{0: 1, 2: 1}
	take := basket{1: 1, 4: 2}
	b = scoutExchange(t, s, 1, b.cmd("offer", give, take, []int{2}))
	b = scoutExchange(t, s, 2, b.cmd("reply", 2, give, take))
	b = scoutExchange(t, s, 1, b.cmd("accept", 2))
	if !slices.Equal(b.Bank[1], []int{0, 3, 0, 0, 2, 0}) ||
		!slices.Equal(b.Bank[2], []int{1, 1, 1, 0, 1, 5}) || !slices.Equal(b.Market.Used, []int{2}) {
		t.Fatal("wrong mixed transfer", b.Bank, b.Market.Used)
	}
	x := run(t, s, "step", decide(t, s, 1))
	if x.Score[1] != 3 || !slices.Equal(x.Bank[1], []int{0, 0, 0, 0, 0, 0}) {
		t.Fatal("Scout did not turn the mixed purchase into a city", x.Score, x.Bank)
	}
	move(t, s, x, "wait")
	x = marketRoll(t, s, false)
	if x.P != 2 || find(x, "settle") < 0 {
		t.Fatal("recipient's settlement was not funded", x.P, x.Menu)
	}
	x = run(t, s, "step", decide(t, s, 2))
	if x.Score[2] != 3 || x.Sites[4][0] != float64(2) || x.Sites[4][1] != float64(1) ||
		!slices.Equal(x.Bank[2], []int{2, 2, 0, 0, 0, 4}) {
		t.Fatal("Scout recipient did not settle with the trade proceeds", x.Score, x.Sites[4], x.Bank)
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutPrefersLowScoringNoncompetitor(t *testing.T) {
	s := scoutMarket(t)
	x := run(t, s, "start", `["standard","off",4,"place"]`)
	for range 16 {
		run(t, s, "step", "0")
	}
	// Both seats one and two reach 34. Seat two has the lowest score.
	// Seats three and four are distant and can offer the same terms.
	sites := make([][]any, len(x.Sites))
	for i := range sites {
		sites[i] = []any{0, 0, []any{}}
	}
	for _, home := range [][3]int{{22, 1, 1}, {53, 1, 1}, {43, 2, 1}, {2, 2, 1}, {0, 3, 2}, {7, 3, 1}, {20, 3, 2}, {1, 4, 1}, {25, 4, 2}} {
		sites[home[0]] = []any{home[1], home[2], []any{}}
	}
	marketFixture(t, s, map[string]any{
		"sites": sites,
		"roads": [][]int{{22, 28, 1}, {28, 34, 1}, {49, 53, 1}, {39, 43, 2}, {34, 39, 2}, {2, 6, 2}},
		"stock": []int{0, 12, 12, 15, 15},
		"score": []int{0, 2, 2, 5, 3},
		"bank":  [][]int{{}, {2, 2, 1, 0, 1, 0}, {1, 0, 1, 0, 2, 1}, {0, 0, 0, 0, 2, 0}, {0, 0, 0, 0, 2, 0}},
	})
	marketRoll(t, s, false)
	b := table(t, s)
	give, take := basket{0: 1}, basket{4: 1}
	b = exchange(t, s, b.cmd("offer", give, take, []int{2, 3, 4}))
	for _, seat := range []int{2, 3, 4} {
		b = exchange(t, s, b.cmd("reply", seat, give, take))
	}
	b = scoutExchange(t, s, 1, b.cmd("accept", 4))
	if !slices.Equal(b.Bank[1], []int{3, 3, 1, 0, 2, 0}) ||
		!slices.Equal(b.Bank[4], []int{1, 0, 0, 0, 1, 0}) || !slices.Equal(b.Market.Used, []int{4}) {
		t.Fatal("wrong chosen partner or terms", b.Bank, b.Market.Used)
	}
	x = run(t, s, "step", decide(t, s, 1))
	if x.Score[1] != 3 || !slices.Equal(x.Bank[1], []int{3, 0, 1, 0, 0, 0}) {
		t.Fatal("selected trade did not fund a city", x.Score, x.Bank)
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutRaisesOffersThenUsesBank(t *testing.T) {
	s := scoutMarket(t)
	marketPlacement(t, s, "standard", "off", 22, 39)
	marketFixture(t, s, map[string]any{
		"bank": [][]int{{}, {6, 2, 0, 0, 0, 0}, {0, 0, 0, 0, 2, 3}, {0, 0, 0, 0, 2, 1}},
	})
	marketRoll(t, s, false)
	b := table(t, s)
	if b.Market.Rates[0] != 4 {
		t.Fatal("expected an ordinary bank price", b.Market.Rates)
	}
	grain, peers := basket{4: 2}, []int{2, 3}
	for price := 1; price <= 3; price++ {
		b = scoutExchange(t, s, 1, b.cmd("offer", basket{price}, grain, peers))
		if price == 2 {
			b = exchange(t, s, b.cmd("reply", 2, basket{4}, grain))
		} else {
			b = exchange(t, s, b.cmd("pass", 2))
		}
		b = exchange(t, s, b.cmd("pass", 3))
		b = scoutExchange(t, s, 1, b.cmd("cancel"))
		if b.Market.Sent != price || !slices.Equal(b.Bank[1], []int{8, 3, 0, 0, 0, 0}) {
			t.Fatal("negotiation changed the wallet or attempt count", b.Bank, b.Market.Sent)
		}
	}
	bad(t, s, "market", b.cmd("offer", basket{4}, grain, peers))
	b = scoutExchange(t, s, 1, b.cmd("bank", basket{8}, grain))
	if find(b.snapshot, "city") < 0 {
		t.Fatal("the bank fallback did not fund a city", b.Menu)
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutStopsAtBankPrice(t *testing.T) {
	s := scoutMarket(t)
	marketPlacement(t, s, "standard", "off", 6, 31)
	marketFixture(t, s, map[string]any{
		"bank": [][]int{{}, {4, 2, 0, 0, 1, 0}, {0, 0, 0, 0, 2, 2}, {0, 0, 0, 0, 2, 2}},
	})
	marketRoll(t, s, false)
	b := table(t, s)
	if b.Market.Rates[0] != 2 {
		t.Fatal("expected the wooden port's two-card rate", b.Market.Rates)
	}
	grain := basket{4: 1}
	b = scoutExchange(t, s, 1, b.cmd("offer", basket{1}, grain, []int{2, 3}))
	b = exchange(t, s, b.cmd("reply", 2, basket{2}, grain))
	b = exchange(t, s, b.cmd("pass", 3))
	b = scoutExchange(t, s, 1, b.cmd("cancel"))
	b = scoutExchange(t, s, 1, b.cmd("bank", basket{2}, grain))
	if b.Market.Sent != 1 || find(b.snapshot, "city") < 0 || len(b.Market.Used) != 0 {
		t.Fatal("Scout repeated the offer or accepted the equal-price peer counter", b.Market, b.Menu)
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutPricesSpareCardsByProductionAndMode(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		wool       bool
		give       basket
	}{
		{"pay common wool", "standard", true, basket{5: 1}},
		{"save scarce wool", "standard", false, basket{4: 1}},
		{"save grain and scarce wool in expansion", "expansion", false, basket{0: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := scoutMarket(t)
			marketPlacement(t, s, tc.mode, "off", 22, 39)
			b := table(t, s)
			b.Sites[39][1] = 1
			b.Score[1] = 2
			// Wood produces rarely, grain often. Change only one productive
			// tile when comparing the scarcity of wool in Standard.
			for _, tile := range []int{3, 12} {
				b.Terrain[tile] = []int{0, 2}
			}
			for _, tile := range []int{7, 8, 13, 16} {
				b.Terrain[tile] = []int{4, 6}
			}
			b.Terrain[8][1] = 5
			if tc.wool {
				b.Terrain[7][0] = 5
			}
			marketFixture(t, s, map[string]any{
				"sites": b.Sites, "score": b.Score, "terrain": b.Terrain,
				"bank": [][]int{{}, {0, 1, 0, 0, 4, 2}, {0, 2, 0, 0, 2, 2}, {0, 2, 0, 0, 2, 2}},
			})
			marketRoll(t, s, tc.mode == "expansion")
			b = table(t, s)
			scoutExchange(t, s, 1, b.cmd("offer", tc.give, basket{1: 1}, []int{2, 3}))
		})
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutAvoidsNearWinnerUnlessTradeWinsNow(t *testing.T) {
	for _, winsNow := range []bool{false, true} {
		name := "decline the leader"
		if winsNow {
			name = "take the sole win"
		}
		t.Run(name, func(t *testing.T) {
			s := scoutMarket(t)
			marketPlacement(t, s, "standard", "off", 22, 39)
			b := table(t, s)
			// Seat two owns one city and one settlement. Seat one is only
			// in the same position in the immediate-victory case.
			b.Sites[13][1] = 2
			b.Score[2]++
			if winsNow {
				b.Sites[22][1] = 2
				b.Score[1]++
			}
			marketFixture(t, s, map[string]any{
				"sites": b.Sites, "score": b.Score, "goal": 4,
				"bank": [][]int{{}, {0, 2, 0, 0, 1, 0}, {0, 3, 0, 0, 2, 2}, {0, 0, 0, 0, 2, 1}},
			})
			marketRoll(t, s, false)
			b = table(t, s)
			wood, grain := basket{1}, basket{4: 1}
			if !winsNow {
				// Only seat three should receive Scout's opening offer.
				b = scoutExchange(t, s, 1, b.cmd("offer", wood, grain, []int{3}))
				// A manually opened offer may still have the leader's reply.
				b = exchange(t, s, b.cmd("cancel"))
			}
			b = exchange(t, s, b.cmd("offer", wood, grain, []int{2}))
			b = exchange(t, s, b.cmd("reply", 2, wood, grain))
			if !winsNow {
				b = scoutExchange(t, s, 1, b.cmd("cancel"))
				if len(b.Market.Used) != 0 || find(b.snapshot, "city") >= 0 {
					t.Fatal("Scout traded with the one-point leader", b.Market, b.Menu)
				}
				return
			}
			scoutExchange(t, s, 1, b.cmd("accept", 2))
			x := run(t, s, "step", decide(t, s, 1))
			if x.Won != 1 || x.Score[1] != 4 {
				t.Fatal("the accepted trade did not secure victory this turn", x.Score, x.Won)
			}
		})
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutDeclinesWinningWardClinicTrade(t *testing.T) {
	s := scoutMarket(t)
	run(t, s, "start", progressStart(trialStart, progressOrders))
	for range 9 {
		run(t, s, "step", "0")
	}
	run(t, s, "roll", "[2,3,1]")
	var state struct{ Progress map[string]any }
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	state.Progress["clinic"] = [][]int{{1, 2}, {4, 1}}
	marketFixture(t, s, map[string]any{
		"goal": 4, "progress": state.Progress,
		"bank":  [][]int{{}, {0, 2, 0, 0, 0, 2}, {0, 0, 0, 0, 2, 0}},
		"goods": [][]int{{}, {0, 0, 0}, {0, 0, 0}},
	})
	b := table(t, s)
	wool, grain := basket{5: 1}, basket{4: 1}
	b = exchange(t, s, b.cmd("offer", wool, grain, []int{2}))
	if b.Score[1] != 3 || find(b.snapshot, "city") >= 0 {
		t.Fatal("the one-point leader already funded a city", b.Score, b.Menu)
	}
	fork := *s
	scoutExchange(t, s, 2, b.cmd("pass", 2))
	// Verify the threat against the ordinary engine with a willing respondent.
	b = exchange(t, &fork, b.cmd("reply", 2, wool, grain))
	b = exchange(t, &fork, b.cmd("accept", 2))
	x := move(t, &fork, b.snapshot, "city")
	if x.Won != 1 || x.Score[1] != 4 {
		t.Fatal("the discounted city would not have won", x.Score, x.Won)
	}
}

// specscore:verifies feature/scout#ac:market
func TestScoutRequiresGuildUnlockForWinningMetropolisTrade(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level int
	}{{"below the unlock level", 2}, {"at the unlock level", 3}} {
		t.Run(tc.name, func(t *testing.T) {
			s := scoutMarket(t)
			marketPlacement(t, s, "expansion", "off", 22, 39)
			b := table(t, s)
			b.Sites[22][1], b.Sites[13][1] = 2, 2
			b.Score[1], b.Score[2] = 4, 4
			var state struct{ CityRules map[string]any }
			if err := json.Unmarshal([]byte(s.state), &state); err != nil {
				t.Fatal(err)
			}
			state.CityRules["unlock"] = 3
			marketFixture(t, s, map[string]any{
				"sites": b.Sites, "score": b.Score, "goal": 5, "cityRules": state.CityRules,
				"levels": [][]int{{}, {tc.level, 0, 0}, {3, 0, 0}, {0, 0, 0}},
				"bank":   [][]int{{}, {0, 2, 0, 0, 0, 2}, {2, 5, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}},
			})
			marketRoll(t, s, true)
			b = table(t, s)
			wool, stone := basket{5: 1}, basket{1: 1}
			b = exchange(t, s, b.cmd("offer", wool, stone, []int{2}))
			b = exchange(t, s, b.cmd("reply", 2, wool, stone))
			if tc.level < 3 {
				// Even when somebody would pay, Scout cannot claim a win
				// against the leader via an unavailable action.
				fork := *s
				b = scoutExchange(t, s, 1, b.cmd("cancel"))
				forced := exchange(t, &fork, table(t, &fork).cmd("accept", 2))
				if len(b.Market.Used) != 0 || find(forced.snapshot, "metropolis") >= 0 {
					t.Fatal("an unauthorised metropolis qualified as a winning plan", forced.Menu)
				}
				return
			}
			b = scoutExchange(t, s, 1, b.cmd("accept", 2))
			if find(b.snapshot, "metropolis") < 0 {
				t.Fatal("the unlocked trade did not fund a metropolis", b.Menu)
			}
			x := run(t, s, "step", decide(t, s, 1))
			if x.Won != 1 || x.Score[1] != 5 {
				t.Fatal("the metropolis trade did not secure victory", x.Score, x.Won)
			}
		})
	}
}
