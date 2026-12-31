// Package match runs a trusted full-information local game. It does
// not import external game state.
package match

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/sneat-games/hextlers/packs"
	sj "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

//go:embed scout/choose.star
var bot string

type Session struct {
	income         incomeCache
	runner         starlark.Callable
	state          starlark.String
	native         starlark.Value
	nativeText     starlark.String
	nativeAdapter  bool
	readBoard      bool
	canonical      bool
	progress       bool
	robber         bool
	development    bool
	progressSource [2]string
	progressDecks  [3][]int
}

// SupportsProgress reports whether the selected turn, development and Scout
// rules can run the optional seven-argument placed expansion profile.
func (s Session) SupportsProgress() bool { return s.progress }

// SupportsRobber reports whether the selected Standard pack accepts the
// placed robber profile. It does not enable progress cards.
func (s Session) SupportsRobber() bool { return s.robber }

// SupportsDevelopment reports whether Standard can open a private development deck.
func (s Session) SupportsDevelopment() bool { return s.development }

// ProgressSource identifies the selected development source and its manifest.
// Clients may use these immutable digests to select matching help text.
func (s Session) ProgressSource() [2]string { return s.progressSource }

// specscore:implements feature/free-play#req:play
func New(combat bool) (*Session, error) {
	return WithPacks(combat, false, false)
}

// WithPacks locks the optional providers for the lifetime of a game.
func WithPacks(combat, farm, iron bool) (*Session, error) {
	return WithRules(combat, farm, iron)
}

// WithRules also locks bundled house rules, named by their IDs.
// specscore:implements feature/house-rules#req:official
func WithRules(combat, farm, iron bool, rules ...string) (*Session, error) {
	return openSession(combat, farm, iron, rules)
}

// answered adds a rule that was reduced to its answers to a selection. It is
// asked after the bundled ones.
type answered struct {
	packs.Selection
	shared []packs.HouseRule
}

func (a answered) HouseRules() []packs.HouseRule {
	return append(a.Selection.HouseRules(), a.shared...)
}

// WithAnswers also plays with one shared rule, of which it receives the
// answers and never the code.
// specscore:implements feature/house-rules#req:shared
func WithAnswers(combat, farm, iron bool, rules []string, shared packs.Answers) (*Session, error) {
	return openSession(combat, farm, iron, rules, shared)
}

func openSession(combat, farm, iron bool, rules []string, shared ...packs.Answers) (*Session, error) {
	sel, err := selectPacks(combat, farm, iron, rules, shared)
	if err != nil {
		return nil, err
	}
	return bind(sel, bot, bridge)
}

func selectPacks(combat, farm, iron bool, rules []string, shared []packs.Answers) (catalogue, error) {
	var own []packs.HouseRule
	for _, answers := range shared {
		rule, err := answers.Rule()
		if err != nil {
			return nil, err
		}
		own = append(own, rule)
	}
	ids := "standard,cities-and-knights"
	if combat {
		ids += ",conquestor"
	}
	if farm {
		ids += ",farm"
	}
	if iron {
		ids += ",iron-world"
	}
	for _, id := range rules {
		ids += "," + id
	}
	sel, err := packs.Compose(ids)
	if err != nil {
		return nil, err
	}
	for _, id := range rules {
		if !slices.ContainsFunc(sel.HouseRules(), func(r packs.HouseRule) bool { return r.ID == id }) {
			return nil, fmt.Errorf("%q is not a house rule", id)
		}
	}
	return answered{sel, own}, nil
}

func thread(limit uint64) *starlark.Thread {
	t := &starlark.Thread{Name: "local", Print: func(t *starlark.Thread, _ string) { t.Cancel("no console") }}
	t.SetMaxExecutionSteps(limit)
	t.SetLocal(cardCallsKey, new(int))
	return t
}

// All predeclared functions below are private to the adapter. Pack and bot
// modules compile separately with no I/O, host globals or loader.
type catalogue interface {
	Program(string) (string, string)
	Module(string) string
	CardPolicyManifest(string) string
	HouseRules() []packs.HouseRule
}

