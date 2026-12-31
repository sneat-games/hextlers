package match

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// randomKnights spreads knights with at most two of a rank over the ends of
// each seat's roads and tells which of them are ready.
func randomKnights(r *rand.Rand, a atlas, p *layout, seats int) fields {
	ready, id := fields{}, 0
	for seat := 1; seat <= seats; seat++ {
		var ends []int
		for v := range p.owner {
			if p.owner[v] == 0 && slices.ContainsFunc(a.beside[v], func(w int) bool { return p.roads[side(v, w)] == seat }) {
				ends = append(ends, v)
			}
		}
		ranks := map[int]int{}
		for range 6 {
			if len(ends) == 0 {
				break
			}
			v, rank := ends[r.IntN(len(ends))], 1+r.IntN(3)
			if p.owner[v] != 0 || ranks[rank] == 2 {
				continue
			}
			ranks[rank]++
			id++
			p.post(v, seat, id, rank)
			if r.IntN(3) > 0 {
				ready[fmt.Sprint(id)] = true
			}
		}
	}
	return ready
}

// checklist: move.01 move.02 move.03 move.04 move.05 move.06 move.07 move.08 move.09 move.10 move.11 move.12 move.13 move.14
// checklist: active.03 active.04 active.05 route.03 recruit.09
func TestRulebookKnightActions(t *testing.T) {
	r, seen := rulebookRand(7), map[string]int{}
	for seats := 2; seats <= 4; seats++ {
		table := openRulebook(t, true, seats, nil)
		a := table.atlas()
		for i := range rounds(t, 350) {
			p, robber, online := newLayout(), r.IntN(19), r.IntN(5) > 0
			randomRoads(r, a, p, seats, 14)
			ready := randomKnights(r, a, p, seats)
			before := p.lengths(a, seats)
			holder := awarded(before, 0, 5)
			base := table.fork()
			base.lay(p, func(s fields) {
				s["progress"].(fields)["active"], s["serial"], s["goal"] = ready, 99, 30
				s["robber"], s["robberOnline"] = robber, online
				if !online {
					s["robber"] = -1
				}
				for seat := 1; seat <= seats; seat++ {
					give(s, seat, 1, 0, 0, 0, 1)
				}
				s["route"] = fields{"holder": holder, "lengths": before, "minimum": 5, "points": 2}
			})
			base.roll(1, 2, 3)
			var moves, chases []string
			type attack struct{ from, to int }
			attacks := map[string]attack{}
			for v, k := range p.knights {
				if p.owner[v] != 1 || k.id == 0 || ready[fmt.Sprint(k.id)] == nil {
					continue
				}
				free, rivals := p.walk(a, 1, v)
				for w := range free {
					moves = append(moves, text([]any{"move", v, w, k.id}))
				}
				for w := range rivals {
					if p.level[w] == 0 && p.knights[w].rank < k.rank {
						attacks[text([]any{"displace", v, w, k.id})] = attack{v, w}
					}
				}
				if online && slices.Contains(a.tiles[robber], v) {
					chases = append(chases, text([]any{"chase", v, k.id}))
				}
			}
			want := slices.Clone(moves)
			want = append(want, chases...)
			for m := range attacks {
				want = append(want, m)
			}
			if got := base.menu("move", "displace", "chase"); !sameMoves(got, want) {
				t.Fatal(i, "knight actions", got, want)
			}
			if len(moves) > 0 {
				g, pick := base.fork(), moves[r.IntN(len(moves))]
				var from, to, id int
				scan(t, pick, &from, &to, &id)
				g.must(pick)
				q := *p
				q.owner[to], q.knights[to], q.owner[from], q.knights[from] = 1, p.knights[from], 0, piece{}
				g.checkKnights(t, a, &q, holder)
				g.actsOnce(t, to, id)
				seen["move"]++
			}
			for pick, step := range attacks {
				g, q := base.fork(), *p
				attacker, loser, seat := p.knights[step.from], p.knights[step.to], p.owner[step.to]
				g.must(pick)
				q.owner[step.from], q.knights[step.from] = 0, piece{}
				q.owner[step.to], q.knights[step.to] = 1, attacker
				free, _ := q.walk(a, seat, step.to)
				var ways []string
				for w := range free {
					ways = append(ways, text([]any{"progress-retreat", w}))
				}
				if len(ways) == 0 {
					ways = []string{`["progress-retreat",-1]`}
				}
				if g.turn() != seat || !sameMoves(g.menu(), ways) {
					t.Fatal(i, pick, "retreat of seat", seat, "asked", g.turn(), g.menu(), ways)
				}
				slices.Sort(ways)
				way, to := ways[r.IntN(len(ways))], 0
				scan(t, way, &to)
				g.must(way)
				if to >= 0 {
					q.owner[to], q.knights[to] = seat, loser
				} else {
					seen["lost"]++
				}
				g.checkKnights(t, a, &q, holder)
				if still := g.ready()[fmt.Sprint(loser.id)] != nil; still != (to >= 0 && ready[fmt.Sprint(loser.id)] != nil) {
					t.Fatal(i, "the displaced knight changed its readiness", still)
				}
				g.actsOnce(t, step.to, attacker.id)
				seen["displace"]++
			}
			for _, pick := range chases {
				g := base.fork()
				var from, id int
				scan(t, pick, &from, &id)
				g.must(pick)
				if g.phase() != "robber-seven" || len(g.menu()) != 18 || slices.Contains(g.menu(), fmt.Sprintf(`["progress-robber",%d]`, robber)) {
					t.Fatal(i, "chase", g.phase(), g.menu())
				}
				tile := (robber + 1 + r.IntN(18)) % 19
				g.must(fmt.Sprintf(`["progress-robber",%d]`, tile))
				victims := 0
				for seat := 2; seat <= seats; seat++ {
					if slices.ContainsFunc(a.tiles[tile], func(v int) bool { return p.owner[v] == seat && p.level[v] > 0 }) {
						victims = 1
					}
				}
				for step := 0; g.phase() != "" && step < 4; step++ {
					g.must("[")
				}
				if whole(g.state()["robber"]) != tile || total(g.hand(1)) != 2+victims || g.turn() != 1 || whole(g.state()["discard"]) != 0 {
					t.Fatal(i, "after the chase", g.state()["robber"], tile, g.hand(1), victims)
				}
				g.actsOnce(t, from, id)
				seen["chase"]++
			}
		}
	}
	if len(seen) != 4 {
		t.Fatal("cases never met", seen)
	}
}

