package match

import (
	"fmt"
	"slices"
	"testing"
)

// packSize is the number of cards of a kind in the whole game.
func packSize(kind int) int {
	if kind >= paper {
		return 12
	}
	return 19
}

// checklist: income.01 income.02 income.03 income.04 income.05 income.06 income.07 income.08 income.09 income.10 income.11
// checklist: income.12 income.13 income.14 income.15 income.16 income.17 income.18 income.19 income.20 board.18 board.19
// checklist: robber.10 robber.11 turn.02 turn.04 turn.06
func TestRulebookIncome(t *testing.T) {
	r, seen := rulebookRand(4), map[string]int{}
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a := table.atlas()
		corners := a.apart(t, 13)
		for i := range rounds(t, 150) {
			g, p, seats := table.fork(), newLayout(), table.seats
			spots := r.Perm(13)
			for k := range seats + r.IntN(13-seats) {
				level := 1 + r.IntN(2)
				if g.cities && level == 2 && r.IntN(3) == 0 {
					level = 3
				}
				p.home(corners[spots[k]], k%seats+1, level)
			}
			var terrain [][]int
			guilds := make([]int, 19)
			for tile, raw := range table.state()["terrain"].([]any) {
				kind, number := wholes(raw)[0], 12
				if kind < 0 {
					number = 0
				} else if r.IntN(3) == 0 {
					number = 5
				}
				terrain, guilds[tile] = append(terrain, []int{kind, number}), -1
				if goods, ok := cityGoods[kind]; ok {
					guilds[tile] = goods - paper
				}
			}
			hands := make([][]int, seats+1)
			for seat := range hands {
				hands[seat] = make([]int, cardKinds)
			}
			for kind := range cardKinds {
				if kind == iron || kind >= paper && !g.cities {
					continue
				}
				held := packSize(kind) - r.IntN(4)
				if r.IntN(3) == 0 {
					held = r.IntN(packSize(kind))
				}
				for seat := 1; seat < seats; seat++ {
					hands[seat][kind] = r.IntN(held + 1)
					held -= hands[seat][kind]
				}
				hands[seats][kind] = held
			}
			robber := r.IntN(38) - 19 // off the board half of the time
			robber = max(robber, -1)
			g.lay(p, func(s fields) {
				s["terrain"], s["robber"], s["goal"] = terrain, robber, 30
				if g.cities {
					s["guilds"], s["robberOnline"] = guilds, robber >= 0
				}
				for seat := 1; seat <= seats; seat++ {
					give(s, seat, hands[seat]...)
				}
			})
			claims := make([][]int, seats+1)
			for seat := range claims {
				claims[seat] = make([]int, cardKinds)
			}
			for tile, around := range a.tiles {
				kind := terrain[tile][0]
				if terrain[tile][1] != 5 || tile == robber {
					continue
				}
				for _, v := range around {
					if p.level[v] == 0 {
						continue
					}
					mine := claims[p.owner[v]]
					mine[kind]++
					goods, ok := cityGoods[kind]
					switch {
					case p.level[v] == 1:
					case g.cities && ok:
						mine[goods]++
					default:
						mine[kind]++
					}
				}
			}
			g.roll(2, 3, 3)
			for kind := range cardKinds {
				held, owed, players := 0, 0, 0
				for seat := 1; seat <= seats; seat++ {
					held += hands[seat][kind]
					owed += claims[seat][kind]
					if claims[seat][kind] > 0 {
						players++
					}
				}
				left := packSize(kind) - held
				for seat := 1; seat <= seats; seat++ {
					paid := claims[seat][kind]
					if owed > left {
						paid = 0
						if players == 1 && claims[seat][kind] > 0 {
							paid = left
						}
					}
					if got := g.hand(seat)[kind] - hands[seat][kind]; got != paid {
						t.Fatal(i, "kind", kind, "seat", seat, "got", got, "want", paid, "left", left, "claims", claims)
					}
				}
				switch {
				case owed > left && players > 1:
					seen["nobody"]++
				case owed > left:
					seen["the rest"]++
				case owed > 0:
					seen["all"]++
				}
			}
		}
	})
	if len(seen) != 3 {
		t.Fatal("cases never met", seen)
	}
}

