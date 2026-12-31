package match

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// rivalScouts plays one table on which every seat has its own strategy. All
// of them see the same committed state through the same adapter.
type rivalScouts struct {
	table *Table
	seats []Session
}

func openRivalScouts(selection packs.Selection, mode string, goal int, seed [32]byte, options TableOptions, strategies []string) (*rivalScouts, error) {
	table, err := OpenTableWith(selection, mode, len(strategies), goal, seed, options)
	if err != nil {
		return nil, err
	}
	r := &rivalScouts{table: table, seats: []Session{{}}}
	bound := map[string]*Session{}
	for _, strategy := range strategies {
		if bound[strategy] == nil {
			if bound[strategy], err = bind(selection, strategy, bridge); err != nil {
				return nil, err
			}
		}
		r.seats = append(r.seats, *bound[strategy])
	}
	return r, nil
}

// step lets the seat that has to act use its own strategy.
func (r *rivalScouts) step() error {
	t := r.table
	seat := t.Awaiting(1)
	if seat == 0 {
		seat = t.pos.P
	}
	t.session.runner, t.session.income = r.seats[seat].runner, incomeCache{}
	return t.ScoutTrade(seat)
}

type rivalResult struct {
	winner, first, turns, decisions int
	score                           []int
}

func (r *rivalScouts) play(limit int) (rivalResult, error) {
	first := r.table.pos.P
	n := 0
	for ; n < limit && r.table.pos.Won == 0; n++ {
		if err := r.step(); err != nil {
			return rivalResult{}, fmt.Errorf("decision %d: %w", n+1, err)
		}
	}
	p := r.table.pos
	return rivalResult{p.Won, first, p.Turn, n, p.Score}, nil
}

// A table of rivals with one strategy plays exactly the game of a normal table.
func TestRivalScoutsReplayTheTable(t *testing.T) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	for _, mode := range []string{"standard", "expansion"} {
		seed := [32]byte{7}
		rivals, err := openRivalScouts(selection, mode, 6, seed, TableOptions{Classic: true}, []string{bot, bot, bot})
		if err != nil {
			t.Fatal(err)
		}
		got, err := rivals.play(400)
		if err != nil {
			t.Fatal(err)
		}
		table, err := OpenTableWith(selection, mode, 3, 6, seed, TableOptions{Classic: true})
		if err != nil {
			t.Fatal(err)
		}
		want, err := table.Simulate(400, true)
		if err != nil || want.Decisions != got.decisions || table.session.CommittedState() != rivals.table.session.CommittedState() {
			t.Fatal(mode, got, want, err)
		}
	}
}

// TestScoutRivals measures Scout against another strategy file. Each seed is
// played twice with the seats exchanged:
//
//	HEXTLERS_RIVAL=old.star HEXTLERS_GAMES=200 go test ./match -run '^TestScoutRivals$' -v
//
// HEXTLERS_RELEASED=1 plays without the classic rules, HEXTLERS_BONUS=1 with
// the free cards that a host can switch on. HEXTLERS_PACKS selects other packs.
func TestScoutRivals(t *testing.T) {
	path := os.Getenv("HEXTLERS_RIVAL")
	if path == "" {
		t.Skip("set HEXTLERS_RIVAL to a strategy file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	games, limit := 200, 8000
	if n, err := strconv.Atoi(os.Getenv("HEXTLERS_GAMES")); err == nil {
		games = n
	}
	options := TableOptions{Classic: os.Getenv("HEXTLERS_RELEASED") == "", BonusCards: os.Getenv("HEXTLERS_BONUS") != ""}
	selection, err := packs.Compose(cmp.Or(os.Getenv("HEXTLERS_PACKS"), "standard,cities-and-knights"))
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []struct {
		mode string
		goal int
	}{{"standard", 10}, {"expansion", 13}} {
		for seats := 2; seats <= 4; seats++ {
			t.Run(fmt.Sprint(profile.mode, seats), func(t *testing.T) {
				t.Parallel()
				wins, unfinished, turns, decisions, scores, rivalScores := 0, 0, 0, 0, 0, 0
				expected, seatWins, orderWins := 0.0, make([]int, seats+1), make([]int, seats)
				for game := range games {
					var seed [32]byte
					binary.LittleEndian.PutUint64(seed[:], uint64(game/2+1))
					strategies, ours := make([]string, seats), 0
					for i := range strategies {
						strategies[i] = string(data)
						if (i+game/2+game)%2 == 0 {
							strategies[i] = bot
							ours++
						}
					}
					rivals, err := openRivalScouts(selection, profile.mode, profile.goal, seed, options, strategies)
					if err != nil {
						t.Fatal(err)
					}
					result, err := rivals.play(limit)
					if err != nil {
						t.Fatalf("game %d: %v", game, err)
					}
					if os.Getenv("HEXTLERS_TRACE") != "" {
						t.Log("trace", game, result)
					}
					for i, strategy := range strategies {
						if strategy == bot {
							scores += result.score[i+1] * (seats - ours)
						} else {
							rivalScores += result.score[i+1] * ours
						}
					}
					turns += result.turns
					decisions += result.decisions
					if result.winner == 0 {
						unfinished++
						continue
					}
					expected += float64(ours) / float64(seats)
					seatWins[result.winner]++
					orderWins[(result.winner-result.first+seats)%seats]++
					if strategies[result.winner-1] == bot {
						wins++
					}
				}
				t.Logf(profile.mode+strconv.Itoa(seats)+" games=%d unfinished=%d wins=%d expected=%.1f rounds=%.1f decisions=%.0f byseat=%v byorder=%v points=%d:%d",
					games, unfinished, wins, expected, float64(turns)/float64(games*seats), float64(decisions)/float64(games), seatWins[1:], orderWins, scores, rivalScores)
			})
		}
	}
}
