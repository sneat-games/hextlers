package match

import (
	"fmt"
	"slices"
	"testing"
)

// checklist: levels.02 levels.03 levels.04 levels.05 levels.06 levels.07 levels.08 levels.09 levels.12
// checklist: metro.01 metro.02 metro.03 metro.04 metro.05 metro.06 metro.07 metro.08 metro.09
func TestRulebookMetropolises(t *testing.T) {
	r, seen := rulebookRand(9), map[string]int{}
	for seats := 2; seats <= 4; seats++ {
		table := openRulebook(t, true, seats, nil)
		corners := table.atlas().apart(t, 12)
		for i := range rounds(t, 250) {
			g, p := table.fork(), newLayout()
			cities, levels, next := make([][]int, seats+1), make([][]int, seats+1), 0
			for seat := 1; seat <= seats; seat++ {
				levels[seat] = []int{r.IntN(4), r.IntN(4), r.IntN(4)}
				p.home(corners[next], seat, 1)
				next++
				for range r.IntN(12 / seats) {
					if len(cities[seat]) == 4 {
						break
					}
					p.home(corners[next], seat, 2)
					cities[seat] = append(cities[seat], corners[next])
					next++
				}
			}
			host := []int{-1, -1, -1}
			for track := range 3 {
				seat := 1 + r.IntN(seats)
				k := slices.IndexFunc(cities[seat], func(v int) bool { return p.level[v] == 2 })
				if k < 0 || r.IntN(4) == 0 {
					continue
				}
				host[track], levels[seat][track] = cities[seat][k], 4+r.IntN(2)
				p.level[host[track]] = 3
				for rival := 1; rival <= seats; rival++ {
					if rival != seat && r.IntN(2) == 0 {
						levels[rival][track] = 4 + r.IntN(levels[seat][track]-3)
					}
				}
			}
			goods := []int{r.IntN(12), r.IntN(12), r.IntN(12)}
			g.lay(p, func(s fields) {
				s["metropolises"], s["goal"] = host, 30
				for seat := 1; seat <= seats; seat++ {
					s["levels"].([]any)[seat] = levels[seat]
					give(s, seat, 0, 0, 0, 0, 0, 0, map[bool]int{true: goods[0]}[seat == 1], map[bool]int{true: goods[1]}[seat == 1], map[bool]int{true: goods[2]}[seat == 1])
				}
			})
			g.roll(1, 2, 6)
			for g.phase() == "relief" {
				g.must("[")
			}
			for range 4 {
				var free, want []any
				for _, v := range cities[1] {
					if p.level[v] == 2 {
						free = append(free, v)
					}
				}
				for track := range 3 {
					level := levels[1][track] + 1
					if level > 5 || len(cities[1]) == 0 || goods[track] < level {
						continue
					}
					holder := 0
					if host[track] >= 0 {
						holder = p.owner[host[track]]
					}
					plain := []any{"improve", track, level}
					switch {
					case level < 4 || holder == 1:
						want = append(want, text(plain))
					case len(free) == 0:
						seen["no free city"]++
					case holder == 0 || level == 5 && levels[holder][track] == 4:
						for _, v := range free {
							want = append(want, text(append(slices.Clone(plain), v)))
						}
					default:
						want = append(want, text(plain))
					}
				}
				entries := make([]string, len(want))
				for k, m := range want {
					entries[k] = m.(string)
				}
				if got := g.menu("improve", "metropolis"); !sameMoves(got, entries) {
					t.Fatal(i, "improvements", got, entries, levels, goods, host)
				}
				if len(entries) == 0 {
					break
				}
				pick, resources := entries[r.IntN(len(entries))], g.hand(1)[:paper]
				var track, level, v int
				named, _ := fmt.Sscanf(pick, `["improve",%d,%d,%d]`, &track, &level, &v)
				g.must(pick)
				levels[1][track] = level
				goods[track] -= level
				if named == 3 {
					if host[track] >= 0 {
						p.level[host[track]] = 2
						seen["taken"]++
					} else {
						seen["first"]++
					}
					host[track], p.level[v] = v, 3
				}
				if !slices.Equal(g.hand(1)[paper:], goods) || !slices.Equal(g.hand(1)[:paper], resources) ||
					!slices.Equal(wholes(g.state()["score"]), p.score(seats, 0)) || text(g.state()["sites"]) != text(p.sites()) {
					t.Fatal(i, pick, g.hand(1), goods, g.state()["score"], p.score(seats, 0))
				}
			}
		}
	}
	if len(seen) != 3 {
		t.Fatal("cases never met", seen)
	}
}