// checklist: discard.01 discard.02 discard.03 discard.04 discard.05 discard.06 discard.07 discard.08 discard.09 discard.10
// checklist: walls.05 robber.02 robber.04 income.15
func TestRulebookSeven(t *testing.T) {
	r, debts := rulebookRand(5), 0
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		corners := table.atlas().apart(t, 12)
		for i := range rounds(t, 40) {
			g, p, seats := table.fork(), newLayout(), table.seats
			active, online := 1+r.IntN(seats), !table.cities || r.IntN(2) == 0
			walls, limits, hands := make([]int, 54), make([]int, seats+1), make([][]int, seats+1)
			for seat := 1; seat <= seats; seat++ {
				limits[seat], hands[seat] = 7, make([]int, cardKinds)
				for k := range 3 {
					v := corners[(seat-1)*3+k]
					p.home(v, seat, 2)
					if g.cities && r.IntN(2) == 0 {
						walls[v] = seat
						limits[seat] += 2
					}
				}
				for kind := range cardKinds {
					if kind != iron && (kind < paper || g.cities) {
						hands[seat][kind] = r.IntN(4)
					}
				}
			}
			g.lay(p, func(s fields) {
				onTurn(s, active)
				s["goal"], s["robber"] = 30, 9
				for seat := 1; seat <= seats; seat++ {
					give(s, seat, hands[seat]...)
				}
				cards := make([]int, seats+1)
				if g.cities {
					s["walls"], s["robberOnline"] = walls, online
					if !online {
						s["robber"] = -1
					}
					held := s["progress"].(fields)["hands"].([]any)
					for seat := 1; seat <= seats; seat++ {
						held[seat], cards[seat] = []string{"catchment", "catchment"}, 2
					}
				} else {
					held := s["development"].(fields)["hands"].([]any)
					for seat := 1; seat <= seats; seat++ {
						held[seat], cards[seat] = []string{"patrol", "patrol"}, 2
					}
				}
				s["cards"] = cards // cards of a deck never count here
			})
			g.roll(3, 4, 3)
			for k := range seats {
				seat := (active-1+k)%seats + 1
				if total(hands[seat]) <= limits[seat] {
					continue
				}
				debts++
				for owed := total(hands[seat]) / 2; owed > 0; owed-- {
					var want []string
					for kind, n := range hands[seat] {
						if n > 0 {
							want = append(want, text([]any{"discard", kind}))
						}
					}
					if g.turn() != seat || whole(g.state()["discard"]) != owed || !sameMoves(g.menu(), want) {
						t.Fatal(i, "seat", g.turn(), "want", seat, "owes", g.state()["discard"], "want", owed, g.menu())
					}
					pick := want[r.IntN(len(want))]
					var kind int
					scan(t, pick, &kind)
					hands[seat][kind]--
					g.must(pick)
				}
			}
			if g.turn() != active || whole(g.state()["discard"]) != 0 || (g.phase() == "robber-seven") != online {
				t.Fatal(i, "after the discards", g.turn(), active, g.phase(), online)
			}
			if online && (len(g.menu()) != 18 || slices.Contains(g.menu(), `["progress-robber",9]`)) {
				t.Fatal("the robber must move", g.menu())
			}
			for seat := 1; seat <= seats; seat++ {
				if !slices.Equal(g.hand(seat), hands[seat]) || wholes(g.state()["cards"])[seat] != 2 {
					t.Fatal("hand", seat, g.hand(seat), hands[seat], g.state()["cards"])
				}
			}
			g.checkBank()
		}
	})
	if debts == 0 {
		t.Fatal("nobody had to discard")
	}
	// Discarded cards are for sale again.
	g, p := openRulebook(t, false, 2, nil), newLayout()
	for i, v := range g.atlas().apart(t, 2) {
		p.home(v, i+1, 1)
	}
	g.lay(p, func(s fields) { give(s, 2, 19) })
	g.roll(3, 4, 0)
	if wholes(g.state()["market"].(fields)["supply"])[wood] != 0 {
		t.Fatal("wood is left", g.state()["market"])
	}
	for range 9 {
		g.must(`["discard",0]`)
	}
	if g.checkBank(); wholes(g.state()["market"].(fields)["supply"])[wood] != 3 {
		t.Fatal("the discarded wood is gone", g.state()["market"])
	}
}

