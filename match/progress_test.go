package match

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

const progressOrders = `[[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17],[17,16,15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0],[1,0,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]]`

const trialStart = `["expansion","off",2,"place",13,["center",0,-1]]`

func progressStart(profile, orders string) string {
	return strings.TrimSuffix(profile, "]") + "," + orders + "]"
}

func TestEmbeddedPlayableProgressCatalogue(t *testing.T) {
	selected, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	declared := selected.Describe().ProgressCards
	if len(declared) != 25 {
		t.Fatal("expected 25 embedded progress types", len(declared))
	}
	decks := map[string]int{}
	var expected [][]any
	for _, card := range declared {
		id, qualified := strings.CutPrefix(card.ID, "cities-and-knights/")
		if !qualified || card.Action != "develop" {
			t.Fatal("unexpected winning provider", card.ID)
		}
		decks[card.Deck] += card.Copies
		expected = append(expected, []any{id, card.Name, card.Deck, card.Copies, card.Timing})
	}
	if !reflect.DeepEqual(decks, map[string]int{"science": 18, "politics": 18, "commerce": 18}) {
		t.Fatal("expected 54 copies across the three embedded decks", decks)
	}
	pin, err := EmbeddedStandardBundle().Compile()
	if err != nil || !pin.Open().SupportsProgress() || pin.Digest() == LegacyStandardBundle().Digest() {
		t.Fatal("reviewed embedded profile unavailable", err)
	}
	session := pin.Open()
	source := session.ProgressSource()
	if source[0] == "" || source[1] == "" {
		t.Fatal("qualified runtime omitted its source or manifest digest")
	}
	encoded, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	checkCatalog(t, &session, string(encoded))
	run(t, &session, "start", progressStart(trialStart, progressOrders))
	tiles, err := session.ProgressNumberTiles()
	if err != nil || len(tiles) == 0 {
		t.Fatal("opening did not expose the selected rule's eligible number tiles", err)
	}
}

func TestStartLiveRequiresProgressForPlacedCities(t *testing.T) {
	legacy, err := LegacyStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	historical := legacy.Open()
	run(t, &historical, "start", trialStart)
	original := historical.CommittedState()
	for _, input := range []string{trialStart, progressStart(trialStart, progressOrders)} {
		if _, err := historical.StartLive(input); err == nil ||
			!strings.Contains(err.Error(), "needs compatible progress rules") || historical.CommittedState() != original {
			t.Fatal("fresh local start fell back to the trial or replaced live state", err)
		}
	}
	pinned, err := EmbeddedStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	s := pinned.Open()
	for _, tc := range []struct{ input, want string }{
		{"{", "invalid local match opening"},
		{strings.Repeat(" ", maxStartBytes+1), "invalid local match opening"},
		{`["expansion","off",2,3]`, "invalid local match opening"},
		{trialStart, "needs compatible progress rules"},
	} {
		if _, err := s.StartLive(tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal("invalid live opening reached the bridge", err)
		}
	}
	if _, err := s.StartLive(progressStart(trialStart, progressOrders)); err != nil {
		t.Fatal("qualified live progress opening failed", err)
	}
	const standard = `["standard","off",2,"place",10,["center",0,-1]]`
	oldStandard, liveStandard := legacy.Open(), legacy.Open()
	run(t, &oldStandard, "start", standard)
	if got, err := liveStandard.StartLive(standard); err != nil || got != oldStandard.CommittedState() {
		t.Fatal("live Standard changed its historical opening", err)
	}
}

func TestRejectMismatchedProgressCatalogAtBind(t *testing.T) {
	bundle := EmbeddedStandardBundle()
	bundle.Development = strings.Replace(bundle.Development,
		`["dialwright", "Dialwright", "science", 2, "before-roll"]`,
		`["dialwright", "Other name", "science", 2, "before-roll"]`, 1)
	if _, err := bundle.Compile(); err == nil || !strings.Contains(err.Error(), "progress catalogue does not match") {
		t.Fatal("compiled a progress catalogue that conflicts with the pinned manifest", err)
	}
}

