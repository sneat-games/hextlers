package packs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

const scopedInquiry = `
CARD_REQUIREMENTS = {
    "inquiry": {
        "select": ["public:seats", "public:inquiry.visibility"],
        "take": ["actor:progress-hand", "target:progress-hand", "responder:commodities", "server:progress-choice"],
        "pass": [],
    },
}

def card_effect(card, phase, command, read):
    if phase == "pass":
        return False
    if phase == "select":
        seats = read("public:seats")
        return [s for s in seats if s != command and read("public:inquiry.visibility")]
    actor = read("actor:progress-hand")
    target = read("target:progress-hand", command)
    response = read("responder:commodities")
    choice = read("server:progress-choice")
    return [actor, target, response, choice]
`

var inquiryManifest = manifest{ID: "inquiry", ProgressCards: cardList{{ID: "inquiry"}}}

// specscore:verifies feature/progress-cards#ac:card-read-scopes
func TestCardReadPolicy(t *testing.T) {
	policy, err := compileCardPolicy("inquiry.star", scopedInquiry, inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[CardRead]json.RawMessage{
		{"public:seats", 0}:              json.RawMessage(`[1,2,3]`),
		{"public:inquiry.visibility", 0}: json.RawMessage(`true`),
		{"actor:progress-hand", 1}:       json.RawMessage(`["blue"]`),
		{"target:progress-hand", 2}:      json.RawMessage(`["green"]`),
		{"target:progress-hand", 3}:      json.RawMessage(`["decoy-private"]`),
		{"responder:commodities", 2}:     json.RawMessage(`[2,0,1]`),
		{"server:progress-choice", 0}:    json.RawMessage(`false`),
	}
	for _, tc := range []struct {
		phase, command, want string
		audience             CardAudience
		reads                []CardRead
	}{
		{"select", "1", `[2,3]`, CardAudience{Actor: 1}, []CardRead{{"public:seats", 0}, {"public:inquiry.visibility", 0}}},
		{"take", "2", `[["blue"],["green"],[2,0,1],false]`, CardAudience{Actor: 1, Responder: 2, Targets: []int{2}}, []CardRead{{"actor:progress-hand", 1}, {"target:progress-hand", 2}, {"responder:commodities", 2}, {"server:progress-choice", 0}}},
		{"pass", "null", "false", CardAudience{Actor: 1}, nil},
	} {
		var calls []CardRead
		got, err := policy.Apply("inquiry", tc.phase, json.RawMessage(tc.command), tc.audience, func(r CardRead) (json.RawMessage, error) {
			calls = append(calls, r)
			return facts[r], nil
		})
		if err != nil || string(got) != tc.want || !slices.Equal(calls, tc.reads) {
			t.Fatal(tc.phase, string(got), err, calls)
		}
	}
	var calls []CardRead
	got, err := policy.Apply("inquiry", "take", json.RawMessage("3"), CardAudience{Actor: 1, Responder: 2, Targets: []int{2}}, func(r CardRead) (json.RawMessage, error) {
		calls = append(calls, r)
		return facts[r], nil
	})
	if got != nil || err == nil || !strings.Contains(err.Error(), "unauthorized target") || !slices.Equal(calls, []CardRead{{"actor:progress-hand", 1}}) {
		t.Fatal(string(got), err, calls)
	}
}

func TestFactlessRevealUsesPinnedTimingAndDrawDeclaration(t *testing.T) {
	for _, tc := range []struct {
		timing, phase, needs string
		want                 bool
	}{
		{"on-draw", "draw", "[]", true},
		{"on-draw", "draw", `["actor:resources"]`, false},
		{"on-draw", "play", "[]", false},
		{"action", "draw", "[]", false},
	} {
		m := manifest{ID: "inquiry", ProgressCards: cardList{{ID: "inquiry", Timing: tc.timing}}}
		source := fmt.Sprintf("CARD_REQUIREMENTS = {\"inquiry\":{%q:%s}}\ndef card_effect(card, phase, command, read):\n    return None\n", tc.phase, tc.needs)
		policy, err := compileCardPolicy("inquiry.star", source, m)
		if err != nil || policy.IsFactlessReveal("inquiry") != tc.want || policy.IsFactlessReveal("unknown") {
			t.Fatal("wrong retained reveal declaration", err)
		}
	}
}

func TestCardPolicyDeniesBeforeRead(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{`read("target:resources", 2)`, "undeclared card read"},
		{`read("target:progress-hand", 3)`, "unauthorized target"},
		{`read("target:progress-hand")`, "unauthorized target"},
		{`read("target:progress-hand", 0)`, "unauthorized target"},
		{`read("actor:progress-hand", 2)`, "seat argument requires a target read"},
		{`read("server:progress-choice", 2)`, "seat argument requires a target read"},
		{`read("responder:commodities")`, "no authorized responder"},
		{`read("target:progress-hand", "2")`, "invalid card read arguments"},
		{`read(need="target:progress-hand")`, "invalid card read arguments"},
		{`read("target:progress-hand", 2, 1)`, "invalid card read arguments"},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			src := scopedInquiry[:strings.Index(scopedInquiry, "    actor =")] + "    return " + tc.expr
			policy, err := compileCardPolicy("inquiry.star", src, inquiryManifest)
			if err != nil {
				t.Fatal(err)
			}
			got, err := policy.Apply("inquiry", "take", json.RawMessage("null"), CardAudience{Actor: 1, Targets: []int{2}}, func(CardRead) (json.RawMessage, error) {
				t.Fatal("unauthorized load")
				return nil, nil
			})
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(string(got), err)
			}
		})
	}
}

