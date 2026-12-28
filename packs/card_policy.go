package packs

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	sjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// CardAudience is supplied by the authority for one phase at one revision.
// A zero Responder means this phase has no responder.
type CardAudience struct {
	Actor     int
	Responder int
	Targets   []int
}

// CardRead names the only domain and seat the authority should load. Seat is
// zero for public and server facts. The authority resolves server facts for
// the current phase, including any deck identity, before passing its loader.
type CardRead struct {
	Need string `json:"need"`
	Seat int    `json:"seat,omitempty"`
}

// CardFactError indicates a failure from the authorized loader. Its message
// can be shared without the underlying cause. Hosts can classify the cause
// with errors.Is or errors.As for retry and cancellation handling.
type CardFactError struct {
	need  string
	cause error
}

func (e *CardFactError) Error() string { return fmt.Sprintf("card fact %s is unavailable", e.need) }

func (e *CardFactError) GoString() string { return e.Error() }

func (e *CardFactError) Unwrap() error { return e.cause }

// CardPolicy is a scoped policy compiled from the winning provider.
// Its source, declaration and functions are immutable after compilation.
type CardPolicy struct {
	requirements CardRequirements
	effect       starlark.Value
	reveals      map[string]bool
	cards        []card
}

// IsFactlessReveal reports whether the pinned manifest marks a card on-draw
// and its declared draw phase is independent of loader facts.
func (p *CardPolicy) IsFactlessReveal(card string) bool { return p.reveals[card] }

// HasPhase reports whether the selected card declares the phase, including
// phases that require no facts.
func (p *CardPolicy) HasPhase(card, phase string) bool {
	_, declared := p.requirements[card][phase]
	return declared
}

// MatchesCatalog verifies the compact deck indexes against the winning
// provider's declarations. Order matters even when the totals are identical.
func (p *CardPolicy) MatchesCatalog(raw string) bool {
	var rows [][]json.RawMessage
	if json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != len(p.cards) {
		return false
	}
	for i, row := range rows {
		var got card
		fields := []any{&got.ID, &got.Name, &got.Deck, &got.Copies, &got.Timing}
		if len(row) != len(fields) {
			return false
		}
		for j, field := range fields {
			if json.Unmarshal(row[j], field) != nil {
				return false
			}
		}
		if got != p.cards[i] {
			return false
		}
	}
	return true
}

// ProgressDecks expands the declared copies into the provider's per-track
// compact card indexes. It describes the three-deck progress profile only.
func (p *CardPolicy) ProgressDecks() ([3][]int, bool) {
	const deckSize = 18
	names := []string{"science", "politics", "commerce"}
	var decks [3][]int
	var next [3]int
	for _, card := range p.cards {
		track := slices.Index(names, card.Deck)
		if track < 0 || len(decks[track])+card.Copies > deckSize {
			return decks, false
		}
		for range card.Copies {
			decks[track] = append(decks[track], next[track])
		}
		next[track]++
	}
	return decks, len(decks[0]) == deckSize && len(decks[1]) == deckSize && len(decks[2]) == deckSize
}

// CardPolicy resolves a policy from the same pinned source used by selection.
// New scoped profiles must require it. Historical profiles retain their own
// dispatch and never gain a scoped policy by falling back to another pack.
func (s Selection) CardPolicy(action string) (*CardPolicy, error) {
	b, ok := s.active[action]
	if !ok {
		return nil, fmt.Errorf("no selected provider for %q", action)
	}
	return compileCardPolicy(b.ID+"/"+action+".star", b.source, b.manifest)
}

// CardPolicyManifest returns the exact selected manifest when it declares
// cards. Callers can keep these bytes with the paired source.
func (s Selection) CardPolicyManifest(action string) string {
	b := s.active[action]
	if len(b.ProgressCards) == 0 {
		return ""
	}
	return s.files[b.ID+"/manifest.json"]
}

// CompilePinnedCardPolicy restores the manifest and source of a previously
// selected pack. The caller must verify its digest.
// It cannot install a pack or perform a new selection.
func CompilePinnedCardPolicy(action, source, metadata string) (*CardPolicy, error) {
	var m manifest
	if decodeManifest([]byte(metadata), &m) != nil || !m.valid() || m.Action == nil || m.Action.Name != action {
		return nil, fmt.Errorf("invalid pinned card policy manifest")
	}
	return compileCardPolicy(m.ID+"/"+action+".star", source, m)
}

func cardThread(name string) *starlark.Thread {
	t := &starlark.Thread{Name: name, Print: func(t *starlark.Thread, _ string) { t.Cancel("print disabled") }}
	t.SetMaxExecutionSteps(100_000)
	return t
}

func compileCardPolicy(filename, source string, m manifest) (*CardPolicy, error) {
	requirements, err := inspectCardRequirements(filename, source, m)
	if err != nil {
		return nil, err
	}
	if len(requirements) == 0 {
		return nil, fmt.Errorf("%s has no scoped card policy", filename)
	}
	thread := cardThread(filename)
	globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, filename, source, nil)
	if err != nil {
		return nil, err
	}
	declaration, err := encodeCardJSON(thread, globals["CARD_REQUIREMENTS"])
	var loaded CardRequirements
	if err != nil || json.Unmarshal(declaration, &loaded) != nil || !reflect.DeepEqual(loaded, requirements) {
		return nil, fmt.Errorf("CARD_REQUIREMENTS changed during provider initialization")
	}
	reveals := make(map[string]bool)
	for _, card := range m.ProgressCards {
		needs, declared := requirements[card.ID]["draw"]
		if card.Timing == "on-draw" && declared && len(needs) == 0 {
			reveals[card.ID] = true
		}
	}
	return &CardPolicy{requirements, globals["card_effect"], reveals, m.ProgressCards}, nil
}

