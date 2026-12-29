package match

import (
	"encoding/json"
	"errors"
)

// maxStartBytes holds three decks and a dealt island with its nine ports.
const maxStartBytes = 512

// StartLive is the local player entry point. Run still accepts historical
// openings for callers replaying the exact committed artifacts.
func (s *Session) StartLive(data string) (string, error) {
	var args []json.RawMessage
	if len(data) > maxStartBytes || json.Unmarshal([]byte(data), &args) != nil {
		return "", errors.New("invalid local match opening")
	}
	if len(args) >= 4 {
		var mode, placement string
		if json.Unmarshal(args[0], &mode) != nil || json.Unmarshal(args[3], &placement) != nil {
			return "", errors.New("invalid local match opening")
		}
		if mode == "standard" && placement == "place" && s.robber {
			var profile string
			if len(args) != 7 || json.Unmarshal(args[6], &profile) != nil || profile != "robber" {
				return "", errors.New("placed Standard needs the robber profile")
			}
		}
		if mode == "expansion" && placement == "place" && (len(args) != 7 || !s.progress) {
			return "", errors.New("placed Guilds & Knights needs compatible progress rules")
		}
	}
	return s.Run("start", data)
}

// Check the freshly executed start before publishing its state. A saved game
// may have drawn and recycled cards, so this check runs only at a new opening.
func (s Session) matchesProgressOpening(data, committed string) bool {
	var args []json.RawMessage
	if json.Unmarshal([]byte(data), &args) != nil {
		return false
	}
	if len(args) != 7 {
		return true
	}

	var profile string
	if json.Unmarshal(args[6], &profile) == nil && profile == "robber" {
		var mode string
		return s.robber && json.Unmarshal(args[0], &mode) == nil && mode == "standard"
	}
	var orders [][]*int
	var state struct {
		Progress struct {
			Decks [][]*int `json:"decks"`
		} `json:"progress"`
	}
	if json.Unmarshal(args[6], &orders) != nil || len(orders) != len(s.progressDecks) ||
		json.Unmarshal([]byte(committed), &state) != nil || len(state.Progress.Decks) != len(s.progressDecks) {
		return false
	}
	for track, deck := range s.progressDecks {
		order, stack := orders[track], state.Progress.Decks[track]
		if len(order) != len(deck) || len(stack) != len(deck) {
			return false
		}
		used := make([]bool, len(deck))
		for p, index := range order {
			if index == nil || *index < 0 || *index >= len(deck) || used[*index] || stack[p] == nil || *stack[p] != deck[*index] {
				return false
			}
			used[*index] = true
		}
	}
	return true
}
