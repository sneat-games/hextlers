package match

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// Whole classic games of the Scout with every pack and start option. After each
// decision the limits that the parts of the classic rules share must hold.
// specscore:verifies feature/local-match#ac:classic
func TestClassicWholeGames(t *testing.T) {
	const guilds = "standard,cities-and-knights"
	for _, tc := range []struct {
		mode, packs string
		goal        int
		options     TableOptions
	}{
		{"standard", guilds, 10, TableOptions{}},
		{"standard", guilds, 10, TableOptions{Island: IntroductoryHomes, BonusCards: true}},
		{"standard", guilds + ",conquestor,farm,iron-world", 10, TableOptions{BonusCards: true}},
		{"expansion", guilds, 13, TableOptions{}},
		{"expansion", guilds, 13, TableOptions{BonusCards: true, StartingCards: EachResource}},
		{"expansion", guilds, 13, TableOptions{Island: IntroductoryIsland}},
		{"expansion", guilds + ",conquestor", 13, TableOptions{}},
		{"expansion", guilds + ",conquestor,farm,iron-world,storm-ports", 13, TableOptions{BonusCards: true}},
	} {
		sel, err := packs.Compose(tc.packs)
		if err != nil {
			t.Fatal(err)
		}
		tc.options.Classic = true
		for seats := 2; seats <= 4; seats++ {
			t.Run(fmt.Sprint(tc.mode, tc.packs[len(guilds):], tc.options.Island, tc.options.BonusCards, seats), func(t *testing.T) {
				for seed := range byte(classicGames) {
					table, err := OpenTableWith(sel, tc.mode, seats, tc.goal, [32]byte{seed, byte(seats), 77}, tc.options)
					if err != nil {
						t.Fatal(err)
					}
					for i := 1; table.pos.Won == 0; i++ {
						if i > 8000 {
							t.Fatal("stuck game", seed, table.pos.Score)
						}
						scoutTableAction(t, table, i)
						checkClassicLimits(t, table, i)
					}
				}
			})
		}
	}
}

const classicGames = 1

func checkClassicLimits(t *testing.T, table *Table, action int) {
	t.Helper()
	var s struct {
		Bank, Goods, Tiles [][]int
		Sites              []json.RawMessage
		LostCities, Score  []int
		Metropolises       []int
		Progress           struct{ Defence []int }
		Won                int
		ProgressActor      int
		P                  int
	}
	if err := json.Unmarshal([]byte(table.session.CommittedState()), &s); err != nil {
		t.Fatal(err)
	}
	for kind := range 6 {
		total := 0
		for _, hand := range s.Bank[1:] {
			total += hand[kind]
		}
		if total > 19 {
			t.Fatal("more than 19 cards of a kind", action, kind, total)
		}
	}
	for kind := range 3 {
		total := 0
		for _, hand := range s.Goods {
			if len(hand) > 0 {
				total += hand[kind]
			}
		}
		if total > 12 {
			t.Fatal("more than 12 commodities of a kind", action, kind, total)
		}
	}
	lost := map[int]bool{}
	for _, v := range s.LostCities {
		lost[v] = true
	}
	settlements, cities := map[int]int{}, map[int]int{}
	level := map[int]int{}
	for v, raw := range s.Sites {
		var site []json.RawMessage
		var seat, home int
		_ = json.Unmarshal(raw, &site)
		_ = json.Unmarshal(site[0], &seat)
		_ = json.Unmarshal(site[1], &home)
		level[v] = home
		if home >= 2 || lost[v] {
			cities[seat]++
		} else if home == 1 {
			settlements[seat]++
		}
		if lost[v] && home != 1 {
			t.Fatal("a lost city is not a settlement", action, v)
		}
	}
	for seat := range s.Score {
		if settlements[seat] > 5 || cities[seat] > 4 {
			t.Fatal("too many pieces", action, seat, settlements, cities)
		}
	}
	standing := 0
	for _, v := range s.Metropolises {
		if v >= 0 {
			standing++
			if level[v] != 3 {
				t.Fatal("a metropolis without its city", action, v)
			}
		}
	}
	for _, home := range level {
		if home == 3 {
			standing--
		}
	}
	if standing != 0 {
		t.Fatal("metropolises differ from the board", action, s.Metropolises)
	}
	points := 0
	for _, n := range s.Progress.Defence {
		points += n
	}
	if points > 6 {
		t.Fatal("more than six defence points", action, points)
	}
	if s.Won > 0 && s.Won <= len(s.Score)-1 && s.Score[s.Won] == 0 {
		t.Fatal("an eliminated seat won", action, s.Won)
	}
}