// CardEffectError reports a source line without retaining private exception
// text or the provider's traceback. Hosts and creator checks may share it.
type CardEffectError struct{ Line int32 }

func (e *CardEffectError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("card effect evaluation failed at line %d", e.Line)
	}
	return "card effect evaluation failed"
}

// Apply calls the actual provider effect. The loader runs lazily, after
// authorization, and receives one resolved request per distinct fact. The
// command, facts and result cross this interface as detached JSON. A caller
// validates the returned plan and projects any viewer data before committing.
// specscore:implements feature/progress-cards#req:card-read-scopes
func (p *CardPolicy) Apply(card, phase string, command json.RawMessage, audience CardAudience, load func(CardRead) (json.RawMessage, error)) (json.RawMessage, error) {
	needs, ok := p.requirements[card][phase]
	if !ok || audience.Actor <= 0 || audience.Responder < 0 {
		return nil, fmt.Errorf("unavailable card phase or authority")
	}
	targets := make(map[int]bool, len(audience.Targets))
	for _, seat := range audience.Targets {
		if seat <= 0 || targets[seat] {
			return nil, fmt.Errorf("invalid authorized target set")
		}
		targets[seat] = true
	}
	thread := cardThread(card + "/" + phase)
	input, err := decodeCardJSON(thread, command)
	if err != nil {
		return nil, fmt.Errorf("card command expected unambiguous JSON up to 1 MiB and 64 levels")
	}
	values := map[CardRead]starlark.Value{}
	var denied error
	read := starlark.NewBuiltin("read", func(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (_ starlark.Value, err error) {
		defer func() { denied = err }()
		request, err := authorizedCardRead(b.Name(), args, kwargs, needs, audience, targets)
		if err != nil {
			return nil, err
		}
		if value, ok := values[request]; ok {
			return value, nil
		}
		if load == nil {
			return nil, fmt.Errorf("card fact %s has no data source", request.Need)
		}
		raw, err := load(request)
		if err != nil {
			return nil, &CardFactError{need: request.Need, cause: err}
		}
		value, err := decodeCardJSON(t, raw)
		if err != nil {
			return nil, fmt.Errorf("card fact %s expected unambiguous JSON up to 1 MiB and 64 levels", request.Need)
		}
		value.Freeze()
		values[request] = value
		return value, nil
	})
	value, err := starlark.Call(thread, p.effect, starlark.Tuple{starlark.String(card), starlark.String(phase), input, read}, nil)
	if err != nil {
		if denied != nil {
			return nil, denied
		}
		// A provider's exception or traceback can contain a private fact.
		var evaluation *starlark.EvalError
		if errors.As(err, &evaluation) && len(evaluation.CallStack) > 0 {
			for _, frame := range slices.Backward(evaluation.CallStack) {
				if frame.Pos.Line > 0 {
					return nil, &CardEffectError{frame.Pos.Line}
				}
			}
		}
		return nil, &CardEffectError{}
	}
	return encodeCardJSON(thread, value)
}

func authorizedCardRead(name string, args starlark.Tuple, kwargs []starlark.Tuple, needs []string, audience CardAudience, targets map[int]bool) (CardRead, error) {
	var token string
	var seat int
	if err := starlark.UnpackPositionalArgs(name, args, kwargs, 1, &token, &seat); err != nil {
		return CardRead{}, fmt.Errorf("invalid card read arguments")
	}
	if !slices.Contains(needs, token) {
		return CardRead{}, fmt.Errorf("undeclared card read")
	}
	scope, _, _ := strings.Cut(token, ":")
	if scope == "target" {
		if !targets[seat] {
			return CardRead{}, fmt.Errorf("unauthorized target for %q", token)
		}
		return CardRead{Need: token, Seat: seat}, nil
	}
	if len(args) != 1 {
		return CardRead{}, fmt.Errorf("seat argument requires a target read")
	}
	switch scope {
	case "actor":
		seat = audience.Actor
	case "responder":
		seat = audience.Responder
		if seat <= 0 {
			return CardRead{}, fmt.Errorf("no authorized responder for %q", token)
		}
	}
	return CardRead{Need: token, Seat: seat}, nil
}

const maxCardJSONDepth = 64

func isCardJSON(data []byte) bool {
	if len(data) > fileLimit {
		return false
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := decoder.ReadToken(); err != nil || decoder.StackDepth() > maxCardJSONDepth {
			return false
		}
		if decoder.StackDepth() == 0 {
			_, err := decoder.ReadToken()
			return err == io.EOF
		}
	}
}

func decodeCardJSON(thread *starlark.Thread, data json.RawMessage) (starlark.Value, error) {
	if !isCardJSON(data) {
		return nil, fmt.Errorf("expected unambiguous JSON up to 1 MiB and 64 levels")
	}
	return starlark.Call(thread, sjson.Module.Members["decode"], starlark.Tuple{starlark.String(data)}, nil)
}

func encodeCardJSON(thread *starlark.Thread, value starlark.Value) (json.RawMessage, error) {
	encoded, err := starlark.Call(thread, sjson.Module.Members["encode"], starlark.Tuple{value}, nil)
	if err != nil {
		return nil, fmt.Errorf("card effect result is not JSON")
	}
	raw := json.RawMessage(encoded.(starlark.String))
	if !isCardJSON(raw) {
		return nil, fmt.Errorf("expected an unambiguous JSON result up to 1 MiB and 64 levels")
	}
	return raw, nil
}
