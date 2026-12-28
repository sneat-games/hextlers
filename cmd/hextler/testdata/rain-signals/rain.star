# specscore:implements feature/progress-cards#req:rain-signal
def propose(card, phase):
    timing = {"cloud-call": "action", "clear-skies": "before-roll"}
    return "signalled" if timing[card] == phase else "wrong-time"

# specscore:implements feature/progress-cards#req:card-read-scopes
CARD_REQUIREMENTS = {
    "cloud-call": {"play": ["public:turn"]},
    "clear-skies": {"play": ["public:turn"]},
}

def card_effect(card, phase, command, read):
    return propose(card, read("public:turn"))