func (g *rulebookGame) checkKnights(t *testing.T, a atlas, p *layout, holder int) {
	t.Helper()
	lengths := p.lengths(a, g.seats)
	award := awarded(lengths, holder, 5)
	route := g.state()["route"].(fields)
	if text(g.state()["sites"]) != text(p.sites()) || !slices.Equal(wholes(route["lengths"]), lengths) || whole(route["holder"]) != award ||
		!slices.Equal(wholes(g.state()["score"]), p.score(g.seats, award)) || g.turn() != 1 || g.phase() != "" {
		t.Fatal("board", text(g.state()["sites"]), "want", text(p.sites()), text(route), lengths, award, g.state()["score"])
	}
}

// actsOnce checks that a knight rests after acting and cannot act again in the
// turn, not even when grain makes it ready once more.
func (g *rulebookGame) actsOnce(t *testing.T, corner, id int) {
	t.Helper()
	for range 2 {
		for _, m := range g.menu("move", "displace", "chase") {
			var from int
			for _, kind := range []string{"move", "displace", "chase"} {
				if n, _ := fmt.Sscanf(m, `["`+kind+`",%d`, &from); n == 1 && from == corner {
					t.Fatal("the knight acts twice", m)
				}
			}
		}
		if g.ready()[fmt.Sprint(id)] != nil {
			return
		}
		g.must(text([]any{"activate", corner, id}))
	}
	t.Fatal("grain did not make the knight ready")
}