// checklist: levels.13 levels.14
func TestRulebookScienceThree(t *testing.T) {
	r, chosen, short := rulebookRand(10), 0, 0
	for seats := 2; seats <= 4; seats++ {
		table := openRulebook(t, true, seats, nil)
		a := table.atlas()
		corners := a.apart(t, 12)
		for i := range rounds(t, 200) {
			g, p := table.fork(), newLayout()
			active, robber, seven := 1+r.IntN(seats), r.IntN(19), r.IntN(6) == 0
			for k, spot := range r.Perm(12)[:seats+r.IntN(5)] {
				p.home(corners[spot], k%seats+1, 1)
			}
			science := make([]int, seats+1)
			full := make([]int, cardKinds)
			for _, kind := range resourceKinds {
				if r.IntN(3) == 0 {
					full[kind] = 19 - r.IntN(3)
				}
			}
			var terrain [][]int
			for _, raw := range table.state()["terrain"].([]any) {
				kind, number := wholes(raw)[0], 12
				if kind < 0 {
					number = 0
				} else if r.IntN(3) == 0 {
					number = 5
				}
				terrain = append(terrain, []int{kind, number})
			}
			g.lay(p, func(s fields) {
				onTurn(s, active)
				s["terrain"], s["robber"], s["robberOnline"], s["goal"] = terrain, robber, true, 30
				for seat := 1; seat <= seats; seat++ {
					science[seat] = 1 + r.IntN(5)
					s["levels"].([]any)[seat] = []int{science[seat], 0, 0}
				}
				give(s, seats, full...)
			})
			empty := g.fork()
			if seven {
				g.roll(3, 4, 6)
				if g.phase() == "relief" {
					t.Fatal(i, "a choice on seven")
				}
				continue
			}
			g.roll(2, 3, 6)
			// The hands after production tell who got nothing. TestRulebookIncome
			// checks production itself, shortages included.
			for k := range seats {
				seat := (active-1+k)%seats + 1
				owed := false
				for tile, around := range a.tiles {
					owed = owed || tile != robber && terrain[tile][1] == 5 && slices.ContainsFunc(around, func(v int) bool { return p.owner[v] == seat })
				}
				nothing := slices.Equal(g.hand(seat), empty.hand(seat))
				if science[seat] < 3 || !nothing {
					if g.phase() == "relief" && g.turn() == seat {
						t.Fatal(i, "a choice without the right", seat, science[seat], nothing)
					}
					continue
				}
				if owed {
					short++
				}
				var want []string
				for _, kind := range resourceKinds {
					left := 19
					for other := 1; other <= seats; other++ {
						left -= g.hand(other)[kind]
					}
					if left > 0 {
						want = append(want, text([]any{"progress-kind", kind}))
					}
				}
				// The card is offered, not forced. Without a decision the first move counts.
				const pass = `["progress-pass"]`
				want = append(want, pass)
				if moves := g.menu(); len(moves) == 0 || moves[len(moves)-1] != pass {
					t.Fatal(i, "the pass is not last", moves)
				}
				if g.phase() != "relief" || g.turn() != seat || !sameMoves(g.menu(), want) {
					t.Fatal(i, "seat", seat, "asked", g.turn(), g.phase(), g.menu(), want)
				}
				had := total(g.hand(seat))
				move, gain := want[r.IntN(len(want))], 1
				if move == pass {
					gain = 0
				}
				if g.must(move); total(g.hand(seat)) != had+gain {
					t.Fatal(i, "wrong cards for seat", seat, move)
				}
				chosen++
			}
			if g.phase() != "" || g.turn() != active {
				t.Fatal(i, "end", g.phase(), g.turn())
			}
		}
	}
	if chosen == 0 || short == 0 {
		t.Fatal("cases never met", chosen, short)
	}
}

