# specscore:implements feature/override-example#req:declare
# Test only. Tell a player to promote before travelling to a settlement.
def propose(level, target, distance, owner):
    if owner == "own":
        return "own"
    if target == "settlement" and int(level) < 2:
        return "level"
    if distance == "distant":
        return "distant"
    if target == "metropolis":
        return "protected"
    if target == "city" and int(level) < 3:
        return "level"
    return "declared"