// checklist: recruit.02 recruit.03 recruit.04 recruit.05 recruit.06 recruit.07 recruit.08 recruit.09 recruit.10
// checklist: active.02 active.03 promote.02 promote.03 promote.04 promote.05 promote.06 promote.07 levels.16 turn.07
func TestRulebookKnightPlaces(t *testing.T) {
	table := openRulebook(t, true, 3, nil)
	a := table.atlas()
	ring := a.tiles[9]
	homes := a.apart(t, 4, ring...)
	at := func(change func(*layout, fields)) *rulebookGame {
		p, g, s2 := newLayout(), table.fork(), fields{}
		for i, v := range homes[:3] {
			p.home(v, i+1, 1)
		}
		change(p, s2)
		g.lay(p, func(s fields) {
			give(s, 1, plenty...)
			s["serial"] = 9
			for key, value := range s2 {
				switch key {
				case "politics":
					s["levels"].([]any)[1] = []any{0, value, 0}
				case "active":
					s["progress"].(fields)["active"] = value
				default:
					s[key] = value
				}
			}
		})
		g.roll(1, 2, 3)
		return g
	}
	g := at(func(*layout, fields) {})
	if got := g.menu("recruit"); len(got) != 0 {
		t.Fatal("recruited without a road", got)
	}
	g = at(func(p *layout, _ fields) { p.road(1, ring[0], ring[1], ring[2]) })
	want := []string{text([]any{"recruit", ring[0]}), text([]any{"recruit", ring[1]}), text([]any{"recruit", ring[2]})}
	if got := g.menu("recruit"); !sameMoves(got, want) {
		t.Fatal("places to recruit", got, want)
	}
	g.must(want[1])
	if len(g.ready()) != 0 || len(g.menu("recruit")) != 2 {
		t.Fatal("a recruit is ready or stands with another", g.ready(), g.menu("recruit"))
	}
	if len(g.menu("activate")) != 1 {
		t.Fatal("a recruit cannot become ready in its first turn", g.menu())
	}
	g.must(`["activate"`)
	if got := g.menu("move", "chase"); len(got) != 0 {
		t.Fatal("a knight acted in the turn it became ready", got)
	}
	g.must(`["recruit"`)
	if got := g.menu("recruit"); len(got) != 0 {
		t.Fatal("a third basic knight", got)
	}
	g.must(`["promote"`)
	if got := g.menu("recruit"); len(got) == 0 {
		t.Fatal("the promotion kept the basic piece")
	}
	if len(g.menu("promote")) != 1 {
		t.Fatal("promoted a knight twice in a turn", g.menu("promote"))
	}
	for politics := range 6 {
		for others := range 3 {
			g = at(func(p *layout, s fields) {
				p.post(ring[0], 1, 1, 2)
				for i := range others {
					p.post(ring[2+2*i], 1, 2+i, 3)
				}
				s["politics"], s["active"] = politics, fields{"1": true}
			})
			if (len(g.menu("promote")) > 0) != (politics >= 3 && others < 2) {
				t.Fatal("rank three with politics", politics, "and", others, "of them", g.menu("promote"))
			}
			if g.choose(`["promote"`) && g.ready()["1"] == nil {
				t.Fatal("a promotion made the knight rest")
			}
		}
	}
	// Knights close corners: a settlement needs a free one, also from its own.
	for _, seat := range []int{1, 2} {
		g = at(func(p *layout, _ fields) {
			p.road(1, ring[0], ring[1])
			p.post(ring[1], seat, 1, 1)
		})
		if got := g.menu("settle"); !sameMoves(got, []string{text([]any{"settle", ring[0]})}) {
			t.Fatal("settle beside a knight of seat", seat, got)
		}
		beyond := side(ring[1], ring[2])
		if got := slices.Contains(g.menu("road"), text([]any{"road", beyond[0], beyond[1]})); got != (seat == 1) {
			t.Fatal("road past a knight of seat", seat, got)
		}
	}
	// No chase before the robber has come.
	g = at(func(p *layout, s fields) {
		p.post(ring[0], 1, 1, 1)
		s["active"], s["robber"] = fields{"1": true}, -1
	})
	if len(g.menu("chase")) > 0 {
		t.Fatal("chased a robber that is not on the island")
	}
}