// checklist: levels.15 merchant.01 merchant.02 merchant.03 merchant.04
func TestRulebookRates(t *testing.T) {
	table := openRulebook(t, true, 2, nil)
	a := table.atlas()
	inland := a.tiles[9]
	p := newLayout()
	p.home(inland[0], 1, 1)
	p.home(inland[3], 2, 1)
	for level := range 6 {
		g := table.fork()
		g.lay(p, func(s fields) {
			give(s, 1, 0, 0, 0, 0, 0, 0, 5, 1)
			s["levels"].([]any)[1] = []int{0, 0, level}
		})
		g.roll(1, 2, 6)
		if err := g.fork().bank(cardsOf(paper, 2), cardsOf(grain, 1)); (err == nil) != (level >= 3) {
			t.Fatal("two papers for grain at trade", level, err)
		}
		if err := g.fork().bank(cardsOf(paper, 2), cardsOf(cloth, 1)); (err == nil) != (level >= 3) {
			t.Fatal("two papers for cloth at trade", level, err)
		}
		mixed := cardsOf(paper, 1)
		mixed[coin] = 1
		if g.fork().bank(mixed, cardsOf(grain, 1)) == nil {
			t.Fatal("sold a mixed pair")
		}
		g.must(`["wait"]`)
		if g.must(`["wait"]`); wholes(g.state()["market"].(fields)["rates"])[paper] != 4 {
			t.Fatal("the rival trades at my rate", g.state()["market"])
		}
	}
	g := table.fork()
	g.lay(p, func(s fields) {
		holdCards(s, 1, "market-steward")
		s["merchant"], s["merchantSeat"] = slices.IndexFunc(a.tiles, func(around []int) bool { return slices.Contains(around, inland[3]) }), 2
	})
	g.roll(1, 2, 6)
	g.must(`["progress-play","market-steward"]`)
	want := []string{`["progress-pass"]`}
	for tile, around := range a.tiles {
		if slices.Contains(around, inland[0]) {
			want = append(want, text([]any{"progress-merchant", tile}))
		}
	}
	if got := g.menu(); !sameMoves(got, want) {
		t.Fatal("places for the merchant", got, want)
	}
	for tile, raw := range g.state()["terrain"].([]any) {
		h := g.fork()
		if !h.choose(text([]any{"progress-merchant", tile})) {
			continue
		}
		rates, kind := wholes(h.state()["market"].(fields)["rates"]), wholes(raw)[0]
		for other, rate := range rates {
			if want := map[bool]int{true: 2, false: 4}[other == kind]; rate != want && other != iron {
				t.Fatal("merchant on", kind, "rates", rates)
			}
		}
		if !slices.Equal(wholes(h.state()["score"]), []int{0, 2, 1}) {
			t.Fatal("the merchant's point", h.state()["score"])
		}
	}
}

// holdCards puts progress cards into a hand.
func holdCards(s fields, seat int, cards ...string) {
	s["progress"].(fields)["hands"].([]any)[seat] = cards
	s["cards"].([]any)[seat] = len(cards)
}

