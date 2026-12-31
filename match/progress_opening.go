package match

import (
	"encoding/json"
	"errors"
	"reflect"
)

// maxStartBytes holds three decks, a dealt island with its nine ports and the
// start options.
const maxStartBytes = 1024

// StartLive is the local player entry point. Run still accepts historical
// openings for callers replaying the exact committed artifacts.
func (s *Session) StartLive(data string) (string, error) {
	var args []json.RawMessage
	if len(data) > maxStartBytes || json.Unmarshal([]byte(data), &args) != nil {
		return "", errors.New("invalid local match opening")
	}
	// The optional eighth argument holds the start options.
	complete := len(args) == 7 || len(args) == 8
	if len(args) >= 4 {
		var mode, placement string
		if json.Unmarshal(args[0], &mode) != nil || json.Unmarshal(args[3], &placement) != nil {
			return "", errors.New("invalid local match opening")
		}
		if mode == "standard" && placement == "place" && s.robber {
			var profile string
			if !complete || ((json.Unmarshal(args[6], &profile) != nil || profile != "robber") && (!s.development || !developmentProfile(args[6]))) {
				return "", errors.New("placed Standard needs the robber profile")
			}
		}
		if mode == "expansion" && placement == "place" && (!complete || !s.progress) {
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
	if len(args) < 7 {
		return true
	}
	if len(args) == 8 && !matchesOptions(args[7], committed) {
		return false
	}

	var profile string
	if json.Unmarshal(args[6], &profile) == nil && profile == "robber" {
		var mode string
		return s.robber && json.Unmarshal(args[0], &mode) == nil && mode == "standard"
	}
	if developmentProfile(args[6]) {
		return s.development && matchesDevelopmentOpening(args[0], args[6], committed)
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

// The state repeats these options, so that every view of a game can name its rules.
func matchesOptions(raw json.RawMessage, committed string) bool {
	var option, state struct {
		StartingCards string
		Classic       bool
		BonusCards    bool
		First         int
		IronPort      *int
	}
	var turn struct{ P int }
	return json.Unmarshal(raw, &option) == nil && json.Unmarshal([]byte(committed), &state) == nil &&
		json.Unmarshal([]byte(committed), &turn) == nil && option.StartingCards != "" && reflect.DeepEqual(option, state) &&
		turn.P == max(1, option.First)
}

func developmentProfile(raw json.RawMessage) bool {
	var profile map[string]json.RawMessage
	return json.Unmarshal(raw, &profile) == nil && len(profile) == 1 && profile["development"] != nil
}

// The Standard provider draws from the front. Validate the actual opening stack
// against the host's committed order before publishing the new state.
func matchesDevelopmentOpening(mode, raw json.RawMessage, committed string) bool {
	var order struct{ Development []*int }
	var state struct{ Development struct{ Pile []string } }
	var game string
	const size = 25
	if json.Unmarshal(mode, &game) != nil || game != "standard" ||
		json.Unmarshal(raw, &order) != nil || len(order.Development) != size ||
		json.Unmarshal([]byte(committed), &state) != nil || len(state.Development.Pile) != size {
		return false
	}
	var used [size]bool
	for i, index := range order.Development {
		if index == nil || *index < 0 || *index >= size || used[*index] {
			return false
		}
		used[*index] = true
		want := "patrol"
		switch {
		case *index >= 19:
			want = [...]string{"roadworks", "harvest", "levy"}[(*index-19)%3]
		case *index >= 14:
			want = "charter"
		}
		if state.Development.Pile[i] != want {
			return false
		}
	}
	return true
}