// All audited Cities revisions use the same pending-choice encoding.
const priorCitiesPendingLayoutDigest = "a878be7dbf58ebd65bee6d8bc8764373665b3002822d1e198621e52d2f2c247b"
const releasedCitiesPendingLayoutDigest = "252e5868f2cfa9531668823014fac4627e58ea9664090b072dec06b9587b0a4f"
const preClassicCitiesPendingLayoutDigest = "5bd07a3b43a3af14130e344da35a2c639d142e1cd68dc5e24d56af0a627de392"
const citiesPendingLayoutDigest = "e2dea1d18dc73ebed0602efb604f0176cc14828edfd28f699b70a86d79127029"

// Only these audited price hooks read the board without writing to it.
// Review each callback independently of any changes to the layout digest.
const (
	readOnlyCitiesPrices   = "e2dea1d18dc73ebed0602efb604f0176cc14828edfd28f699b70a86d79127029"
	readOnlyStandardPrices = "5c1d13d9cb0d20e34e65f6cd6d3370b0d2acd572aa27a329a3771adf785d4033"
	// The same price hooks, before new games named the classic rules.
	preClassicReadOnlyCitiesPrices   = "5bd07a3b43a3af14130e344da35a2c639d142e1cd68dc5e24d56af0a627de392"
	preClassicReadOnlyStandardPrices = "9c31016b49b40dfa91e6a197b646ca09d65b8c0b815dd002015e2e65e7d9c719"
	// The same price hooks, as released before the starting cards were a choice.
	priorReadOnlyCitiesPrices   = "252e5868f2cfa9531668823014fac4627e58ea9664090b072dec06b9587b0a4f"
	priorReadOnlyStandardPrices = "1682e5797f429d76ad2c9c3cb89a2ae41c0e8c98c4dfd97265e1515d4a19c2a9"
)

// specscore:implements feature/free-play#req:defense
func bind(sel catalogue, strategy, adapterScript string) (*Session, error) {
	return bindAdapter(sel, strategy, adapterScript, true)
}

