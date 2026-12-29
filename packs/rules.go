package packs

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// houseRules is the capability of a match host that asks house rules.
const houseRules = "match.house-rules@1"

// moments are the questions that Standard asks a house rule.
var moments = []string{"ports"}

// matchHooks names the packs that the match gives its whole state, by action.
var matchHooks = map[string]string{"develop": "cities-and-knights", "standard": "standard", "attack": "conquestor", "farm": "farm", "iron": "iron-world"}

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

// A house rule must not take the name or the place of a pack that receives the
// match, or it would receive the match too. Every question it answers needs
// labels, and no other pack has any.
// specscore:implements feature/house-rules#req:isolation
func (m manifest) validRecords() bool {
	if m.house() != (len(m.Records) > 0) {
		return false
	}
	if m.house() {
		if m.Action == nil || m.Override != "" || len(m.ProgressCards) > 0 || matchHooks[m.Action.Name] != "" {
			return false
		}
		for _, id := range matchHooks {
			if m.ID == id {
				return false
			}
		}
	}
	for moment, label := range m.Records {
		if !slices.Contains(moments, moment) || !plainLine(label.Event, 40) || !plainLine(label.Stat, 40) {
			return false
		}
	}
	return true
}

func plainLine(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.Join(strings.Fields(s), " ") == s &&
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

// Hooks compiles the rule by itself, without files, network, clock, loader or
// host values, and returns the function for each question it answers. The game
// and the Lean check both use it, so a rule cannot pass one and fail the other.
// specscore:implements feature/house-rules#req:load
func (r HouseRule) Hooks(maxSteps uint64) (*starlark.Thread, map[string]*starlark.Function, error) {
	thread := &starlark.Thread{Name: r.ID, Print: func(t *starlark.Thread, _ string) { t.Cancel("no console") }}
	thread.SetMaxExecutionSteps(maxSteps)
	program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, r.ID, r.Source, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", r.ID, err)
	}
	hooks := map[string]*starlark.Function{}
	for moment := range r.Records {
		fn, ok := program[moment].(*starlark.Function)
		if !ok || fn.NumParams() != 1 || fn.NumKwonlyParams() != 0 || fn.HasVarargs() || fn.HasKwargs() {
			return nil, nil, fmt.Errorf("%s: its manifest records %q, so define %s(facts)", r.ID, moment, moment)
		}
		hooks[moment] = fn
	}
	return thread, hooks, nil
}

// checkAnswers compares what a house rule tells the game with its model, for
// every roll. The action rows alone would not notice a broken answer.
// specscore:implements feature/house-rules#req:answers
func (b binding) checkAnswers(expected map[string]string) (int, error) {
	if !b.house() {
		return 0, nil
	}
	thread, hooks, err := HouseRule{b.ID, b.source, b.Records}.Hooks(100000)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, moment := range slices.Sorted(maps.Keys(hooks)) {
		for _, roll := range []int{0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12} {
			facts := starlark.NewDict(1)
			_ = facts.SetKey(starlark.String("roll"), starlark.MakeInt(roll))
			answer, err := starlark.Call(thread, hooks[moment], starlark.Tuple{facts}, nil)
			if err != nil {
				return 0, err
			}
			got := "open"
			if answer != starlark.None {
				reason, _ := starlark.AsString(answer)
				if !plainLine(reason, 60) {
					return 0, fmt.Errorf("invalid %s answer %s", moment, answer)
				}
				got = "closed " + reason
			}
			key := fmt.Sprintf("ask %s %d", moment, roll)
			if got != expected[key] {
				return 0, fmt.Errorf("%s: model %q, rule %q", key, expected[key], got)
			}
			delete(expected, key)
			count++
		}
	}
	return count, nil
}