func TestProgressOpeningStacks(t *testing.T) {
	s := Session{progressDecks: [3][]int{{0, 0, 1}, {0}, {0}}}
	const committed = `{"progress":{"decks":[[1,0,0],[0],[0]]}}`
	args := func(order string) string { return `["expansion","off",2,"place",13,["center",0,-1],` + order + "]" }
	for _, tc := range []struct {
		input, state string
		want         bool
	}{
		{args(`[[2,1,0],[0],[0]]`), committed, true},
		{trialStart, `{}`, true},
		{"invalid", committed, false},
		{args(`[[2,1,0]]`), committed, false},
		{args(`[[2,1,0],[0],[0]]`), `{}`, false},
		{args(`[[2,1],[0],[0]]`), committed, false},
		{args(`[[2,1,1],[0],[0]]`), committed, false},
		{args(`[[2,1,-1],[0],[0]]`), committed, false},
		{args(`[[2,1,3],[0],[0]]`), committed, false},
		{args(`[[2,1,null],[0],[0]]`), committed, false},
		{args(`[[2,1,0],[0],[0]]`), `{"progress":{"decks":[[1,0,null],[0],[0]]}}`, false},
		{args(`[[2,1,0],[0],[0]]`), `{"progress":{"decks":[[0,1,0],[0],[0]]}}`, false},
	} {
		if got := s.matchesProgressOpening(tc.input, tc.state); got != tc.want {
			t.Errorf("opening check = %v for %s and %s", got, tc.input, tc.state)
		}
	}

	bad := EmbeddedStandardBundle()
	bad.Development = strings.Replace(bad.Development, "decks.append([stack[i] for i in indexes])",
		"decks.append([stack[i] for i in indexes[1:] + indexes[:1]])", 1)
	if _, err := bad.Compile(); err == nil || !strings.Contains(err.Error(), "progress opening stacks do not match") {
		t.Fatal("qualified a provider that changed the opening order", err)
	}
	bad = EmbeddedStandardBundle()
	bad.Development = strings.Replace(bad.Development,
		`["dialwright", "Dialwright", "science", 2, "before-roll"]`,
		`["dialwright", "Dialwright", "science", 1, "before-roll"]`, 1)
	bad.DevelopmentManifest = strings.Replace(bad.DevelopmentManifest,
		`"copies": 2`, `"copies": 1`, 1)
	if _, err := bad.Compile(); err == nil || !strings.Contains(err.Error(), "requires 18 copies") {
		t.Fatal("qualified an incomplete deck", err)
	}
}

func TestProgressNumberTileWire(t *testing.T) {
	legacy := LegacyStandardBundle()
	for _, output := range []string{"None", "[None]", "[1]"} {
		bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + progressFixture,
			DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Scout: progressScout,
			Bridge: strings.Replace(bridge, "return json.encode(number_tiles(state))", "return json.encode("+output+")", 1)}
		session, err := bind(bundle, bundle.Scout, bundle.Bridge)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := session.ProgressNumberTiles(); err == nil {
			t.Fatal("number locations were available before a committed start")
		}
		session.state = `{"terrain":[[0,4],[1,5]]}`
		got, err := session.ProgressNumberTiles()
		if (output == "[1]" && (err != nil || !reflect.DeepEqual(got, []int{1}))) || (output != "[1]" && err == nil) ||
			session.CommittedState() != `{"terrain":[[0,4],[1,5]]}` {
			t.Fatal("invalid read-only tile query", err)
		}
	}
}

func TestProgressOpeningQualification(t *testing.T) {
	legacy := LegacyStandardBundle()
	for _, output := range []string{"None", "[None]", "[True]", "[-1]", "[2]", "[0,0]", `s["bank"]`} {
		bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + strings.Replace(progressFixture,
			"def progress_pips(s, other=-1):\n    return []", "def progress_pips(s, other=-1):\n    return "+output, 1),
			DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
		if _, err := bundle.Compile(); err == nil || !strings.Contains(err.Error(), "qualify progress opening") {
			t.Fatalf("malformed opening resolver output %q passed runtime qualification: %v", output, err)
		}
	}
	badQuery := StandardBundle{Standard: progressTurns, Development: legacy.Development + progressFixture,
		DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Scout: progressScout,
		Bridge: strings.Replace(bridge, "return json.encode(number_tiles(state))", "return json.encode(None)", 1)}
	if _, err := badQuery.Compile(); err == nil || !strings.Contains(err.Error(), "qualify progress opening number tiles") {
		t.Fatal("malformed read-only number resolver passed runtime qualification", err)
	}
	fixture := strings.Replace(progressFixture, `"terrain": [[0,4],[1,5]]`,
		`"terrain": [[0,4 if arg[5][0] == "center" else 8],[1,5]]`, 1)
	bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + strings.Replace(fixture,
		"def progress_pips(s, other=-1):\n    return []",
		"def progress_pips(s, other=-1):\n    if s[\"terrain\"][0][1] == 8: return [2]\n    s[\"terrain\"][0][1] = 9\n    return [0]", 1),
		DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	session := pin.Open()
	if session.CommittedState() != "null" {
		t.Fatal("qualification published its trial opening")
	}
	random := strings.Replace(trialStart, `["center",0,-1]`, `["random",0,-1]`, 1)
	if _, err := session.Run("start", progressStart(random, progressOrders)); err == nil ||
		!strings.Contains(err.Error(), "invalid progress number tiles") || session.CommittedState() != "null" {
		t.Fatal("invalid number locations committed on a different opening", err)
	}
	state, err := session.Run("start", progressStart(trialStart, progressOrders))
	if err != nil || !strings.Contains(state, `"terrain":[[0,4],[1,5]]`) {
		t.Fatal("number resolver mutated the committed opening", err)
	}
}

