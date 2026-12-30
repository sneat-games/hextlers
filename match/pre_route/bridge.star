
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
        for i, (owner, base, _) in enumerate(s["sites"]):
            if owner == seat and base == 1:
                cost["city"] = action_price(s,["city",i],city)
                break
    return cost

def scout_facts(s, seat):
    scores = s["score"]
    return {"scores":scores[:], "goal":s["goal"], "limits":s["limits"][:],
            "cost":scout_cost(s, seat),
            "totals":[0] + [scout_total(s, seat) for seat in range(1,len(scores))]}

def scout_board(s, seat):
    income = [[] for _ in s["sites"]]
    robber = s.get("robber",-1)
    for i, (kind, roll) in enumerate(s["terrain"]):
        if kind >= 0 and i != robber:
            guild = "guilds" in s and s["guilds"][i] >= 0
            for v in s["tiles"][i]:
                income[v].append((kind, roll, guild))
    metropolis = (s["mode"] == "expansion" and "cityRules" in s and
                  max(s["levels"][seat]) >= s["cityRules"]["unlock"] and ask("develop","city","metropolis","own"))
    return {"player":seat, "mode":s["mode"], "sites":[(owner,base) for owner,base,_ in s["sites"]],
            "income":income, "roads":[r[:] for r in s["roads"]], "edges":[e[:] for e in s["edges"]],
            "stock":s["stock"][seat], "opening":bool(s["opening"]), "metropolisUnlocked":metropolis}

def choose_menu(s, args):
    pending = bool(s.get("progressPhase"))
    if board_strategy and "opening" in s and any([m[0] in ("settle","city","metropolis","road","progress-build") for m in s["menu"]]):
        seat, market = s["p"], s["market"]
        board = dict(scout_board(s, seat), **scout_facts(s, seat))
        board["mine"] = scout_wallet(s, seat)
        board["ports"] = [port[:] for port in market["ports"]] if not market.get("closed") else []
        return choose(s["menu"], args[0], args[1], args[2], pending, board)
    if pending:
        return choose(s["menu"], args[0], args[1], args[2], True)
    return choose(s["menu"], *args)

def decide(s, arg, bank_only=False):
    p, who = s["p"], arg[3]
    if type(who) != "int" or who <= 0 or who >= len(s["score"]) or not s["score"][who]:
        fail("bad bot seat")
    if s.get("progressPhase") or ("progressActor" in s and s.get("before",False)):
        if who != p:
            fail("not awaiting this seat")
        return choose_menu(s,arg[:3])
    if not s["die"]:
        fail("bad bot seat")
    if s.get("discard",0):
        if who != p:
            fail("not discarding")
        return choose(s["menu"],*arg[:3])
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
    view = dict(scout_facts(s, who), seat=who, active=p, market=m,
                # Only the active seat can have a played turn discount.
                opponentCost=scout_cost(s, p if who != p else 0),
                partners=peers if p == who and not bank_only else [], mine=scout_wallet(s, who),
                menu=[move[:] for move in s["menu"]] if who == p else [], board=scout_board(s, who))
    action = scout_trade(view,*arg[:3])
    if action == None and who == p and not offer:
        return choose_menu(s,arg[:3])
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
        if type(arg) != "list" or len(arg) not in [2,3,4,5,6,7] or (arg[1] == "on") != combat:
            fail("bad profile")
        if len(arg) == 7 and arg[6] == "robber":
            if not robber_profile or arg[0] != "standard":
                fail("robber requires compatible Standard rules")
        elif len(arg) == 7 and not progress_enabled:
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
    if op == "start" and len(arg) == 7 and arg[6] != "robber":
        number_tiles(updated)
    return json.encode(updated)

def quote(s, index):
    if (not progress_enabled or s == None or "progressActor" not in s or s["opening"] or s["before"] or
        s["won"] or s.get("discard") or s["progressPhase"] or not s["die"] or
        type(index) != "int" or index < 0 or index >= len(s["menu"])):
        fail("quote requires a current paid action")
    move = s["menu"][index]
    resources, goods = [0]*6, [0]*3
    if move[0] == "city" and action_price != None:
        resources = action_price(s,move,city)
    elif move[0] == "improve":
        # invoke decoded a detached snapshot. Apply the same city hook used
        # at confirmation, then read the spent commodities.
        p = s["p"]
        before = s["goods"][p][:]
        city_apply(s,move)
        goods = [n - s["goods"][p][i] for i,n in enumerate(before)]
    else:
        fail("unsupported quote")
    if len(resources) != 6 or any([type(n) != "int" or n < 0 for n in resources + goods]):
        fail("invalid action quote")
    return resources + goods
