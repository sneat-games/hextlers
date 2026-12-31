package match

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// Whole games of the Scouts. After every move the second description counts
// points, roads, pieces and cards again, so rules of all parts meet here.
//
// checklist: score.03 score.04 score.05 score.08 score.09 score.11 route.05 route.06 route.08 route.09 army.03 army.04
// checklist: metro.07 metro.09 merchant.04 defence.06 progress.04 board.15 board.16 board.17 board.18 board.19 recruit.06
func TestRulebookGames(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, cities := range []bool{false, true} {
		mode, goal := "standard", 10
		if cities {
			mode, goal = "expansion", 13
		}
		for seats := 2; seats <= 4; seats++ {
			for seed := range rounds(t, 1) {
				table, err := OpenTableWith(sel, mode, seats, goal, [32]byte{byte(seed), byte(seed >> 8), byte(seats), 41}, TableOptions{Classic: true})
				if err != nil {
					t.Fatal(err)
				}
				name := fmt.Sprint(modeName(cities), " seats ", seats, " game ", seed)
				referee := &rulebookGame{TB: t, session: &table.session, cities: cities, seats: seats}
				a, holder := referee.atlas(), 0
				for step := 0; table.pos.Won == 0; step++ {
					if step > 9000 {
						t.Fatal(name, "never ends", table.pos.Score)
					}
					menu := table.View(table.pos.P).Menu
					if _, move := scoutTableAction(t, table, step); len(move) > 0 {
						var index int
						if n, _ := fmt.Sscan(move, &index); n == 1 && index < len(menu) {
							var entry []any
							if json.Unmarshal(menu[index], &entry) == nil {
								seen[fmt.Sprint(modeName(cities), " ", entry[0])]++
							}
						} else {
							seen["other "+strings.SplitN(move, ",", 2)[0]]++
						}
					}
					referee.read = nil
					holder = referee.recount(fmt.Sprint(name, " move ", step), a, holder, goal, seen)
				}
				seen[fmt.Sprint(modeName(cities), " won")]++
				seen[fmt.Sprint(modeName(cities), seats, " turns")] += table.pos.Turn
			}
		}
	}
	t.Log(seen)
}

func (g *rulebookGame) recount(at string, a atlas, holder, goal int, seen map[string]int) int {
	g.Helper()
	s, p := g.state(), newLayout()
	homes, ranks := map[[2]int]int{}, map[[2]int]int{}
	lost := wholes(s["lostCities"])
	for v, raw := range s["sites"].([]any) {
		site := raw.([]any)
		seat, level := whole(site[0]), whole(site[1])
		p.owner[v], p.level[v] = seat, level
		kind := min(level, 2)
		if slices.Contains(lost, v) {
			kind = 2
			seen["city on its side"]++
		}
		homes[[2]int{seat, kind}]++
		for _, raw := range site[2].([]any) {
			unit := wholes(raw)
			p.knights[v] = piece{unit[0], unit[1]}
			ranks[[2]int{seat, unit[1]}]++
		}
		if len(site[2].([]any)) > 1 || level > 0 && len(site[2].([]any)) > 0 {
			g.Fatal(at, "a knight shares corner", v)
		}
		for _, w := range a.beside[v] {
			if w < v && level > 0 && p.level[w] > 0 {
				g.Fatal(at, "homes too close", v, w)
			}
		}
	}
	roads := map[int]int{}
	for _, raw := range s["roads"].([]any) {
		road := wholes(raw)
		p.road(road[2], road[0], road[1])
		roads[road[2]]++
	}
	won := whole(s["won"])
	progress, _ := s["progress"].(fields)
	development, _ := s["development"].(fields)
	for seat := 1; seat <= g.seats; seat++ {
		if homes[[2]int{seat, 1}] > 5 || homes[[2]int{seat, 2}] > 4 || roads[seat] > 15 || wholes(s["stock"])[seat] != 15-roads[seat] {
			g.Fatal(at, "pieces of seat", seat, homes, roads, s["stock"])
		}
		for rank := 1; rank <= 3; rank++ {
			if ranks[[2]int{seat, rank}] > 2 {
				g.Fatal(at, "knights of seat", seat, ranks)
			}
		}
	}
	for kind := range cardKinds {
		held := 0
		for seat := 1; seat <= g.seats; seat++ {
			if g.hand(seat)[kind] < 0 {
				g.Fatal(at, "less than no cards", g.hand(seat))
			}
			held += g.hand(seat)[kind]
		}
		if held > packSize(kind) || kind == iron && held > 0 {
			g.Fatal(at, "cards of kind", kind, held)
		}
	}
	if g.phase() == "retreat" {
		return holder // the displaced knight stands nowhere until its owner moves it
	}
	next := holder
	if whole(s["opening"]) == 0 {
		next = awarded(p.lengths(a, g.seats), holder, 5)
		if next != whole(s["route"].(fields)["holder"]) {
			g.Fatal(at, "route", p.lengths(a, g.seats), "before", holder, "want", next, s["route"])
		}
		if next != holder {
			seen["route moved"]++
		}
	}
	score, hidden := p.score(g.seats, next), make([]int, g.seats+1)
	if g.cities {
		for seat := 1; seat <= g.seats; seat++ {
			score[seat] += wholes(progress["defence"])[seat] + len(g.revealed(seat))
		}
		if seat := whole(s["merchantSeat"]); seat > 0 {
			score[seat]++
			seen["merchant"]++
		}
		if total(wholes(progress["defence"])) > 6 {
			g.Fatal(at, "defence points", progress["defence"])
		}
	} else {
		if seat := whole(development["leader"]); seat > 0 {
			score[seat] += 2
			seen["army"]++
			// The tile moves when the robber of the patrol card is placed.
			if army := wholes(development["army"]); army[seat] < 3 || g.phase() == "" && army[seat] != slices.Max(army) {
				g.Fatal(at, "army", army, seat)
			}
		}
		for seat, cards := range development["hands"].([]any) {
			for _, card := range cards.([]any) {
				if card == "charter" {
					hidden[seat]++
				}
			}
		}
	}
	onTurn := whole(s["p"])
	if actor := whole(s["progressActor"]); actor > 0 {
		onTurn = actor
	}
	if won > 0 {
		for seat := range score {
			score[seat] += hidden[seat]
		}
		if won != onTurn || score[won] < goal {
			g.Fatal(at, "won", won, "on turn", onTurn, score)
		}
	} else if whole(s["opening"]) == 0 && g.phase() == "" && whole(s["discard"]) == 0 && score[onTurn]+hidden[onTurn] >= goal {
		g.Fatal(at, "seat", onTurn, "has the goal and plays on", score, hidden)
	}
	if !slices.Equal(wholes(s["score"]), score) {
		g.Fatal(at, "points", s["score"], "want", score, "route", next, "hidden", hidden)
	}
	return next
}