func TestProgressRequiresCompatibleQuoteHook(t *testing.T) {
	legacy := LegacyStandardBundle()
	for _, hook := range []string{"", "action_price = []", "def action_price(s, m): return []",
		"def action_price(s, m, *, city): return []", "def action_price(s, m, *city): return []",
		"def action_price(s, m, **city): return []"} {
		base := strings.Replace(progressTurns, "def action_price(s, m, city):\n    return []", hook, 1)
		bundle := StandardBundle{Standard: base, Development: legacy.Development + progressFixture,
			DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
		pin, err := bundle.Compile()
		if err != nil || pin.Open().SupportsProgress() {
			t.Fatalf("malformed Standard action_price %q qualified for progress: %v", hook, err)
		}
		s := pin.Open()
		bad(t, &s, "start", progressStart(trialStart, "[]"))
		run(t, &s, "start", trialStart)
	}
}

func TestScopedProviderRejectsIncompatibleTargetsResolver(t *testing.T) {
	legacy := LegacyStandardBundle()
	for _, signature := range []string{"(s, phase)", "(s, phase, *, actor)", "(s, phase, *args)", "(s, phase, **kwargs)"} {
		bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + strings.Replace(progressFixture,
			"def progress_card_targets(s, phase, actor):", "def progress_card_targets"+signature+":", 1),
			DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
		pin, err := bundle.Compile()
		if err != nil || pin.Open().SupportsProgress() {
			t.Fatal("incompatible target resolver enabled progress", err)
		}
	}
}

const progressTurns = `
def action_price(s, m, city):
    return []

def progress_step(s, op, arg, city):
    if op == "step":
        index, samples = arg if type(arg) == "list" else (arg, [])
        arg = [s["menu"][index], samples]
    return city["progress"](s, op, arg)

def play(s, op, arg, ask, campaign, resolve, extras, city):
    if op == "start" and len(arg) == 6:
        return {"trial": True}
    return progress_step(s, op, arg, city)
`

const progressFixture = `
CARD_REQUIREMENTS = {"test-card": {"play": [], "take": ["server:entropy", "target:resources"], "take-menu": [], "draw": [],
                                  "hidden": ["actor:resources"]},
                     "test-politics": {"play": []}, "test-trade": {"play": []}}

def card_effect(card, phase, command, read):
    if phase == "hidden":
        return read("actor:resources")
    if phase != "take":
        return None
    sample = read("server:entropy")
    result = read("target:resources", 2 if sample == 4 else 3) + sample - 2
    command.clear()
    return result

def fixture_source(need, seat):
    if seat != 2 or need != "target:resources":
        fail("fixture-decoy-unexpected-load")
    return seat

def progress_card_targets(s, phase, actor):
    return [2] if phase == "take" else []

def progress_pips(s, other=-1):
    return []

def city_progress(s, op, arg, runner=None):
    if runner == None:
        fail("raw progress fallback")
    if op == "catalog":
        if s != None:
            fail("catalog got live state")
        return [["test-card","Test card","science",18,"action"],["test-politics","Test Politics","politics",18,"action"],
                ["test-trade","Test Trade","commerce",18,"action"]]
    if op == "start" and len(arg) == 7:
        return {"p": 1, "score": [0,2,2], "die": 0, "before": True, "progressActor": 1,
                "progress": {"owner": 1, "decks": [[0]*18,[0]*18,[0]*18]}, "progressPhase": "", "progressPlayed": "", "orders": arg[6], "terrain": [[0,4],[1,5]],
                "menu": [["wait"],["progress-play","test-card"]]}
    if op != "step":
        fail("unavailable operation")
    if s["before"] and arg[0] == ["progress-play","test-card"]:
        runner("test-card", "play", {"actor":1,"seat":1,"move":arg[0],"targets":[]}, 1, 0, [], fixture_source)
        s["p"],s["before"],s["progressPhase"],s["progressPlayed"] = 2,False,"take","test-card"
        s["menu"] = [["test-resolve"]]
        runner("test-card", "take-menu", {"actor":1,"seat":2,"move":None,"targets":[]}, 1, 2, [], fixture_source)
    elif s["progressPhase"] and arg[0] == ["test-resolve"] and arg[1] in ([3],[4]):
        input = {"actor":1,"seat":2,"move":arg[0],"targets":[2]}
        score = runner("test-card", "take", input, 1, 2, [2], lambda need, seat: arg[1][0] if need == "server:entropy" else fixture_source(need, seat))
        if len(input) != 4:
            fail("effect mutated the caller's command")
        s["p"],s["progressPhase"],s["menu"] = 1,"",[]
        s["score"][1] += score
    else:
        fail("unavailable choice")
    return s
`

const progressManifest = `{"id":"fixture","revision":1,"rule":"fixture#req:develop",
"action":{"name":"develop","inputs":[["test-card"]],"accept":"allow","reject":["deny"],"event":"fixture.play","metric":"fixture.play"},
"proofs":["success"],"successes":1,"progressCards":[{"id":"test-card","name":"Test card","deck":"science","copies":18,"timing":"action"},
{"id":"test-politics","name":"Test Politics","deck":"politics","copies":18,"timing":"action"},
{"id":"test-trade","name":"Test Trade","deck":"commerce","copies":18,"timing":"action"}]}`

const progressScout = `
def choose(menu,level,risk,aggression,pending=False):
    if pending and menu in ([["test-resolve"]],[["progress-pass"]]):
        return 0
    if not pending and len(menu) == 1 and menu[0][0] in ("activate","progress-play"):
        return 0
    if not pending and menu == [["wait"],["progress-play","test-card"]]:
        return 1
    fail("unexpected choices in TestProgressBridge")

def trade(*args):
    fail("progress response entered the market")
`

// TestProgressBridge exercises the hook with two selected development programs.
// The same host commands trigger the different effect chosen by each one.
func TestProgressBridge(t *testing.T) {
	for _, tc := range []struct {
		name, fixture string
		want          int
	}{
		{"base", progressFixture, 6},
		{"override", strings.Replace(progressFixture, `+ sample`, `+ 2 * sample`, 1), 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			legacy := LegacyStandardBundle()
			bundle := standardBundle(StandardBundle{Standard: progressTurns, Development: legacy.Development + tc.fixture, DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest})
			bundle.Scout = progressScout
			pin, err := bundle.Compile()
			if err != nil {
				t.Fatal(err)
			}
			session := pin.Open()
			if !session.SupportsProgress() || pin.Digest() == legacy.Digest() {
				t.Fatal("progress hook did not select the new bundle")
			}
			catalog := `[["test-card","Test card","science",18,"action"],["test-politics","Test Politics","politics",18,"action"],["test-trade","Test Trade","commerce",18,"action"]]`
			checkCatalog(t, &session, catalog)
			bad(t, &session, "progress-catalog", "0")
			start := progressStart(trialStart, progressOrders)
			rejectOversizeStart(t, &session, start, maxStartBytes+1)
			trial := pin.Open()
			if got, err := trial.Run("start", trialStart); err != nil || got != `{"trial":true}` {
				t.Fatal("six-argument start changed", got, err)
			}
			state := run(t, &session, "start", start+strings.Repeat(" ", maxStartBytes-len(start)))
			var committed map[string]json.RawMessage
			if err := json.Unmarshal([]byte(session.CommittedState()), &committed); err != nil || string(committed["orders"]) != progressOrders {
				t.Fatal("start changed the orders", err)
			}
			if state.P != 1 || !state.Before {
				t.Fatal("wrong pre-roll phase", state)
			}
			checkCatalog(t, &session, catalog)
			checkScout(t, &session, "bot", "[2,2,2]", "1")
			checkScout(t, &session, "decide", "[2,2,2,1]", "1")
			bad(t, &session, "decide", "[2,2,2,2]")
			state = run(t, &session, "step", "1")
			if state.P != 2 || state.Before || state.Die != 0 {
				t.Fatal("private response did not interrupt the turn", state)
			}
			checkScout(t, &session, "bot", "[2,2,2]", "0")
			checkScout(t, &session, "bankbot", "[2,2,2,2]", "0")
			bad(t, &session, "bankbot", "[2,2,2,1]")
			bad(t, &session, "market", `[]`)
			bad(t, &session, "step", "0")
			bad(t, &session, "step", "[0,[5]]")
			prior := session.CommittedState()
			if _, err := session.Run("step", "[0,[3]]"); err == nil || !strings.Contains(err.Error(), "unauthorized target") || strings.Contains(err.Error(), "fixture-decoy") || session.CommittedState() != prior {
				t.Fatal("unselected target reached the loader or changed committed state", err)
			}
			restored, err := pin.Restore(session.CommittedState())
			if err != nil {
				t.Fatal(err)
			}
			want := run(t, &session, "step", "[0,[4]]")
			got := run(t, &restored, "step", "[0,[4]]")
			if !reflect.DeepEqual(got, want) || got.P != 1 || got.Score[1] != tc.want {
				t.Fatal("pinned provider did not resume and apply its own effect", got, want)
			}
			bad(t, &session, "step", "[0,[4]]")
		})
	}
}