func bindAdapter(sel catalogue, strategy, adapterScript string, allowNative bool) (*Session, error) {
	std, _ := sel.Program("standard")
	dev, devOK := sel.Program("develop")
	devDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(dev)))
	stdDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(std)))
	trustedPrices := devDigest == readOnlyCitiesPrices && stdDigest == readOnlyStandardPrices ||
		devDigest == preClassicReadOnlyCitiesPrices && stdDigest == preClassicReadOnlyStandardPrices ||
		devDigest == priorReadOnlyCitiesPrices && stdDigest == priorReadOnlyStandardPrices
	// These adapters detach their rows in the same way.
	readerAdapter := adapterScript == bridge || adapterScript == preClassicBridge || adapterScript == preStartingBridge
	duel, duelOK := sel.Program("attack")
	combat := sel.Module("conquestor/attack.star")
	globals := starlark.StringDict{"enumerate": moduleGlobals["enumerate"], "json": sj.Module, "attack": starlark.None, "campaign": starlark.None, "resolve": starlark.None,
		"devOK": starlark.String(devOK), "duelOK": starlark.String(duelOK), "combat": starlark.Bool(combat != ""),
		"city_progress": starlark.None, "guarded_city_progress": starlark.None, "bound_city_progress": starlark.None,
		"progress_pips": starlark.None, "route_length": starlark.None, "map_income": mapIncome,
		"private_road_rows":     starlark.Bool(readerAdapter && trustedPrices),
		"cities_pending_layout": starlark.Bool(devDigest == citiesPendingLayoutDigest || devDigest == preClassicCitiesPendingLayoutDigest || devDigest == releasedCitiesPendingLayoutDigest || devDigest == priorCitiesPendingLayoutDigest)}
	// Policy and economic effects always come from the same resolved module.
	var extras starlark.Tuple
	for _, option := range []struct{ id, action string }{{"farm", "farm"}, {"iron-world", "iron"}} {
		source, _ := sel.Program(option.action)
		if source == "" {
			continue
		}
		program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(100000), option.id, source, moduleGlobals)
		if err != nil {
			return nil, err
		}
		hooks := starlark.NewDict(6)
		_ = hooks.SetKey(starlark.String("id"), starlark.String(option.id))
		names := []string{"propose", "setup", "produce", "offers", "permit", "apply"}
		if option.id == "farm" {
			names = append(names, "reconcile", "validate_farms", "first_city")
		}
		for _, name := range names {
			if _, ok := program[name].(*starlark.Function); !ok {
				return nil, fmt.Errorf("missing %s.%s", option.id, name)
			}
			_ = hooks.SetKey(starlark.String(name), program[name])
		}
		hooks.Freeze()
		extras = append(extras, hooks)
	}
	// ExecFileOptions freezes its result, not these predeclared values.
	// An unfrozen list mutates its iterator count even on a read.
	extraProviders := starlark.NewList(extras)
	extraProviders.Freeze()
	globals["extras"] = extraProviders
	rules, err := bindRules(sel.HouseRules())
	if err != nil {
		return nil, err
	}
	globals["rules"] = rules
	var progressTurns, robberTurns, developmentTurns bool
	var progress *starlark.Function
	var cardTargets *starlark.Function
	var progressPips *starlark.Function
	for _, mod := range []struct {
		name, source string
		names        map[string]string
	}{
		{"standard", std, map[string]string{"play": "play"}},
		{"develop", dev, map[string]string{"develop": "propose", "city_setup": "city_setup", "city_event": "city_event",
			"city_produce": "city_produce", "city_offers": "city_offers", "city_permit": "city_permit", "city_apply": "city_apply",
			"city_limit": "city_limit", "city_reconcile": "city_reconcile"}},
		{"duel", duel, map[string]string{"attack": "propose"}},
		{"combat", combat, map[string]string{"campaign": "campaign", "resolve": "resolve"}},
		{"bot", strategy, map[string]string{"choose": "choose", "scout_trade": "trade"}},
	} {
		if combat == "" && (mod.name == "duel" || mod.name == "combat") {
			continue
		}
		code, err := loadMatchModule(mod.name, mod.source, mod.name == "develop" && sel.CardPolicyManifest("develop") != "")
		if err != nil {
			return nil, err
		}
		for name, fn := range mod.names {
			if _, ok := code[fn].(*starlark.Function); !ok {
				return nil, fmt.Errorf("missing %s.%s", mod.name, fn)
			}
			globals[name] = code[fn]
		}
		if mod.name == "standard" {
			_, robberTurns = code["robber_step"].(*starlark.Function)
			_, developmentTurns = code["development_start"].(*starlark.Function)
			_, turnHook := code["progress_step"].(*starlark.Function)
			progressTurns = exposeActionPrice(globals, code) && turnHook
			if route, _ := code["route_length"].(*starlark.Function); positionalHook(route, 3) {
				globals["route_length"] = route
			}
		}
		// Only the winning development module can supply this hook. The
		// underlying Cities module may still exist after an override.
		if mod.name == "develop" && progressTurns {
			progress, _ = code["city_progress"].(*starlark.Function)
			cardTargets, _ = code["progress_card_targets"].(*starlark.Function)
			progressPips, _ = code["progress_pips"].(*starlark.Function)
		}
	}
	// Older and third-party strategies retain the menu-only calling convention.
	chooser, _ := globals["choose"].(*starlark.Function)
	globals["board_strategy"] = starlark.Bool(positionalHook(chooser, 6))
	metadata := sel.CardPolicyManifest("develop")
	var policy *packs.CardPolicy
	if positionalHook(progress, 4) && positionalHook(cardTargets, 3) && positionalHook(progressPips, 2) && supportsProgressScout(globals["choose"]) {
		if metadata != "" {
			compiled, err := packs.CompilePinnedCardPolicy("develop", dev, metadata)
			if err != nil {
				return nil, err
			}
			policy = compiled
			globals["bound_city_progress"] = guardedCardProgress(progress, cardTargets, policy)
			globals["progress_pips"] = progressPips
		}
	}
	globals["robber_enabled"] = starlark.Bool(robberTurns && supportsProgressScout(globals["choose"]))
	file, program, err := starlark.SourceProgramOptions(&syntax.FileOptions{}, "adapter", adapterScript, globals.Has)
	if err != nil {
		return nil, err
	}
	native := allowNative && acceptsNativeState(file)
	if native {
		globals["json"] = nativeJSON
	}
	adapter, err := program.Init(thread(100000), globals)
	if err != nil {
		return nil, err
	}
	adapter.Freeze()
	invoke, ok := adapter["invoke"].(starlark.Callable)
	if !ok {
		return nil, fmt.Errorf("missing callable adapter.invoke")
	}
	session := &Session{runner: invoke, nativeAdapter: native, robber: globals["robber_enabled"] == starlark.True && adapter["robber_profile"] == starlark.True, state: "null", progress: policy != nil && adapter["progress_enabled"] == starlark.True}
	// Every bot uses the same adapter. A custom bridge or price callback
	// can write to arbitrary scratch fields. Only share board inputs when
	// the adapter and the two callbacks that can receive the board are readers.
	session.readBoard = readerAdapter && (!session.progress || trustedPrices)
	session.development = session.robber && developmentTurns && ((adapterScript == bridge && supportsDevelopmentScout(globals["choose"])) ||
		(strategy == preClassicScout && adapterScript == preClassicBridge && std == preClassicStandard && dev == preClassicDevelopment) ||
		(strategy == preStartingScout && adapterScript == preStartingBridge && std == preStartingStandard && dev == preStartingDevelopment) ||
		(strategy == preAllocationScout && adapterScript == preAllocationBridge && std == preAllocationStandard && dev == preDealtDevelopment))
	if session.progress {
		catalog, err := session.Run("progress-catalog", "null")
		if err != nil || !policy.MatchesCatalog(catalog) {
			return nil, fmt.Errorf("progress catalogue does not match the pinned manifest")
		}
		decks, valid := policy.ProgressDecks()
		if !valid {
			return nil, fmt.Errorf("progress catalogue requires 18 copies in each of Science, Politics and Trade")
		}
		session.progressDecks = decks
		session.progressSource = [2]string{
			devDigest, fmt.Sprintf("%x", sha256.Sum256([]byte(metadata))),
		}
	}
	return session, nil
}