// checklist: event.01 event.02 event.03 event.04 event.05 event.06 event.07 progress.02 progress.04 progress.05
// checklist: progress.07 progress.08 progress.09 progress.12 science.10 politics.08
func TestRulebookDraws(t *testing.T) {
	table := openRulebook(t, true, 3, nil)
	corners, p := table.atlas().apart(t, 3), newLayout()
	for i, v := range corners {
		p.home(v, i+1, 1)
	}
	for track := range 3 {
		for level := range 6 {
			for red := 1; red <= 6; red++ {
				g := table.fork()
				g.lay(p, func(s fields) {
					onTurn(s, 2)
					for _, seat := range []int{1, 3} {
						levels := []int{0, 0, 0}
						levels[track] = level
						s["levels"].([]any)[seat] = levels
					}
				})
				g.roll(6, red, track+1)
				want := map[bool]int{true: 1}[level > 0 && red <= level+1]
				for seat := 1; seat <= 3; seat++ {
					drawn := wholes(g.state()["cards"])[seat] + len(g.revealed(seat))
					if drawn != want*(seat%2) {
						t.Fatal("track", track, "level", level, "red", red, "seat", seat, "drew", drawn)
					}
				}
				if want == 1 && !slices.Equal(wholes(g.state()["awards"]), []int{3, 1}) {
					t.Fatal("order from the player on turn", g.state()["awards"])
				}
			}
		}
	}
	points := 0
	// Four cards are the most outside the own turn; the owner waits for the end.
	four := []string{"catchment", "catchment", "hoistwright", "hoistwright"}
	for _, active := range []int{1, 2} {
		g := table.fork()
		g.lay(p, func(s fields) {
			onTurn(s, active)
			holdCards(s, 1, four...)
			s["levels"].([]any)[1] = []int{1, 0, 0}
			s["progress"].(fields)["decks"].([]any)[0] = []int{0, 0}
		})
		g.roll(1, 1, 1)
		if active == 1 {
			if g.phase() != "" || wholes(g.state()["cards"])[1] != 5 {
				t.Fatal("five cards in the own turn", g.phase(), g.state()["cards"])
			}
			if !slices.Contains(g.menu(), `["progress-play","catchment"]`) {
				t.Fatal("the drawn card waits a turn", g.menu())
			}
			g.must(`["wait"]`)
		}
		if g.phase() != "discard" || g.turn() != 1 {
			t.Fatal("the fifth card stays", active, g.phase(), g.turn())
		}
		g.must(`["progress-discard","catchment"]`)
		deck := wholes(g.state()["progress"].(fields)["decks"].([]any)[0])
		if wholes(g.state()["cards"])[1] != 4 || len(deck) != 2 || deck[1] == deck[0] {
			t.Fatal("the discarded card is not under its deck", g.state()["cards"], deck)
		}
	}
	// A point card shows at once, scores, and never counts against the four.
	for track, kinds := range []int{10, 9, 6} { // science and politics have one each
		shown := 0
		for card := range kinds {
			g := table.fork()
			g.lay(p, func(s fields) {
				onTurn(s, 2)
				holdCards(s, 1, four...)
				levels := []int{0, 0, 0}
				levels[track] = 1
				s["levels"].([]any)[1] = levels
				s["progress"].(fields)["decks"].([]any)[track] = []int{card}
			})
			g.roll(1, 1, track+1)
			if len(g.revealed(1)) == 0 {
				if g.phase() != "discard" || g.turn() != 1 {
					t.Fatal("hidden fifth card", track, card, g.phase())
				}
				continue
			}
			shown++
			if g.phase() != "" || !slices.Equal(wholes(g.state()["score"]), []int{0, 2, 1, 1}) || wholes(g.state()["cards"])[1] != 4 {
				t.Fatal("point card", g.phase(), g.revealed(1), g.state()["score"], g.state()["cards"])
			}
		}
		points += shown
	}
	if points != 2 {
		t.Fatal("point cards", points)
	}
}