// checklist: robber.05 robber.06 robber.07 robber.08 robber.09
func TestRulebookRobberVictims(t *testing.T) {
	r := rulebookRand(6)
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a := table.atlas()
		corners := a.apart(t, 13)
		for i := range rounds(t, 30) {
			g, p, seats := table.fork(), newLayout(), table.seats
			for k, spot := range r.Perm(13) {
				p.home(corners[spot], k%seats+1, 1+r.IntN(2))
			}
			from, to := r.IntN(19), r.IntN(19)
			if from == to {
				continue
			}
			g.lay(p, func(s fields) {
				s["robber"], s["goal"] = from, 30
				if g.cities {
					s["robberOnline"] = true
				}
				for seat := 1; seat <= seats; seat++ {
					if g.cities {
						give(s, seat, 0, 0, 0, 0, 0, 0, 1, 1, 1)
						holdCards(s, seat, "catchment", "hoistwright")
					} else {
						give(s, seat, 1, 1, 1)
						s["development"].(fields)["hands"].([]any)[seat] = []string{"patrol", "patrol"}
						s["cards"].([]any)[seat] = 2
					}
				}
			})
			g.roll(3, 4, 3)
			g.must(fmt.Sprintf(`["progress-robber",%d]`, to))
			victims := map[int]bool{}
			for _, v := range a.tiles[to] {
				if p.level[v] > 0 && p.owner[v] != 1 {
					victims[p.owner[v]] = true
				}
			}
			if len(victims) > 1 {
				var want []string
				for seat := range victims {
					want = append(want, text([]any{"progress-steal", seat}))
				}
				if !sameMoves(g.menu(), want) {
					t.Fatal(i, "victims", g.menu(), want)
				}
			}
			for step := 0; g.phase() != "" && step < 4; step++ {
				g.must("[")
			}
			lost := 0
			for seat := 2; seat <= seats; seat++ {
				lost += 3 - total(g.hand(seat))
				if total(g.hand(seat)) < 3 && !victims[seat] {
					t.Fatal("robbed without a home on the tile", seat)
				}
				if wholes(g.state()["cards"])[seat] != 2 {
					t.Fatal("robbed of a card from a deck", g.state()["cards"])
				}
			}
			if lost != min(1, len(victims)) || total(g.hand(1)) != 3+lost || whole(g.state()["robber"]) != to || g.phase() != "" {
				t.Fatal(i, "stolen", lost, "victims", victims, g.hand(1), g.state()["robber"], g.phase())
			}
		}
	})
}

func (g *rulebookGame) bank(give, take [cardKinds]int) error { return g.market("bank", give, take) }

func cardsOf(kind, n int) (cards [cardKinds]int) {
	cards[kind] = n
	return cards
}