func checkCatalog(t *testing.T, s *Session, want string) {
	t.Helper()
	prior := s.CommittedState()
	if got, err := s.Run("progress-catalog", "null"); err != nil || got != want || s.CommittedState() != prior {
		t.Fatal("selected catalog changed state or output", got, err)
	}
}

func checkScout(t *testing.T, s *Session, op, data, want string) {
	t.Helper()
	prior := s.CommittedState()
	if got, err := s.Run(op, data); err != nil || got != want || s.CommittedState() != prior {
		t.Fatal("Scout did not choose from the active menu", op, got, err)
	}
}

func rejectOversizeStart(t *testing.T, s *Session, valid string, size int) {
	t.Helper()
	prior := s.CommittedState()
	arg := valid + strings.Repeat(" ", size-len(valid))
	if _, err := s.Run("start", arg); err == nil || err.Error() != "oversize argument" || s.CommittedState() != prior {
		t.Fatal("oversize valid JSON must fail before invoking rules", err)
	}
}

func TestProgressNeedsBothProviders(t *testing.T) {
	for _, missing := range []string{"standard", "develop"} {
		t.Run(missing, func(t *testing.T) {
			b := LegacyStandardBundle()
			b.Bridge = bridge
			if missing == "standard" {
				b.Development += progressFixture
			} else {
				b.Standard = progressTurns
			}
			pinned, err := b.Compile()
			if err != nil {
				t.Fatal(err)
			}
			session := pinned.Open()
			if session.SupportsProgress() {
				t.Fatal("incompatible pair advertised progress support")
			}
			bad(t, &session, "start", progressStart(trialStart, progressOrders))
			// Use a small malformed order to verify the adapter's profile guard
			// as well as the pre-call size limit on unsupported sessions.
			bad(t, &session, "start", progressStart(trialStart, "[]"))
			bad(t, &session, "progress-catalog", "null")
			run(t, &session, "start", trialStart)
		})
	}
}

