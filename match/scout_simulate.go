package match

import (
	"fmt"

	"github.com/sneat-games/hextlers/packs"
)

// ScoutSimulation reports an untimed bot game. A zero winner means the
// decision limit was reached.
type ScoutSimulation struct {
	Winner, Decisions, PeerOffers int
	Score                         []int
}

func SimulateScouts(mode string, seats, goal, limit int, seed [32]byte) (ScoutSimulation, error) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	return simulateScouts(selection, mode, seats, goal, limit, seed)
}

func simulateScouts(selection packs.Selection, mode string, seats, goal, limit int, seed [32]byte) (ScoutSimulation, error) {
	g, err := OpenTable(selection, mode, seats, goal, seed)
	if err != nil {
		return ScoutSimulation{}, err
	}
	return g.Simulate(limit, true)
}

// Simulate runs the table's bot immediately, applying at most limit
// decisions. Peer trading visits unanswered invitees before the active seat.
func (g *Table) Simulate(limit int, peerTrades bool) (ScoutSimulation, error) {
	var result ScoutSimulation
	for result.Decisions < limit && g.pos.Won == 0 {
		var err error
		if peerTrades {
			seat := g.Awaiting(1)
			if seat == 0 {
				seat = g.pos.P
			}
			err = g.ScoutTrade(seat)
		} else {
			err = g.Scout()
		}
		if err != nil {
			return ScoutSimulation{}, fmt.Errorf("decision %d: %w", result.Decisions+1, err)
		}
		if offer := g.pos.Market.Offer; offer != nil && len(offer.Replies) == 0 {
			result.PeerOffers++
		}
		result.Decisions++
	}
	result.Score, result.Winner = g.pos.Score, g.pos.Won
	return result, nil
}
