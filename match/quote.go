package match

import "go.starlark.net/starlark"

func exposeActionPrice(globals, code starlark.StringDict) bool {
	globals["action_price"] = starlark.None
	price, _ := code["action_price"].(*starlark.Function)
	if !positionalHook(price, 3) {
		return false
	}
	globals["action_price"] = price
	return true
}

// specscore:implements feature/free-play#req:terrain
const quoteBridge = `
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
`