func TestProgressNeedsCompatibleScout(t *testing.T) {
	legacy := LegacyStandardBundle()
	for _, tc := range []struct{ name, scout string }{
		{"legacy", legacy.Scout},
		{"four-argument", "def choose(menu,level,risk,aggression): return 0\ndef trade(*args): return None\n"},
		{"no-activate", strings.Replace(progressScout, `("activate","progress-play")`, `("progress-play",)`, 1)},
		{"no-progress-play", strings.Replace(progressScout, `("activate","progress-play")`, `("activate",)`, 1)},
		{"invalid-choice", strings.Replace(progressScout, "return 0", "return 1", 1)},
		{"invalid-type", strings.Replace(progressScout, "return 0", "return []", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + progressFixture,
				DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: tc.scout}
			pin, err := bundle.Compile()
			if err != nil {
				t.Fatal(err)
			}
			game := pin.Open()
			if game.SupportsProgress() {
				t.Fatal("incompatible Scout advertised progress support")
			}
			bad(t, &game, "progress-catalog", "null")
			bad(t, &game, "start", progressStart(trialStart, "[]"))
			rejectOversizeStart(t, &game, trialStart, 129)
			run(t, &game, "start", trialStart+strings.Repeat(" ", 128-len(trialStart)))
		})
	}
}