func positionalHook(fn *starlark.Function, arity int) bool {
	return fn != nil && fn.NumParams() == arity && fn.NumKwonlyParams() == 0 && !fn.HasVarargs() && !fn.HasKwargs()
}

// The Scout version is independent of the two gameplay providers. Verify the
// player's new menu kinds and the dedicated response convention using synthetic
// inputs before advertising the combined profile.
func supportsProgressScout(choose starlark.Value) bool {
	return answersProbes(choose, []botProbe{
		{[]starlark.Value{starlark.String("progress-play"), starlark.String("probe-card")}, false},
		{[]starlark.Value{starlark.String("activate"), starlark.MakeInt(2), starlark.MakeInt(1)}, false},
		{[]starlark.Value{starlark.String("progress-pass")}, true},
	})
}

// A custom bot also gets the development cards of Standard if it can answer
// their menus.
func supportsDevelopmentScout(choose starlark.Value) bool {
	return answersProbes(choose, []botProbe{
		{[]starlark.Value{starlark.String("development-buy")}, false},
		{[]starlark.Value{starlark.String("development-play"), starlark.String("patrol")}, false},
		{[]starlark.Value{starlark.String("development-resource"), starlark.MakeInt(4)}, true},
	})
}

type botProbe struct {
	move    []starlark.Value
	pending bool
}

func answersProbes(choose starlark.Value, probes []botProbe) bool {
	for _, probe := range probes {
		menu := starlark.NewList([]starlark.Value{starlark.NewList(probe.move)})
		menu.Freeze()
		level := starlark.MakeInt(2)
		args := starlark.Tuple{menu, level, level, level}
		if probe.pending {
			args = append(args, starlark.True)
		}
		value, err := starlark.Call(thread(100000), choose, args, nil)
		index, ok := value.(starlark.Int)
		if err != nil || !ok || index.Sign() != 0 {
			return false
		}
	}
	return true
}