// checklist: trade.02 trade.03 trade.04 trade.05 trade.06 trade.07 trade.08 trade.09 trade.10 trade.11 trade.12
// checklist: trade.13
func TestRulebookBank(t *testing.T) {
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a, ports := table.atlas(), [][]int{}
		for _, raw := range table.state()["market"].(fields)["ports"].([]any) {
			ports = append(ports, wholes(raw))
		}
		kinds := resourceKinds
		if table.cities {
			kinds = append(slices.Clone(kinds), paper, coin, cloth)
		}
		for _, port := range append([][]int{{-1, -1, -2}}, ports...) {
			for _, end := range port[:2] {
				keep := []int{}
				if end >= 0 {
					keep = append(keep, end)
				}
				// Homes away from every port.
				for _, other := range ports {
					keep = append(keep, other[0], other[1])
				}
				homes, p := a.apart(t, table.seats, keep...), newLayout()
				for i, v := range homes {
					p.home(v, i+1, 1)
				}
				if end >= 0 {
					p.home(end, 1, 1)
				}
				g := table.fork()
				g.lay(p, func(s fields) {
					hand := make([]int, cardKinds)
					for _, kind := range kinds {
						hand[kind] = 8
					}
					give(s, 1, hand...)
				})
				g.roll(1, 2, 3)
				for _, kind := range kinds {
					rate := 4
					switch port[2] {
					case -1:
						rate = 3
					case kind:
						rate = 2
					}
					other := kinds[(slices.Index(kinds, kind)+1)%len(kinds)]
					for paid := 1; paid <= 4; paid++ {
						h := g.fork()
						if err := h.bank(cardsOf(kind, paid), cardsOf(other, 1)); (err == nil) != (paid == rate) {
							t.Fatal("port", port, "kind", kind, "paid", paid, "want", rate, err)
						}
						if paid == rate && (h.hand(1)[kind] != 8-rate || h.hand(1)[other] != 9) {
							t.Fatal("wrong exchange", h.hand(1))
						}
					}
					if h := g.fork(); rate < 4 || kind < paper {
						if err := h.bank(cardsOf(kind, 2*rate), cardsOf(other, 2)); err != nil || h.hand(1)[other] != 10 {
							t.Fatal("two lots", kind, rate, err)
						}
					}
					if g.fork().bank(cardsOf(kind, rate), cardsOf(kind, 1)) == nil {
						t.Fatal("exchanged a kind for itself", kind)
					}
				}
			}
		}
		// A road and a knight at a port give no better rate.
		free := a.apart(t, 2, func() (keep []int) {
			for _, port := range ports {
				keep = append(keep, port[0], port[1])
			}
			return keep
		}()...)
		g, p := table.fork(), newLayout()
		p.home(free[0], 1, 1)
		p.home(free[1], 2, 1)
		for _, port := range ports {
			p.road(1, port[0], port[1])
			if g.cities {
				p.post(port[0], 1, port[0]+1, 1)
			}
		}
		g.lay(p, func(s fields) { give(s, 1, plenty...) })
		g.roll(1, 2, 3)
		for _, kind := range resourceKinds {
			if rate := wholes(g.state()["market"].(fields)["rates"])[kind]; rate != 4 {
				t.Fatal("a road opened a port", kind, rate)
			}
		}
		// The last cards of a kind.
		g, p = table.fork(), newLayout()
		for i, v := range a.apart(t, table.seats) {
			p.home(v, i+1, 1)
		}
		last := kinds[len(kinds)-1]
		g.lay(p, func(s fields) {
			give(s, 1, 12)
			hand := cardsOf(last, packSize(last)-1)
			give(s, 2, hand[:]...)
		})
		g.roll(1, 2, 3)
		rate := wholes(g.state()["market"].(fields)["rates"])[wood]
		if g.fork().bank(cardsOf(wood, 2*rate), cardsOf(last, 2)) == nil {
			t.Fatal("sold two of the last card")
		}
		if err := g.bank(cardsOf(wood, rate), cardsOf(last, 1)); err != nil {
			t.Fatal("last card", err)
		}
		if g.bank(cardsOf(wood, rate), cardsOf(last, 1)) == nil {
			t.Fatal("sold a card that the bank does not have")
		}
	})
}