// checklist: development.01 development.04 development.05 development.07 development.08 development.09 development.10
// checklist: development.12 base.01 base.02 base.03 base.04 base.05 army.01 army.02 army.03 army.04
func TestRulebookDevelopmentCards(t *testing.T) {
	for seats := 2; seats <= 4; seats++ {
		table := openRulebook(t, false, seats, nil)
		a := table.atlas()
		ring := a.tiles[9]
		p := newLayout()
		for i, v := range a.apart(t, seats, ring...) {
			p.home(v, i+1, 1)
		}
		p.road(1, ring[0], ring[1])
		pile := table.state()["development"].(fields)["pile"].([]any)
		count := map[any]int{}
		for _, card := range pile {
			count[card]++
		}
		if len(pile) != 25 || text(count["patrol"]) != "14" || text(count["charter"]) != "5" ||
			count["roadworks"] != 2 || count["harvest"] != 2 || count["levy"] != 2 {
			t.Fatal("deck", count)
		}
		hold := func(before bool, change func(fields), cards ...string) *rulebookGame {
			g := table.fork()
			g.lay(p, func(s fields) {
				s["development"].(fields)["hands"].([]any)[1], s["cards"].([]any)[1] = cards, len(cards)
				if before {
					menu := []any{[]any{"wait"}}
					for _, card := range cards {
						menu = append(menu, []any{"development-play", card})
					}
					s["before"], s["menu"] = true, menu
				}
				if change != nil {
					change(s)
				}
			})
			if !before {
				g.roll(1, 2, 0)
			}
			return g
		}
		// Bought cards wait a turn, older copies do not, and one play is all.
		g := hold(false, func(s fields) {
			give(s, 1, plenty...)
			s["development"].(fields)["pile"] = []string{"levy", "harvest"}
		}, "levy")
		g.must(`["development-buy"]`)
		if got := g.menu("development-play"); !slices.Equal(got, []string{`["development-play","levy"]`}) {
			t.Fatal("after buying a second copy", got)
		}
		g.must(`["development-buy"]`)
		if got := g.menu("development-buy", "development-play"); !slices.Equal(got, []string{`["development-play","levy"]`}) {
			t.Fatal("an empty deck or a new card", got)
		}
		give2 := func(s fields) {
			for seat := 2; seat <= seats; seat++ {
				give(s, seat, 3, 0, 2)
			}
		}
		g = hold(false, give2, "levy", "patrol")
		g.must(`["development-play","levy"]`)
		g.must(text([]any{"development-resource", wood}))
		if g.hand(1)[wood] != 3*(seats-1) || total(g.hand(1)) != g.hand(1)[wood] || g.hand(2)[wood] != 0 || g.hand(2)[brick] != 2 {
			t.Fatal("one kind from everybody", g.hand(1), g.hand(2))
		}
		if len(g.menu("development-play")) > 0 || len(g.state()["development"].(fields)["pile"].([]any)) != 25 {
			t.Fatal("a second card in one turn, or the played one went back")
		}
		g = hold(false, func(s fields) { give(s, 2, 18, 19, 19, 0, 0, 0) }, "harvest")
		g.must(`["development-play","harvest"]`)
		if got := g.menu(); !sameMoves(got, []string{`["development-resource",0]`, `["development-resource",4]`, `["development-resource",5]`}) {
			t.Fatal("two cards from the bank", got)
		}
		g.must(`["development-resource",0]`)
		if got := g.menu(); !sameMoves(got, []string{`["development-resource",4]`, `["development-resource",5]`}) {
			t.Fatal("the second card", got)
		}
		g.must(`["development-resource",4]`)
		if g.hand(1)[wood] != 1 || g.hand(1)[grain] != 1 || g.phase() != "" {
			t.Fatal("harvest", g.hand(1), g.phase())
		}
		for _, stock := range []int{2, 1} {
			g = hold(false, func(s fields) { s["stock"].([]any)[1] = stock }, "roadworks")
			g.must(`["development-play","roadworks"]`)
			for g.phase() != "" {
				g.must(`["progress-build"`)
			}
			if len(g.state()["roads"].([]any)) != 1+stock || total(g.hand(1)) != 0 {
				t.Fatal("free roads", stock, g.state()["roads"])
			}
		}
		// The third patrol takes the award, also before the roll; a tie does not.
		for _, rival := range []int{0, 3} {
			g = hold(true, func(s fields) {
				army := make([]int, seats+1)
				army[1], army[2] = 2, rival
				s["development"].(fields)["army"], s["development"].(fields)["leader"] = army, min(rival, 1)*2
			}, "patrol")
			g.must(`["development-play","patrol"]`)
			if len(g.menu()) != 18 {
				t.Fatal("the patrol moves the robber", g.menu())
			}
			for g.phase() != "" {
				g.must("[")
			}
			leader := map[int]int{0: 1, 3: 2}[rival]
			if d := g.state()["development"].(fields); whole(d["leader"]) != leader || wholes(d["army"])[1] != 3 ||
				wholes(g.state()["score"])[leader] != 3 {
				t.Fatal("award against", rival, d["leader"], g.state()["score"])
			}
			g.roll(1, 2, 0)
			if whole(g.state()["die"]) != 3 {
				t.Fatal("no roll after a card before it")
			}
		}
		// The bought point that reaches the goal wins at once.
		q := *p
		for _, v := range a.apart(t, 9, ring...)[5:9] {
			q.home(v, 1, 2)
		}
		g = table.fork()
		g.lay(&q, func(s fields) {
			give(s, 1, plenty...)
			s["development"].(fields)["pile"] = []string{"charter"}
		})
		g.roll(1, 2, 0)
		if g.must(`["development-buy"]`); whole(g.state()["won"]) != 1 {
			t.Fatal("the last point was bought", g.state()["score"], g.state()["won"])
		}
	}
}