// checklist: ship.01 ship.02 ship.03 ship.04 ship.05 defence.01 defence.02 defence.03 defence.04 defence.05 defence.06
// checklist: defence.07 defence.08 defence.09 defence.10 defence.11 pillage.01 pillage.02 pillage.03 pillage.04 pillage.05 pillage.06
// checklist: robber.03 walls.06
func TestRulebookBarbarians(t *testing.T) {
	r, seen := rulebookRand(8), map[string]int{}
	for seats := 2; seats <= 4; seats++ {
		table := openRulebook(t, true, seats, nil)
		corners := table.atlas().apart(t, 18)
		for i := range rounds(t, 250) {
			g, p := table.fork(), newLayout()
			active, spots, next := 1+r.IntN(seats), r.Perm(18), 0
			spot := func() int { next++; return corners[spots[next-1]] }
			walls, ready, id := make([]int, 54), fields{}, 0
			nobody := i%25 == 0 // neither a city nor a ready knight
			strength, open, threat, tokens := make([]int, seats+1), make([][]int, seats+1), 0, 0
			for seat := 1; seat <= seats; seat++ {
				for range 1 + r.IntN(3) {
					v, level := spot(), 1+r.IntN(3)
					if nobody {
						level = 1
					}
					p.home(v, seat, level)
					if level > 1 {
						threat++
						walls[v] = seat * r.IntN(2)
					}
					if level == 2 {
						open[seat] = append(open[seat], v)
					}
				}
				for range r.IntN(3) {
					if next == len(spots) {
						break
					}
					id++
					rank := 1 + r.IntN(3)
					p.post(spot(), seat, id, rank)
					if r.IntN(4) > 0 && !nobody {
						ready[fmt.Sprint(id)] = true
						strength[seat] += rank
					}
				}
			}
			points := make([]int, seats+1)
			if r.IntN(3) == 0 {
				points[1+r.IntN(seats)] = 5 + r.IntN(2)
				tokens = total(points)
			}
			ship, online, event := 6, r.IntN(2) == 0, 3+r.IntN(4)
			if r.IntN(4) == 0 {
				ship = r.IntN(7)
			}
			g.lay(p, func(s fields) {
				onTurn(s, active)
				s["barbarians"], s["serial"], s["goal"], s["walls"] = ship, id, 30, walls
				s["progress"].(fields)["active"], s["progress"].(fields)["defence"] = ready, points
				if s["robberOnline"] = online; online {
					s["robber"] = 4
				}
			})
			g.roll(1, 2, event)
			moved := ship
			if event > 3 {
				moved = (ship + 1) % 7
			}
			if whole(g.state()["barbarians"]) != moved {
				t.Fatal(i, "ship", g.state()["barbarians"], moved)
			}
			if event == 3 || ship < 6 {
				if text(g.ready()) != text(ready) || g.phase() != "" || g.state()["robberOnline"] != online {
					t.Fatal(i, "a quiet roll changed something", g.ready(), g.phase())
				}
				continue
			}
			robber := 9 // the desert of this island
			if online {
				robber = 4
			}
			if whole(g.state()["robber"]) != robber || g.state()["robberOnline"] != true || len(g.ready()) != 0 {
				t.Fatal(i, "after the attack", g.state()["robber"], g.ready())
			}
			order := make([]int, seats)
			for k := range order {
				order[k] = (active-1+k)%seats + 1
			}
			if total(strength) >= threat {
				high, best := slices.Max(strength), []int{}
				for _, seat := range order {
					if strength[seat] == high {
						best = append(best, seat)
					}
				}
				switch {
				case len(best) > 1:
					for _, seat := range best {
						held := g.cardCount()
						if g.turn() != seat || g.phase() != "reward" || len(g.menu()) != 3 {
							t.Fatal(i, "prize of seat", seat, "asked", g.turn(), g.phase(), g.menu())
						}
						if g.must(fmt.Sprintf(`["progress-reward",%d]`, r.IntN(3))); g.cardCount() != held+1 {
							t.Fatal(i, "no card drawn")
						}
					}
					seen[fmt.Sprint("tie at zero ", high == 0)]++
				case tokens < 6:
					points[best[0]]++
					seen["point"]++
				default:
					seen["no token left"]++
				}
			} else {
				low := 99
				for seat, cities := range open {
					if len(cities) > 0 {
						low = min(low, strength[seat])
					}
				}
				for _, seat := range order {
					if len(open[seat]) == 0 || strength[seat] != low {
						continue
					}
					var want []string
					for _, v := range open[seat] {
						want = append(want, text([]any{"progress-pillage", v}))
					}
					if g.turn() != seat || g.phase() != "pillage" || !sameMoves(g.menu(), want) {
						t.Fatal(i, "pillage of seat", seat, "asked", g.turn(), g.menu(), want)
					}
					v := open[seat][r.IntN(len(open[seat]))]
					g.must(text([]any{"progress-pillage", v}))
					p.level[v], walls[v] = 1, 0
					seen["pillage"]++
				}
			}
			score := p.score(seats, 0)
			for seat := range score {
				score[seat] += points[seat] + len(g.revealed(seat))
			}
			if g.phase() != "" || g.turn() != active || text(g.state()["sites"]) != text(p.sites()) || !slices.Equal(wholes(g.state()["walls"]), walls) ||
				!slices.Equal(wholes(g.state()["progress"].(fields)["defence"]), points) || !slices.Equal(wholes(g.state()["score"]), score) {
				t.Fatal(i, "end", g.phase(), g.turn(), g.state()["progress"].(fields)["defence"], points, g.state()["score"], score)
			}
		}
	}
	if len(seen) != 5 {
		t.Fatal("cases never met", seen)
	}
}