// checklist: walls.01 walls.02 walls.03 walls.04 build.01 build.02 build.03 build.04 build.05 recruit.01 promote.01
// checklist: active.01 development.02 levels.02 levels.03 levels.04
func TestRulebookPrices(t *testing.T) {
	prices := map[string][]int{
		"road": {1, 0, 1}, "settle": {1, 0, 1, 0, 1, 1}, "city": {0, 3, 0, 0, 2}, "wall": {0, 0, 2},
		"recruit": {0, 1, 0, 0, 0, 1}, "promote": {0, 1, 0, 0, 0, 1}, "activate": {0, 0, 0, 0, 1},
		`improve",0`: {0, 0, 0, 0, 0, 0, 1}, `improve",1`: {0, 0, 0, 0, 0, 0, 0, 1}, `improve",2`: {0, 0, 0, 0, 0, 0, 0, 0, 1},
		"development-buy": {0, 1, 0, 0, 1, 1},
	}
	played := map[string]bool{}
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a := table.atlas()
		ring := a.tiles[9]
		homes, p := a.apart(t, table.seats+1, ring...), newLayout()
		for i, v := range homes[:table.seats] {
			p.home(v, i+1, 1)
		}
		p.home(homes[table.seats], 1, 2)
		p.road(1, ring[0], ring[1], ring[2])
		if table.cities {
			p.post(ring[0], 1, 1, 1)
		}
		for action, price := range prices {
			full := append(slices.Clone(price), make([]int, cardKinds-len(price))...)
			for short := -1; short < cardKinds; short++ {
				if short >= 0 && full[short] == 0 {
					continue
				}
				g := table.fork()
				g.lay(p, func(s fields) {
					hand := slices.Clone(full)
					if short >= 0 {
						hand[short]--
					}
					give(s, 1, hand...)
					// The rival holds everything else: the bank is empty.
					rest := make([]int, cardKinds)
					for kind := range rest {
						if kind != iron && (kind < paper || table.cities) {
							rest[kind] = packSize(kind) - hand[kind]
						}
					}
					give(s, 2, rest...)
					s["serial"] = 9
				})
				g.roll(1, 2, 3)
				ok := g.choose(`["` + action)
				belongs := map[string]int{"development-buy": 1, "wall": 2, "recruit": 2, "promote": 2, "activate": 2}[action]
				if len(action) > 7 && action[:7] == "improve" {
					belongs = 2
				}
				if want := short < 0 && (belongs == 0 || (belongs == 2) == g.cities); ok != want {
					t.Fatal(action, "one card short of kind", short, "offered", ok)
				}
				if ok {
					played[action] = true
					if total(g.hand(1)) != 0 {
						t.Fatal(action, "left", g.hand(1))
					}
					g.checkBank() // the payment went back
				}
			}
		}
		if table.cities {
			g := table.fork()
			g.lay(p, func(s fields) {
				give(s, 1, 0, 0, 9)
				s["walls"].([]any)[homes[table.seats]] = 1
			})
			if g.roll(1, 2, 3); len(g.menu("wall")) > 0 {
				t.Fatal("a second wall or one under a settlement", g.menu("wall"))
			}
			q := newLayout()
			for i, v := range a.apart(t, table.seats+3) {
				q.home(v, max(1, i-2), 2)
			}
			for walls := range 5 {
				g = table.fork()
				g.lay(q, func(s fields) {
					give(s, 1, 0, 0, 9)
					for _, v := range a.apart(t, table.seats+3)[:min(walls, 4)] {
						s["walls"].([]any)[v] = 1
					}
				})
				if g.roll(1, 2, 3); (len(g.menu("wall")) > 0) != (walls < 3) {
					t.Fatal(walls, "walls stand", g.menu("wall"))
				}
			}
		}
	})
	if len(played) != len(prices) {
		t.Fatal("never bought", played)
	}
}

// checklist: board.16 board.17 build.09 build.13 build.14 score.04
func TestRulebookPieces(t *testing.T) {
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		a := table.atlas()
		ring := a.tiles[9]
		corners := a.apart(t, 12, ring[0], ring[1])
		for settlements := 1; settlements <= 5; settlements++ {
			for cities := 0; cities <= 4; cities++ {
				if settlements+cities+table.seats-1 > 12 {
					continue
				}
				g, p := table.fork(), newLayout()
				for i := range settlements + cities {
					level := 1
					if i >= settlements {
						level = 2
					}
					if i == settlements && g.cities {
						level = 3
					}
					p.home(corners[i], 1, level)
				}
				for seat := 2; seat <= g.seats; seat++ {
					p.home(corners[13-seat], seat, 1)
				}
				p.road(1, ring[0], ring[1])
				g.lay(p, func(s fields) {
					give(s, 1, plenty...)
					s["goal"] = 30
				})
				g.roll(1, 2, 3)
				if (len(g.menu("settle")) > 0) != (settlements < 5) || (len(g.menu("city")) > 0) != (cities < 4) {
					t.Fatal(settlements, "settlements", cities, "cities", g.menu("settle", "city"))
				}
				if cities < 4 {
					points := whole(g.state()["score"].([]any)[1])
					if g.must(`["city"`); len(g.menu("settle")) == 0 {
						t.Fatal("the upgrade kept the settlement piece")
					}
					if whole(g.state()["score"].([]any)[1]) != points+1 {
						t.Fatal("a city scores two", g.state()["score"])
					}
				}
			}
		}
		g, p := table.fork(), newLayout()
		for i, v := range corners[:table.seats] {
			p.home(v, i+1, 1)
		}
		g.lay(p, func(s fields) {
			give(s, 1, plenty...)
			s["stock"].([]any)[1] = 0
		})
		if g.roll(1, 2, 3); len(g.menu("road")) > 0 {
			t.Fatal("built a sixteenth road")
		}
	})
}