func TestCitiesKnightMovement(t *testing.T) {
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	x := run(t, s, "start", progressStart(trialStart, progressOrders))
	for x.Opening > 0 {
		x = run(t, s, "step", "0")
	}
	x = run(t, s, "step", "0")
	// Join two unoccupied sites on a real tile to isolate the movement
	// rules from the cost of obtaining a knight and readying it last turn.
	for _, edge := range x.Edges {
		a, b := edge[0], edge[1]
		if x.Sites[a][0] != float64(0) || x.Sites[b][0] != float64(0) {
			continue
		}
		var state map[string]any
		if err := json.Unmarshal([]byte(s.state), &state); err != nil {
			t.Fatal(err)
		}
		progress := state["progress"].(map[string]any)
		progress["active"] = map[string]bool{"1": true}
		original := x.Sites[a]
		x.Sites[a] = []any{1, 0, [][]int{{1, 2}}}
		marketFixture(t, s, map[string]any{"progress": progress, "serial": 1, "sites": x.Sites, "roads": [][]int{{a, b, 1}}})
		// Isolate a ready defender with only grain to reactivate it. Scout
		// must prefer ending the turn to exhausting it on an arbitrary move.
		x.Bank[1] = []int{0, 0, 0, 0, 1, 0}
		marketFixture(t, s, map[string]any{"bank": x.Bank})
		x.Sites[a] = original
		checkKnightPassage(t, s, x)
		x = marketRoll(t, s, true)
		if len(x.Menu) != 2 || x.Menu[0][0] != "wait" || x.Menu[1][0] != "move" {
			t.Fatal("expected wait and move", x.Menu)
		}
		if choice, err := s.Run("bot", "[2,2,2]"); err != nil || choice != "0" {
			t.Fatal("Scout should retain a ready defender", choice, err)
		}
		x = move(t, s, x, "move")
		empty := []any{float64(0), float64(0), []any{}}
		if !reflect.DeepEqual(x.Sites[a], empty) || x.Sites[b][0] != float64(1) || find(x, "move") >= 0 {
			t.Fatal("vacated site, destination or exhaustion", x.Sites[a], x.Sites[b], x.Menu)
		}
		x = move(t, s, x, "activate")
		if find(x, "move") >= 0 {
			t.Fatal("reactivation gave a second move")
		}
		return
	}
	t.Fatal("missing bare edge")
}

func checkKnightPassage(t *testing.T, s *Session, x snapshot) {
	t.Helper()
	base := s.state
	defer func() { s.state = base }()
	// Place a ready knight and two roads along consecutive tile edges.
	var route []int
	sites := append([][]any(nil), x.Sites...)
	for _, tile := range x.Tiles {
		if sites[tile[0]][0] == float64(0) && sites[tile[1]][0] == float64(0) && sites[tile[2]][0] == float64(0) {
			route = tile
			break
		}
	}
	if route == nil {
		t.Fatal("no free route")
	}
	a, b, c := route[0], route[1], route[2]
	sites[a] = []any{1, 0, [][]int{{1, 2}}}
	for _, owner := range []int{1, 2} {
		for _, piece := range [][]any{{owner, 1, [][]int{}}, {owner, 0, [][]int{{2, 1}}}} {
			s.state, sites[b] = base, piece
			marketFixture(t, s, map[string]any{"serial": 2, "sites": sites, "roads": [][]int{{a, b, 1}, {b, c, 1}}})
			rolled := marketRoll(t, s, true)
			found := false
			for _, m := range rolled.Menu {
				if m[0] == "move" {
					if m[1] != float64(a) || m[2] != float64(c) {
						t.Fatal("must pass, not stop at an occupied intersection", m)
					}
					found = true
				}
			}
			if found != (owner == 1) {
				t.Fatal("route via", piece, rolled.Menu)
			}
		}
	}
}