func TestCardPolicyInputOutputErrors(t *testing.T) {
	audience := CardAudience{Actor: 1}
	for _, tc := range []struct {
		phase, command, fn, want string
		load                     func(CardRead) (json.RawMessage, error)
	}{
		{"unknown", "null", "return 1", "unavailable card phase", nil},
		{"pass", `{"a":1,"a":3}`, "return 1", "card command", nil},
		{"pass", strings.Repeat("x", fileLimit+1), "return 1", "card command", nil},
		{"select", "null", `return read("public:seats")`, "has no data source", nil},
		{"select", "null", `return read("public:seats")`, "public:seats is unavailable", func(CardRead) (json.RawMessage, error) { return nil, errors.New("test load error") }},
		{"select", "null", `return read("public:seats")`, "card fact public:seats", func(CardRead) (json.RawMessage, error) { return json.RawMessage("{"), nil }},
		{"select", "null", `read("public:seats").append(1)`, "card effect evaluation failed", func(CardRead) (json.RawMessage, error) { return json.RawMessage("[]"), nil }},
		{"pass", "null", "return read", "card effect result is not JSON", nil},
		{"pass", "null", `return "a" * 1048577`, "JSON result up to 1 MiB", nil},
	} {
		src := scopedInquiry[:strings.Index(scopedInquiry, "    if phase")] + "    " + tc.fn
		policy, err := compileCardPolicy("inquiry.star", src, inquiryManifest)
		if err != nil {
			t.Fatal(err)
		}
		got, err := policy.Apply("inquiry", tc.phase, json.RawMessage(tc.command), audience, tc.load)
		if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(tc.phase, string(got), err)
		}
	}
}

func TestCardPolicyPrivateErrors(t *testing.T) {
	const privateData = "private-fact-marker"
	for _, expr := range []string{`fail(read("actor:progress-hand"))`, `read(read("actor:progress-hand"))`, `return {42: read("actor:progress-hand")}`} {
		src := scopedInquiry[:strings.Index(scopedInquiry, "    if phase")] + "    " + expr
		policy, err := compileCardPolicy("inquiry.star", src, inquiryManifest)
		if err != nil {
			t.Fatal(err)
		}
		got, err := policy.Apply("inquiry", "take", json.RawMessage("null"), CardAudience{Actor: 1}, func(CardRead) (json.RawMessage, error) {
			return json.RawMessage(`"` + privateData + `"`), nil
		})
		if got != nil || err == nil || strings.Contains(err.Error(), privateData) {
			t.Fatal(string(got), err)
		}
	}
}

