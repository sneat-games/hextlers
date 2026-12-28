package packs

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"go.starlark.net/starlark"
)

type cardCase struct {
	Name      string          `json:"name"`
	Card      string          `json:"card"`
	Phase     string          `json:"phase"`
	Command   json.RawMessage `json:"command"`
	Actor     int             `json:"actor"`
	Responder int             `json:"responder"`
	Targets   []int           `json:"targets"`
	Values    []cardCaseFact  `json:"values"`
	Want      json.RawMessage `json:"want"`
	WantReads *[]CardRead     `json:"wantReads"`
}

type cardCaseFact struct {
	CardRead
	Value json.RawMessage `json:"value"`
}

type CardConformance struct {
	Pack       string `json:"pack"`
	Revision   int    `json:"revision"`
	Cases      int    `json:"cases"`
	CardPhases int    `json:"cardPhases"`
}

// TestCards runs a trusted local author's policy against bounded fixture
// data. It evaluates Starlark only, with no external loader or host state.
// specscore:implements feature/progress-cards#req:card-read-scopes
func TestCards(dir, fixture string) (CardConformance, error) {
	pack, err := openAuthorPack(dir, true)
	if err != nil {
		return CardConformance{}, err
	}
	data, err := readCardFixture(fixture)
	if err != nil {
		return CardConformance{}, err
	}
	var cases []cardCase
	if err := jsonv2.Unmarshal(data, &cases, jsonv2.RejectUnknownMembers(true)); err != nil {
		return CardConformance{}, fmt.Errorf("card cases: %w", err)
	}
	if len(cases) == 0 || len(cases) > 1024 {
		return CardConformance{}, fmt.Errorf("expected 1–1024 card cases")
	}
	policy, err := compileCardPolicy(pack.Action.Name+".star", pack.source, pack.manifest)
	if err != nil {
		return CardConformance{}, err
	}
	phases, err := runCardCases(policy, cases)
	if err != nil {
		return CardConformance{}, err
	}
	return CardConformance{Pack: pack.ID, Revision: pack.Revision, Cases: len(cases), CardPhases: phases}, nil
}

func readCardFixture(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return readCardFile(root.FS().(fs.ReadLinkFS), filepath.Base(path))
}

type cardPhase struct{ card, phase string }

func runCardCases(policy *CardPolicy, cases []cardCase) (int, error) {
	names := map[string]bool{}
	observed := map[cardPhase]map[string]bool{}
	for _, c := range cases {
		if !actionName.MatchString(c.Name) || len(c.Name) > 64 || names[c.Name] {
			return 0, fmt.Errorf("invalid or duplicate case name %q", c.Name)
		}
		names[c.Name] = true
		phase := cardPhase{c.Card, c.Phase}
		if observed[phase] == nil {
			observed[phase] = map[string]bool{}
		}
		if err := verifyCardCase(policy, c, observed[phase]); err != nil {
			return 0, fmt.Errorf("case %s: %w", c.Name, err)
		}
	}
	for card, phases := range policy.requirements {
		for phase, needs := range phases {
			matched := observed[cardPhase{card, phase}]
			if matched == nil {
				return 0, fmt.Errorf("no test case for %s/%s", card, phase)
			}
			for _, need := range needs {
				if !matched[need] {
					return 0, fmt.Errorf("unused declared read %q in %s/%s", need, card, phase)
				}
			}
		}
	}
	return len(observed), nil
}

func verifyCardCase(policy *CardPolicy, c cardCase, observed map[string]bool) error {
	facts := make(map[CardRead]json.RawMessage, len(c.Values))
	for _, fact := range c.Values {
		if facts[fact.CardRead] != nil || len(fact.Value) == 0 {
			return fmt.Errorf("duplicate fact or missing value for %+v", fact.CardRead)
		}
		facts[fact.CardRead] = fact.Value
	}
	reads := []CardRead{}
	var missing CardRead
	audience := CardAudience{Actor: c.Actor, Responder: c.Responder, Targets: c.Targets}
	got, err := policy.Apply(c.Card, c.Phase, c.Command, audience, func(request CardRead) (json.RawMessage, error) {
		reads = append(reads, request)
		observed[request.Need] = true
		if value, ok := facts[request]; ok {
			return value, nil
		}
		missing = request
		return nil, fmt.Errorf("fixture is missing a fact")
	})
	if missing.Need != "" {
		return fmt.Errorf("fixture is missing a value for %+v", missing)
	}
	if err != nil {
		return err
	}
	if c.WantReads != nil && !slices.Equal(*c.WantReads, reads) {
		expected := *c.WantReads
		for i := 0; i < min(len(expected), len(reads)); i++ {
			if expected[i] != reads[i] {
				return fmt.Errorf("unexpected read sequence at read %d", i+1)
			}
		}
		return fmt.Errorf("unexpected read sequence length: observed %d, expected %d", len(reads), len(expected))
	}
	return compareCardResult(got, c.Want)
}

func compareCardResult(got, expected json.RawMessage) error {
	thread := cardThread("compare-card-result")
	want, err := decodeCardJSON(thread, expected)
	if err != nil {
		return fmt.Errorf("expected result: %w", err)
	}
	actual, err := decodeCardJSON(thread, got)
	if err != nil {
		return err
	}
	// Each enclosing JSON array or object consumes one level. Allow one
	// more at the leaf so valid fixtures can use the entire depth budget.
	equal, err := starlark.EqualDepth(actual, want, maxCardJSONDepth+1)
	if err != nil || !equal {
		return fmt.Errorf("unexpected card result")
	}
	return nil
}
