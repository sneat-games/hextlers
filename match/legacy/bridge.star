
city = {"event": city_event, "setup": city_setup, "produce": city_produce, "offers": city_offers,
        "permit": city_permit, "apply": city_apply, "limit": city_limit, "reconcile": city_reconcile}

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

def decide(s, arg, bank_only=False):
    p, who, m = s["p"], arg[3], dict(s["market"])
    if not s["die"] or type(who) != "int" or who <= 0 or who >= len(s["score"]) or not s["score"][who]:
        fail("bad bot seat")
    if s.get("discard",0):
        if who != p:
            fail("not discarding")
        return choose(s["menu"],*arg[:3])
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
    hand = s["bank"][who]
    view = {"seat":who, "active":p, "market":m, "partners":peers if p == who and not bank_only else [],
            "mine":hand + (s["goods"][who] if "goods" in s else [0]*3),
            "menu":s["menu"][:] if who == p else []}
    action = scout_trade(view,*arg[:3])
    if action == None and who == p and not offer:
        return choose(s["menu"],*arg[:3])
    return action

def invoke(raw, op, data):
    state = json.decode(raw)
    arg = json.decode(data)
    if op in ("bot","decide","bankbot"):
        if type(arg) != "list" or len(arg) != (3 if op == "bot" else 4) or not all([type(n) == "int" and n >= 1 and n <= 3 for n in arg[:3]]):
            fail("invalid settings")
        if op != "bot":
            return json.encode(decide(state,arg,op == "bankbot"))
        return json.encode(choose(state["menu"], *arg))
    if op == "start" and (type(arg) != "list" or len(arg) not in [2,3,4,5,6] or (arg[1] == "on") != combat):
        fail("bad profile")
    updated = play(state, op, arg, ask, campaign, resolve_extras if combat else None, extras, city)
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
    return json.encode(updated)