// checklist: peer.01 peer.02 peer.03 peer.04 peer.05 peer.06 peer.07 peer.09 peer.10 trade.14 development.06 turn.08
func TestRulebookTrades(t *testing.T) {
	eachTable(t, func(t *testing.T, table *rulebookGame) {
		p, none := newLayout(), cardsOf(wood, 0)
		for i, v := range table.atlas().apart(t, table.seats) {
			p.home(v, i+1, 1)
		}
		start := func() *rulebookGame {
			g := table.fork()
			g.lay(p, func(s fields) {
				give(s, 1, 9)
				hand := []int{0, 0, 0, 0, 9, 9}
				if g.cities {
					hand = append(hand, 2)
				}
				give(s, 2, hand...)
			})
			g.roll(1, 2, 3)
			return g
		}
		need := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		g := start()
		for range 9 { // as many deals with one partner as both like
			need(g.market("offer", cardsOf(wood, 1), cardsOf(grain, 1), []int{2}))
			need(g.market("reply", 2, cardsOf(wood, 1), cardsOf(grain, 1)))
			need(g.market("accept", 2))
		}
		if g.hand(1)[grain] != 9 || g.hand(2)[wood] != 9 || total(g.hand(1)) != 9 {
			t.Fatal("deals", g.hand(1), g.hand(2))
		}
		if g.market("offer", append(make([]int, cardKinds), 1), cardsOf(wood, 1), []int{2}) == nil {
			t.Fatal("offered a card of a deck")
		}
		// Trade, build and trade again. The brick for the road comes first.
		g = table.fork()
		g.lay(p, func(s fields) {
			give(s, 1, 9)
			give(s, 2, 0, 0, 3)
		})
		g.roll(1, 2, 3)
		for range 2 {
			need(g.market("offer", cardsOf(wood, 1), cardsOf(brick, 1), []int{2}))
			need(g.market("reply", 2, cardsOf(wood, 1), cardsOf(brick, 1)))
			need(g.market("accept", 2))
			g.must(`["road"`)
		}
		g = start() // two for one, answered with a counteroffer of several kinds
		need(g.market("offer", cardsOf(wood, 1), cardsOf(grain, 2), []int{2}))
		mixed := cardsOf(grain, 1)
		mixed[wool] = 1
		if g.cities {
			mixed[paper] = 2
		}
		need(g.market("reply", 2, cardsOf(wood, 3), mixed))
		need(g.market("accept", 2))
		if g.hand(1)[wood] != 6 || g.hand(1)[wool] != 1 || g.hand(1)[grain] != 1 || g.hand(1)[paper] != mixed[paper] {
			t.Fatal("counteroffer", g.hand(1))
		}
		g = start()
		both := cardsOf(wood, 1)
		both[grain] = 1
		for name, err := range map[string]error{
			"gift":               g.fork().market("offer", cardsOf(wood, 1), none, []int{2}),
			"request for a gift": g.fork().market("offer", none, cardsOf(grain, 1), []int{2}),
			"equal kinds":        g.fork().market("offer", cardsOf(wood, 2), both, []int{2}),
			"cards not in hand":  g.fork().market("offer", cardsOf(brick, 1), cardsOf(grain, 1), []int{2}),
			"with oneself":       g.fork().market("offer", cardsOf(wood, 1), cardsOf(grain, 1), []int{1}),
		} {
			if err == nil {
				t.Fatal("allowed:", name)
			}
		}
		// A player who is not on turn makes the first step.
		need(g.market("propose", 2, cardsOf(wood, 2), cardsOf(wool, 1)))
		need(g.market("accept", 2))
		if g.hand(1)[wool] != 1 || g.hand(2)[wood] != 2 {
			t.Fatal("proposal", g.hand(1), g.hand(2))
		}
		if g.market("propose", 1, cardsOf(wood, 1), cardsOf(wool, 1)) == nil || g.market("propose", 2, cardsOf(wood, 1), cardsOf(brick, 1)) == nil {
			t.Fatal("proposed from the turn or without the cards")
		}
		if g.seats > 2 {
			need(g.market("propose", 2, cardsOf(wood, 1), cardsOf(wool, 1)))
			if g.market("accept", 3) == nil {
				t.Fatal("two players out of turn traded")
			}
		}
	})
}
