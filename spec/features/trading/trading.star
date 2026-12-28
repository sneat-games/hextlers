# Isolated specification candidate. No runtime registration.
# specscore:implements feature/trading#req:ports
# specscore:implements feature/trading#req:bank
# specscore:implements feature/trading#req:players
# specscore:implements feature/trading#req:settle

def quote(state, payment):
    best = 4
    for port in state["ports"]:
        if port["kind"] not in (0, payment):
            continue
        for home in state["homes"]:
            if home["owner"] != state["active"] or home["level"] not in (1, 2, 3):
                continue
            if home["vertex"] in (port["west"], port["east"]):
                best = min(best, 3 if port["kind"] == 0 else 2)
    return best

def permitted(state, caller, deal, price):
    peer = deal["peer"]
    if not state["trading"] or caller != state["active"] or caller != deal["actor"]:
        return False
    if caller == 0 or caller not in state["living"] or caller == peer:
        return False
    if state["revision"] != deal["revision"] or deal["give"] == deal["take"]:
        return False
    for item in (deal["give"], deal["take"]):
        if item == 0 or item not in state["enabled"]:
            return False
    stock = state["stock"]
    if deal["pay"] <= 0 or deal["pay"] > stock["myGive"]:
        return False
    if deal["receive"] <= 0 or deal["receive"] > stock["theirTake"]:
        return False
    if peer == 0:
        return deal["pay"] == price and deal["receive"] == 1
    return peer in state["living"] and peer not in state["used"] and state["assent"] == deal

def settle(state, caller, deal):
    price = quote(state, deal["give"])
    if not permitted(state, caller, deal, price):
        return [price, False, state]
    out = dict(state)
    stock = dict(state["stock"])
    stock["myGive"] -= deal["pay"]
    stock["myTake"] += deal["receive"]
    stock["theirGive"] += deal["pay"]
    stock["theirTake"] -= deal["receive"]
    out["stock"] = stock
    out["revision"] += 1
    out["assent"] = None
    if deal["peer"] != 0:
        out["used"] = [deal["peer"]] + state["used"]
    return [price, True, out]