func TestCardEffectErrorSafeSourceLine(t *testing.T) {
	source := scopedInquiry[:strings.Index(scopedInquiry, "    if phase")] + `    fail("private-diagnostic-data")`
	policy, err := compileCardPolicy("inquiry.star", source, inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	_, err = policy.Apply("inquiry", "pass", json.RawMessage("null"), CardAudience{Actor: 1}, nil)
	var diagnostic *CardEffectError
	if !errors.As(err, &diagnostic) || diagnostic.Line <= 0 || !strings.Contains(err.Error(), " at line ") || strings.Contains(fmt.Sprintf("%#v", err), "private-diagnostic-data") {
		t.Fatal("expected a safe source line")
	}
	policy.effect = starlark.NewBuiltin("no-position", func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
		return nil, errors.New("private-diagnostic-data")
	})
	_, err = policy.Apply("inquiry", "pass", json.RawMessage("null"), CardAudience{Actor: 1}, nil)
	if !errors.As(err, &diagnostic) || diagnostic.Line != 0 || err.Error() != "card effect evaluation failed" {
		t.Fatal("expected a safe error without a source line")
	}
}

func TestCardRequirementsCannotChangeDuringInitialization(t *testing.T) {
	for _, mutation := range []string{
		`CARD_REQUIREMENTS["inquiry"] = {}`,
		`alias = CARD_REQUIREMENTS`,
		"def defaults(x=CARD_REQUIREMENTS.pop(\"inquiry\")):\n    return x",
	} {
		if _, err := inspectCardRequirements("inquiry.star", scopedInquiry+"\n"+mutation, inquiryManifest); err == nil || !strings.Contains(err.Error(), "module literal") {
			t.Fatal("module-level declaration access passed static validation", err)
		}
	}
	const indirect = `
def change():
    CARD_REQUIREMENTS["inquiry"] = {}
change()
`
	if _, err := compileCardPolicy("inquiry.star", scopedInquiry+indirect, inquiryManifest); err == nil || !strings.Contains(err.Error(), "changed during provider initialization") {
		t.Fatal("initialization could change the compiled declaration", err)
	}
}

func TestCardFactErrorPreservesCause(t *testing.T) {
	policy, err := compileCardPolicy("inquiry.star", scopedInquiry, inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	const privateData = "private-fact-marker"
	_, err = policy.Apply("inquiry", "select", json.RawMessage("null"), CardAudience{Actor: 1}, func(CardRead) (json.RawMessage, error) {
		return nil, fmt.Errorf("%s: %w", privateData, context.Canceled)
	})
	var factErr *CardFactError
	if !errors.As(err, &factErr) || !errors.Is(err, context.Canceled) {
		t.Fatal("card fact error lost its cancellation cause")
	}
	if err.Error() != "card fact public:seats is unavailable" || strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), privateData) {
		t.Fatal("unexpected card fact error text")
	}
}

func TestCardRequirementParserLimits(t *testing.T) {
	for _, source := range []string{
		"x = " + strings.Repeat("(", 2048) + "1" + strings.Repeat(")", 2048),
		"x = " + strings.Repeat("not ", 2048) + "True",
	} {
		if _, err := inspectCardRequirements("inquiry.star", source, inquiryManifest); err == nil || !strings.Contains(err.Error(), "excessive nesting") {
			t.Fatal("parser did not reject deep source", err)
		}
	}
}