// The choice of starting cards is a rule of this house. The classic one is the
// cards of the second home.
//
// checklist: opening.16
func TestRulebookStartingCards(t *testing.T) {
	for _, cities := range []bool{false, true} {
		hands := map[string][]int{}
		for _, choice := range []string{"second", "each", "none", "both"} {
			g := openRulebook(t, cities, 3, fields{"startingCards": choice})
			hands[choice] = append(append(g.hand(1), g.hand(2)...), g.hand(3)...)
		}
		for i := range hands["second"] {
			each := map[bool]int{true: 1}[slices.Contains(resourceKinds, i%cardKinds)]
			if hands["none"][i] != 0 || hands["each"][i] != each || hands["both"][i] != hands["second"][i]+each {
				t.Fatal(modeName(cities), hands)
			}
		}
		if total(hands["second"]) == 0 {
			t.Fatal("no cards from the second homes")
		}
	}
}

// Rules of different parts that meet on one corner.
//
// checklist: merchant.05 science.06 pillage.05 pillage.08 metro.07 board.17
func TestRulebookMeetings(t *testing.T) {
	c := newCardTable(t)
	// The merchant may stand on the desert: a point, but no rate.
	desert := slices.IndexFunc(c.table.state()["terrain"].([]any), func(raw any) bool { return wholes(raw)[0] < 0 })
	p := newLayout()
	p.home(c.tiles[desert][0], 1, 1)
	p.home(c.homes[1], 2, 1)
	p.home(c.homes[2], 3, 1)
	g := c.hold(p, nil, "market-steward")
	rates := text(g.state()["market"].(fields)["rates"])
	g.play("market-steward")
	g.must(text([]any{"progress-merchant", desert}))
	if text(g.state()["market"].(fields)["rates"]) != rates || !slices.Equal(wholes(g.state()["score"]), []int{0, 2, 1, 1}) {
		t.Fatal("merchant on the desert", g.state()["market"], g.state()["score"])
	}
	// A city on its side is stood up at the cheap price as well.
	corners := c.apart(t, 8)
	p = newLayout()
	for _, v := range corners[:5] {
		p.home(v, 1, 1)
	}
	lost := corners[5]
	p.home(lost, 1, 2)
	p.home(corners[6], 2, 1)
	p.home(corners[7], 3, 1)
	g = c.table.fork()
	g.lay(p, func(s fields) {
		holdCards(s, 1, "ward-clinic")
		give(s, 1, 0, 2, 0, 0, 1)
		s["barbarians"], s["goal"] = 6, 30
	})
	g.roll(1, 2, 6)
	g.must(text([]any{"progress-pillage", lost}))
	if len(g.menu("city")) != 0 {
		t.Fatal("a full price with too few cards", g.menu("city"))
	}
	g.play("ward-clinic")
	if got := g.menu("city"); !slices.Equal(got, []string{text([]any{"city", lost})}) {
		t.Fatal("cheap repair", got)
	}
	if g.must(`["city"`); total(g.hand(1)) != 0 || wholes(g.state()["score"])[1] != 7 {
		t.Fatal("after the repair", g.hand(1), g.state()["score"])
	}
	// The pieces of four cities, one with a metropolis and one on its side.
	p = newLayout()
	for i, v := range corners[:6] {
		p.home(v, 1, 1+i/5)
	}
	extra := c.apart(t, 5, corners[:6]...)
	p.home(extra[0], 1, 3)
	p.home(extra[1], 1, 2)
	p.home(extra[2], 1, 2)
	p.home(extra[3], 2, 1)
	p.home(extra[4], 3, 1)
	g = c.table.fork()
	g.lay(p, func(s fields) {
		give(s, 1, plenty...)
		s["metropolises"] = []int{extra[0], -1, -1}
		s["levels"].([]any)[1] = []int{4, 0, 0}
		s["barbarians"], s["goal"] = 6, 40
	})
	g.roll(1, 2, 6)
	want := []string{}
	for _, v := range []int{corners[5], extra[1], extra[2]} {
		want = append(want, text([]any{"progress-pillage", v}))
	}
	if got := g.menu(); !sameMoves(got, want) {
		t.Fatal("a metropolis is safe", got, want)
	}
	g.must(want[0])
	if g.phase() != "relief" {
		t.Fatal("science four without income", g.phase(), g.menu())
	}
	g.must(`["progress-kind"`)
	if got := g.menu("city"); !slices.Equal(got, []string{text([]any{"city", corners[5]})}) {
		t.Fatal("the fourth piece lies on its side", got)
	}
	if g.must(`["city"`); len(g.menu("city")) != 0 {
		t.Fatal("a fifth city", g.menu("city"))
	}
}