// A caller supplies only an operation and a small argument. Decoding the last
// committed snapshot anew prevents partial effects on failure. Scout receives
// only its own hand, legal menu, public facts and terms addressed to it.
const bridge = `
# The authority module cannot execute a card effect outside the scoped runner.
def scoped_progress(state, op, arg):
    return bound_city_progress(state, op, arg)

robber_profile = robber_enabled
progress_enabled = bound_city_progress != None
city = dict({"event": city_event, "setup": city_setup, "produce": city_produce, "offers": city_offers,
             "permit": city_permit, "apply": city_apply, "limit": city_limit, "reconcile": city_reconcile},
            **({"progress": scoped_progress} if progress_enabled else {}))

def ask(action, *args):
    if action == "develop":
        return develop(*args) == devOK
    if action == "attack" and combat:
        return attack(*args) == duelOK
    fail("unknown lookup")

def resolve_extras(s, move):
    resolve(s, move)
    # Reconcile before Standard scores the siege and rebuilds the menu.
    for ext in extras:
        if "reconcile" in ext:
            ext["reconcile"](s)

def scout_wallet(s, seat):
    return s["bank"][seat] + (s["goods"][seat] if "goods" in s else [0]*3)

def scout_total(s, seat):
    total = 0
    for n in scout_wallet(s, seat):
        total += n
    return total

def scout_cost(s, seat):
    cost = {kind: price[:] for kind,price in s["cost"].items()}
    if (seat == s["p"] and progress_enabled and "progressActor" in s and s["die"] and
        not s["opening"] and not s["before"] and not s["progressPhase"]):
        # A played city discount belongs in the actor's current build price.
        sites = s["sites"]
        for i in range(len(sites)):
            if sites[i][0] == seat and sites[i][1] == 1:
                cost["city"] = action_price(s,["city",i],city)
                break
    return cost

def scout_facts(s, seat):
    scores = s["score"]
    return {"scores":scores[:], "goal":s["goal"], "limits":s["limits"][:],
            "cost":scout_cost(s, seat),
            "totals":[0] + [scout_total(s, seat) for seat in range(1,len(scores))]}

def scout_progress_context(s, seat, phase, state):
    if not cities_pending_layout or seat != s["p"]:
        return None
    data = state["pending"]
    # These are earlier authorized choices or the public rank/readiness of
    # a knight being transferred. Queues, draws and decks stay in the rules.
    if phase in ("red", "number-second"):
        return data
    if phase == "retreat":
        v, (kid, rank) = data
        return [v, [kid, rank]]
    if phase == "pledge-replace":
        return [data[0], data[1]]
    return None

def scout_progress(s, seat):
    actor = s.get("progressActor") or s["p"]
    phase = s.get("progressPhase", "")
    market = s["market"]
    facts = {"phase":phase, "actor":actor, "before":s.get("before", False),
             "robber":s.get("robber", -1), "robberOnline":s.get("robberOnline", False),
             "tiles":[row[:] for row in s["tiles"]], "terrain":[row[:] for row in s["terrain"]],
             "kinds":market["kinds"][:],
             "rates":market["rates"][:] if seat == actor and not s.get("before") else []}
    if "progressActor" not in s:
        return facts
    state = s.get("progress", {})
    ready = state.get("active", {})
    # A second copy waits for the next improvement.
    crane = min(1, state.get("crane", 0)) if seat == actor else 0
    prices = s.get("cityRules", {}).get("price", [])
    levels = s.get("levels", [[] for _ in s["score"]])
    facts.update({"context":scout_progress_context(s, seat, phase, state),
                  "walls":s.get("walls", [0] * len(s["sites"]))[:], "levels":[row[:] for row in levels],
                  "knights":[[(kid,rank,site[1] > 0 or ready.get(str(kid),False)) for kid,rank in site[2]] for site in s["sites"]],
                  "improvePrices":[max(0,prices[level]-crane) if level < len(prices) else -1 for level in levels[seat]],
                  "crane":crane, "clinic":[row[:] for row in state.get("clinic", [])] if seat == actor else [],
                  "promoted":state.get("promoted", [])[:] if seat == actor else [],
                  "fleet":state.get("fleet", [])[:] if seat == actor else [],
                  "merchant":s.get("merchant",-1), "merchantSeat":s.get("merchantSeat",0),
                  "barbarians":s.get("barbarians",0), "cards":s.get("cards",[])[:]})
    if "metropolises" in s:
        facts["metropolises"] = s["metropolises"][:]
    return facts

def scout_income(s):
    income = [[] for _ in s["sites"]]
    robber = s.get("robber",-1)
    for i, (kind, roll) in enumerate(s["terrain"]):
        if kind >= 0 and i != robber:
            guild = "guilds" in s and s["guilds"][i] >= 0
            for v in s["tiles"][i]:
                income[v].append((kind, roll, guild))
    return income

def scout_board(s, seat):
    guilds = s.get("guilds")
    income = map_income(seat, len(s["sites"]), s["terrain"], s.get("tiles"), guilds, s.get("robber",-1)) if guilds != None or "guilds" not in s else None
    if income == None:
        income = scout_income(s)
    metropolis = (s["mode"] == "expansion" and "cityRules" in s and
                  max(s["levels"][seat]) >= s["cityRules"]["unlock"] and ask("develop","city","metropolis","own"))
    # The native workspace already detached these rows. JSON decoding also
    # supplies private lists. Keep separate projections for custom callbacks.
    board = {"player":seat, "mode":s["mode"], "sites":[(site[0],site[1]) for site in s["sites"]],
            "income":income, "roads":s["roads"] if private_road_rows else [r[:] for r in s["roads"]],
            "edges":s["edges"] if private_road_rows else [e[:] for e in s["edges"]],
            "stock":s["stock"][seat], "opening":bool(s["opening"]), "metropolisUnlocked":metropolis,
            "garrisons":s["combat"] == "on"}
    if s.get("classic"):
        board["classic"] = True
        # The free cards of the roller, by the state and not by the version.
        board["bonusCards"] = bool(s.get("bonusCards"))
        board["lostCities"] = s.get("lostCities", [])[:]
        if "development" in s:
            # Everyone sees how many cards are left, not which.
            board["deck"] = len(s["development"]["pile"])
    if route_length != None and "route" in s:
        route = s["route"]
        board["route"] = {"holder":route["holder"], "lengths":route["lengths"][:],
                          "minimum":route["minimum"], "points":route["points"]}
        board["routeLength"] = route_length
        board["routeCache"] = {}
        board["knights"] = [[(kid,rank) for kid,rank in site[2]] for site in s["sites"]]
    if not s["opening"] and ("progressActor" in s or s.get("robberOnline")):
        board["progress"] = scout_progress(s, seat)
    return board

def choose_menu(s, args, board=None, facts=None):
    pending = bool(s.get("progressPhase"))
    menu = [move[:] for move in s["menu"]]
    if board_strategy and "opening" in s and ("route" in s or "progressActor" in s or s.get("robberOnline") or
       any([m[0] in ("settle","city","metropolis","road","progress-build") for m in menu])):
        seat, market = s["p"], s["market"]
        board = dict(board if board != None else scout_board(s, seat), **(facts if facts != None else scout_facts(s, seat)))
        board["mine"] = scout_wallet(s, seat)
        board["ports"] = [port[:] for port in market["ports"]] if not market.get("closed") else []
        return choose(menu, args[0], args[1], args[2], pending, board)
    if pending:
        return choose(menu, args[0], args[1], args[2], True)
    return choose(menu, *args)

def decide(s, arg, bank_only=False):
    p, who = s["p"], arg[3]
    if type(who) != "int" or who <= 0 or who >= len(s["score"]) or not s["score"][who]:
        fail("bad bot seat")
    if s.get("progressPhase") or (("progressActor" in s or "development" in s) and s.get("before",False)):
        if who != p:
            fail("not awaiting this seat")
        return choose_menu(s,arg[:3])
    if not s["die"]:
        fail("bad bot seat")
    if s.get("discard",0):
        if who != p:
            fail("not discarding")
        return choose_menu(s,arg[:3])
    m = dict(s["market"])
    peers = [n for n in range(1,len(s["score"])) if n != p and s["score"][n] and n not in m["used"]]
    offer = m["offer"]
    if who != p:
        if not offer or who not in offer["peers"] or str(who) in offer["replies"]:
            fail("not awaiting this seat")
        # A responder sees neither another responder's terms nor the
        # proposer's menu. Only the active Scout can compare responses.
        m["offer"] = dict(offer, replies={}, peers=[who])
    elif offer and len(offer["replies"]) != len(offer["peers"]):
        fail("pending responses")
    facts, board = scout_facts(s, who), scout_board(s, who)
    view = dict(facts, seat=who, active=p, market=m,
                # Only the active seat can have a played turn discount.
                opponentCost=scout_cost(s, p if who != p else 0),
                partners=peers if p == who and not bank_only else [], mine=scout_wallet(s, who),
                menu=[move[:] for move in s["menu"]] if who == p else [], board=board)
    action = scout_trade(view,*arg[:3])
    if action == None and who == p and not offer:
        return choose_menu(s,arg[:3],board,facts)
    return action

# Both opening qualification and restore use only the selected terrain.
def number_tiles(s):
    terrain = s["terrain"]
    tiles = progress_pips({"terrain": [pair[:] for pair in terrain]}, -1)
    if type(tiles) != "list" or any([type(i) != "int" or i < 0 or i >= len(terrain) for i in tiles]):
        fail("invalid progress number tiles")
    if len({i: True for i in tiles}) != len(tiles):
        fail("duplicate progress number tile")
    return tiles

def invoke(raw, op, data):
    state = json.decode(raw)
    arg = json.decode(data)
    if op == "progress-number-tiles":
        if not progress_enabled or state == None:
            fail("progress number tiles unavailable")
        return json.encode(number_tiles(state))
    if op == "progress-catalog":
        if not progress_enabled or arg != None:
            fail("progress catalog unavailable")
        return json.encode(city["progress"](None,"catalog",None))
    if op == "quote":
        return json.encode(quote(state,arg))
    if op in ("bot","decide","bankbot"):
        if type(arg) != "list" or len(arg) != (3 if op == "bot" else 4) or not all([type(n) == "int" and n >= 1 and n <= 3 for n in arg[:3]]):
            fail("invalid settings")
        if op != "bot":
            return json.encode(decide(state,arg,op == "bankbot"))
        return json.encode(choose_menu(state,arg))
    if op == "start":
        if type(arg) != "list" or len(arg) not in [2,3,4,5,6,7,8] or (arg[1] == "on") != combat:
            fail("bad profile")
        if len(arg) >= 7 and (arg[6] == "robber" or type(arg[6]) == "dict"):
            if not robber_profile or arg[0] != "standard":
                fail("robber requires compatible Standard rules")
        elif len(arg) >= 7 and not progress_enabled:
            fail("progress requires compatible turn, development and Scout providers")
    updated = play(state, op, arg, ask, campaign, resolve_extras if combat else None, extras, city,
                   *([rules] if rules else []))
    for ext in extras:
        if ext["id"] != "farm":
            continue
        if not ext["validate_farms"](updated):
            fail("invalid Farm links")
        if op == "start" and (any(updated["farms"]) or any([x != -1 for x in updated["farmSites"]])):
            fail("invalid Farm slots")
        # Preview only current, legal farm offers. Reuse the same provider
        # selection as apply, without changing the order or its arguments.
        updated["farmOffers"] = {str(m[1]): ext["first_city"](updated, m[1], updated["p"]) for m in updated["menu"] if m[0] == "farm"}
    if op == "start" and len(arg) >= 7 and arg[0] == "expansion":
        number_tiles(updated)
    return json.encode(updated)
` + quoteBridge

const (
	decisionSteps   = 100000
	transitionSteps = 2000000
)

// ProgressNumberTiles asks the pinned provider which number tiles may move
// from this opening. Restore compares the other positions as immutable.
func (s *Session) ProgressNumberTiles() ([]int, error) {
	value, err := s.Run("progress-number-tiles", "null")
	if err != nil {
		return nil, err
	}
	var wire []*int
	if err := json.Unmarshal([]byte(value), &wire); err != nil || wire == nil {
		return nil, fmt.Errorf("invalid progress number tiles")
	}
	tiles := make([]int, len(wire))
	for i, tile := range wire {
		if tile == nil {
			return nil, fmt.Errorf("invalid progress number tile")
		}
		tiles[i] = *tile
	}
	return tiles, nil
}
