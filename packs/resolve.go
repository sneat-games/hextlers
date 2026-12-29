// Package packs composes a closed catalogue of trusted gameplay packs. The
// resolver consumes metadata only. No interpreter runs during composition.
package packs

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// specscore:implements feature/rule-composition#req:contract
type manifest struct {
	ID            string    `json:"id"`
	Revision      int       `json:"revision"`
	Provides      []string  `json:"provides"`
	Requires      []string  `json:"requires"`
	Rule          string    `json:"rule"`
	Override      string    `json:"override"`
	Action        *contract `json:"action"`
	Proofs        []string  `json:"proofs"`
	Successes     int       `json:"successes"`
	ProgressCards cardList  `json:"progressCards,omitempty"`
	// Records labels what the game records for a house rule at each moment.
	Records map[string]Label `json:"records,omitempty"`
}

type contract struct {
	Name   string     `json:"name"`
	Inputs [][]string `json:"inputs"`
	Accept string     `json:"accept"`
	Event  string     `json:"event"`
	Metric string     `json:"metric"`
	Reject []string   `json:"reject"`
}

var (
	word         = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)
	actionName   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	capabilityID = regexp.MustCompile(`^[a-z][a-z0-9.-]*@[1-9][0-9]*$`)
	requirement  = regexp.MustCompile(`^[a-z][a-z0-9-]*#req:[a-z][a-z0-9-]*$`)
	proofName    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)
)

func distinct(values []string, pattern *regexp.Regexp) bool {
	seen := map[string]bool{}
	for _, v := range values {
		if seen[v] || !pattern.MatchString(v) {
			return false
		}
		seen[v] = true
	}
	return true
}

func (m manifest) valid() bool {
	if !actionName.MatchString(m.ID) || m.Revision < 1 || !distinct(m.Provides, capabilityID) || !distinct(m.Requires, capabilityID) || !m.validRecords() {
		return false
	}
	a := m.Action
	if a == nil {
		return m.Rule == "" && m.Override == "" && len(m.Provides) > 0 && len(m.Proofs) == 0 && m.Successes == 0 && len(m.ProgressCards) == 0
	}
	if !requirement.MatchString(m.Rule) || !actionName.MatchString(a.Name) || a.Name == "compose" || a.Name == "discover" || a.Name == "validate" || a.Name == "all" || a.Name == "lint-cards" || a.Name == "test-cards" ||
		!word.MatchString(a.Event) || !word.MatchString(a.Metric) || len(a.Inputs) == 0 ||
		!distinct(append([]string{"spent", a.Accept}, a.Reject...), word) ||
		len(m.Proofs) == 0 || !distinct(m.Proofs, proofName) || m.Successes < 1 {
		return false
	}
	for _, domain := range a.Inputs {
		if len(domain) == 0 || !distinct(domain, word) {
			return false
		}
	}
	return true
}

type provider struct{ pack, capability string }

// specscore:implements feature/rule-composition#req:resolve
func resolve(ms []manifest) ([]manifest, error) {
	ms = slices.Clone(ms)
	slices.SortFunc(ms, func(a, b manifest) int { return cmp.Compare(a.ID, b.ID) })
	providers := map[string]provider{}
	rules := map[string]manifest{}
	byID := map[string]manifest{}
	for _, m := range ms {
		if !m.valid() {
			return nil, fmt.Errorf("invalid manifest %q", m.ID)
		}
		if _, ok := byID[m.ID]; ok {
			return nil, fmt.Errorf("duplicate pack %s", m.ID)
		}
		byID[m.ID] = m
		if m.Rule != "" {
			if _, ok := rules[m.Rule]; ok {
				return nil, fmt.Errorf("duplicate rule %s", m.Rule)
			}
			rules[m.Rule] = m
		}
		for _, cap := range m.Provides {
			name, _, _ := strings.Cut(cap, "@")
			if _, ok := providers[name]; ok {
				return nil, fmt.Errorf("ambiguous capability %s", name)
			}
			providers[name] = provider{m.ID, cap}
		}
	}
	deps := map[string]map[string]bool{}
	originals := map[string]string{}
	replacements := map[string]string{}
	for _, m := range ms {
		deps[m.ID] = map[string]bool{}
		for _, cap := range m.Requires {
			name, _, _ := strings.Cut(cap, "@")
			p, ok := providers[name]
			if !ok {
				return nil, fmt.Errorf("%s: missing capability %s", m.ID, cap)
			}
			if p.capability != cap {
				return nil, fmt.Errorf("%s: incompatible capability %s, need %s", m.ID, p.capability, cap)
			}
			deps[m.ID][p.pack] = true
		}
		if m.Action == nil {
			continue
		}
		if m.Override == "" {
			name := m.Action.Name
			if originals[name] != "" {
				return nil, fmt.Errorf("implicit collision on %s", name)
			}
			originals[name] = m.ID
			continue
		}
		base, ok := rules[m.Override]
		if !ok || base.Override != "" {
			return nil, fmt.Errorf("%s: missing or chained override target %s", m.ID, m.Override)
		}
		if !reflect.DeepEqual(base.Action, m.Action) {
			return nil, fmt.Errorf("incompatible override %s", m.ID)
		}
		if replacements[m.Override] != "" {
			return nil, fmt.Errorf("competing overrides for %s", m.Override)
		}
		replacements[m.Override] = m.ID
		deps[m.ID][base.ID] = true
	}
	// Reconsider the sorted remaining set after each removal. A newly ready
	// dependency can sort before a previously ready, independent pack.
	ordered := make([]manifest, 0, len(ms))
	for len(deps) > 0 {
		ready := ""
		for candidate, needs := range deps {
			if len(needs) == 0 && (ready == "" || candidate < ready) {
				ready = candidate
			}
		}
		if ready == "" {
			return nil, fmt.Errorf("dependency cycle in %v", slices.Sorted(maps.Keys(deps)))
		}
		ordered = append(ordered, byID[ready])
		delete(deps, ready)
		for _, needs := range deps {
			delete(needs, ready)
		}
	}
	return ordered, nil
}