func (g *rulebookGame) revealed(seat int) []any {
	list, _ := g.state()["revealed"].([]any)
	if seat == 0 || seat >= len(list) {
		return nil
	}
	return list[seat].([]any)
}

// cardCount adds the hidden and the open progress cards of all players.
func (g *rulebookGame) cardCount() int {
	n := total(wholes(g.state()["cards"]))
	for seat := 1; seat <= g.seats; seat++ {
		n += len(g.revealed(seat))
	}
	return n
}

// checklist: pillage.07 pillage.08 walls.07 levels.10 levels.11
func TestRulebookLostCity(t *testing.T) {
	table := openRulebook(t, true, 2, nil)
	a := table.atlas()
	ring := a.tiles[9]
	corners, p := a.apart(t, 12, ring[0], ring[1]), newLayout()
	for _, v := range corners[:5] {
		p.home(v, 1, 1)
	}
	lost, other := corners[5], corners[6]
	p.home(lost, 1, 2)
	p.home(other, 1, 2)
	p.home(corners[11], 2, 1)
	p.road(1, ring[0], ring[1])
	g := table.fork()
	g.lay(p, func(s fields) {
		give(s, 1, plenty...)
		s["barbarians"], s["goal"] = 6, 30
		s["walls"].([]any)[lost] = 1
	})
	g.roll(1, 2, 6)
	g.must(text([]any{"progress-pillage", lost}))
	if g.phase() != "" || whole(g.state()["score"].([]any)[1]) != 8 || whole(g.state()["walls"].([]any)[lost]) != 0 {
		t.Fatal("lost city", g.phase(), g.state()["score"], g.state()["walls"])
	}
	if got := g.menu("city", "settle"); !sameMoves(got, []string{text([]any{"city", lost})}) {
		t.Fatal("the city on its side comes first", got)
	}
	if got := g.menu("wall"); !sameMoves(got, []string{text([]any{"wall", other})}) {
		t.Fatal("walls", got)
	}
	g.must(`["city"`)
	if got := g.menu("city"); len(got) != 5 || g.hand(1)[stone] != 6 || g.hand(1)[grain] != 7 {
		t.Fatal("after standing it up", got, g.hand(1))
	}
	if got := g.menu("wall"); len(got) != 2 {
		t.Fatal("the wall did not come back to its owner", got)
	}
	// Without any city the levels stay and wait.
	q := newLayout()
	q.home(corners[0], 1, 2)
	q.home(corners[1], 2, 1)
	g = table.fork()
	g.lay(q, func(s fields) {
		give(s, 1, 0, 3, 0, 0, 2, 0, 5, 5, 5)
		s["barbarians"], s["levels"].([]any)[1] = 6, []int{1, 1, 1}
	})
	g.roll(1, 2, 6)
	g.must(`["progress-pillage"`)
	if got := g.menu("improve"); len(got) != 0 || text(g.state()["levels"].([]any)[1]) != "[1,1,1]" {
		t.Fatal("improved without a city", got, g.state()["levels"])
	}
	g.must(`["city"`)
	if got := g.menu("improve"); len(got) != 3 {
		t.Fatal("the new city does not bring the levels back", got)
	}
}
