package packs

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// houseRules is the capability of a match host that asks house rules.
const houseRules = "match.house-rules@1"

// moments are the questions that Standard asks a house rule.
var moments = []string{"ports"}

// Label names, in the author's words, what the game records at a moment. It is
// text from a pack, so escape it wherever it is shown.
type Label struct {
	Event string `json:"event"`
	Stat  string `json:"stat"`
}

// HouseRule is a selected policy that answers the questions of Standard. It
// receives a few named facts, never the match.
type HouseRule struct {
	ID, Source string
	Records    map[string]Label
}

func (m manifest) house() bool { return slices.Contains(m.Requires, houseRules) }

// Every question a house rule answers needs labels, and no other pack has any.
func (m manifest) validRecords() bool {
	if m.house() != (len(m.Records) > 0) {
		return false
	}
	for moment, label := range m.Records {
		if !slices.Contains(moments, moment) || !plainLine(label.Event) || !plainLine(label.Stat) {
			return false
		}
	}
	return true
}

func plainLine(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 40 && strings.Join(strings.Fields(s), " ") == s &&
		!strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// HouseRules lists the selected house rules by the name of their action.
func (s Selection) HouseRules() []HouseRule {
	var out []HouseRule
	for _, name := range s.names() {
		if b := s.active[name]; b.house() {
			out = append(out, HouseRule{b.ID, b.source, maps.Clone(b.Records)})
		}
	}
	return out
}