func TestCardPolicyInvalidAudience(t *testing.T) {
	policy, err := compileCardPolicy("inquiry.star", scopedInquiry, inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, audience := range []CardAudience{{}, {Actor: 1, Responder: -1}, {Actor: 1, Targets: []int{0}}, {Actor: 1, Targets: []int{2, 2}}} {
		if got, err := policy.Apply("inquiry", "take", json.RawMessage("2"), audience, func(CardRead) (json.RawMessage, error) {
			t.Fatal("invalid audience reached loader")
			return nil, nil
		}); got != nil || err == nil {
			t.Fatal(string(got), err)
		}
	}
}

func TestCardRequirementSyntax(t *testing.T) {
	const code = "\ndef card_effect(card, phase, command, read):\n    return None\n"
	for _, tc := range []struct{ source, want string }{
		{"not legal Starlark", "got"},
		{"CARD_REQUIREMENTS = {}", "expected CARD_REQUIREMENTS and a card_effect"},
		{code, "expected CARD_REQUIREMENTS and a card_effect"},
		{code + code + `CARD_REQUIREMENTS = {}`, "expected one card_effect"},
		{code + `CARD_REQUIREMENTS = {}` + "\n" + `CARD_REQUIREMENTS = {}`, "expected one literal"},
		{code + `CARD_REQUIREMENTS += {}`, "expected one literal"},
		{strings.Replace(code, "command, read", "command", 1) + `CARD_REQUIREMENTS = {}`, "four positional parameters"},
		{strings.Replace(code, "command, read", "card, read", 1) + `CARD_REQUIREMENTS = {}`, "four positional parameters"},
		{strings.Replace(code, "command, read", "command, read=None", 1) + `CARD_REQUIREMENTS = {}`, "four positional parameters"},
		{code + `CARD_REQUIREMENTS = dict()`, "describe each of the pack"},
		{code + `CARD_REQUIREMENTS = {"wrong": {"take": []}}`, "uniquely named read phases"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {}}`, "uniquely named read phases"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": [], "take": []}}`, "uniquely named read phases"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {1: []}}`, "uniquely named read phases"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ("public:turn",)}}`, "literal list"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["server:progress-deck", "server:progress-deck"]}}`, "duplicate read need"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["actor:progress-hand", "target:*"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["actor:progress-hand", "viewer:progress-hand"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["public:another-pack.forecast"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["public:inquiry.private/forecast"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["server:all-hands"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["target:bank"]}}`, "unknown"},
		{code + `CARD_REQUIREMENTS = {"inquiry": {"take": ["server:"+"entropy"]}}`, "unknown"},
	} {
		if _, err := inspectCardRequirements("inquiry.star", tc.source, inquiryManifest); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.source, err, tc.want)
		}
	}
}

func TestProgressCatalogAgreement(t *testing.T) {
	policy := &CardPolicy{cards: []card{
		{ID: "one", Name: "One", Deck: "science", Copies: 2, Timing: "action"},
		{ID: "two", Name: "Two", Deck: "science", Copies: 2, Timing: "before-roll"},
	}}
	const one = `["one","One","science",2,"action"]`
	const two = `["two","Two","science",2,"before-roll"]`
	catalog := "[" + one + "," + two + "]"
	if !policy.MatchesCatalog(catalog) {
		t.Fatal("rejected the exact ordered catalogue")
	}
	for _, changed := range []string{
		"invalid", "[" + one + "]", "[" + two + "," + one + "]",
		strings.Replace(catalog, `"one"`, `"other"`, 1),
		strings.Replace(catalog, `"One"`, `"Other"`, 1),
		strings.Replace(catalog, `"science"`, `"politics"`, 1),
		strings.Replace(catalog, `"action"`, `"on-draw"`, 1),
		strings.Replace(catalog, `2,"action"`, `"2","action"`, 1),
		strings.Replace(catalog, `,2,"action"`, `,2`, 1),
		"[" + strings.Replace(one, ",2,", ",1,", 1) + "," + strings.Replace(two, ",2,", ",3,", 1) + "]",
	} {
		if policy.MatchesCatalog(changed) {
			t.Errorf("accepted a different catalogue: %s", changed)
		}
	}
}

func TestProgressDeckExpansion(t *testing.T) {
	policy := &CardPolicy{cards: []card{
		{Deck: "science", Copies: 17}, {Deck: "politics", Copies: 18},
		{Deck: "science", Copies: 1}, {Deck: "commerce", Copies: 18},
	}}
	decks, ok := policy.ProgressDecks()
	if !ok || len(decks[0]) != 18 || decks[0][16] != 0 || decks[0][17] != 1 {
		t.Fatal("failed to expand declaration order within the track", decks)
	}
	policy.cards[2].Copies = 2
	if _, ok := policy.ProgressDecks(); ok {
		t.Fatal("accepted too many copies")
	}
	policy.cards[2].Deck = "other"
	if _, ok := policy.ProgressDecks(); ok {
		t.Fatal("accepted an unrelated deck")
	}
}
