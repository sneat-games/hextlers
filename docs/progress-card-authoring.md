# Define progress cards in a Hextlers extension

An author can declare several card types in one extension and inspect their IDs, quantities, timing, declared rule binding and scoped reads locally. Playing a card in a match also requires a reviewed provider and a compatible profile.

## Try a complete example

From a trusted Hextlers checkout with the pinned Go and Lean tools, run

```sh
go run ./cmd/hextler lint-cards cmd/hextler/testdata/rain-signals
go run ./cmd/hextler test-cards cmd/hextler/testdata/rain-signals cmd/hextler/testdata/rain-signals/card-cases.json
go test -count=1 -run '^TestRainSignals$' ./packs
```

The [example manifest](../cmd/hextler/testdata/rain-signals/manifest.json) declares four cards in the weather deck.

| ID in the report | Copies | Timing |
| --- | ---: | --- |
| `rain-signals/cloud-call` | 3 | Action phase |
| `rain-signals/clear-skies` | 1 | Before rolling |

The first command reads three files and prints JSON with `status: "declaration-only"` on each card. The report says `playable: false`, `dependencies: "unchecked"` and `behavior: "unverified"`. A malformed declaration returns an error on stderr with a nonzero exit code. This command never evaluates the pack.

Check `unmatchedCardIds` for local IDs absent from every action input domain. A typo such as `cloud-cal` appears here even if the manifest parses. An empty list cannot prove that the action interprets those inputs as cards. The report also says `ruleOwnership: "unchecked"`. Lint checks the pack ID against the embedded catalogue, while composition checks rule ID collisions across the selected packs.

The second command checks the effect result and observed fact reads against [the example cases](../cmd/hextler/testdata/rain-signals/card-cases.json). The third checks [the permission rule](../spec/features/progress-cards/README.md#req-rain-signal) against [Lean](../cmd/hextler/testdata/rain-signals/Rain.lean) and [Starlark](../cmd/hextler/testdata/rain-signals/rain.star). Two of eight decisions emit an event. A reversed timing check must fail comparison. This fixture models permission and slot consumption.

## Write a declaration

Use the [public extension layout](extensions.md). In your own `hextlers-ext-{id}` repository, add `progressCards` at the top level of `pack/manifest.json`, next to `action`. For example, the following array declares a single card type.

```json
[
  {"id":"cloud-call","name":"Cloud Call","deck":"weather","copies":3,"timing":"action"}
]
```

- Omit the field for a pack without cards. Otherwise supply 1–64 types with exactly the five fields shown. Keys are case-sensitive. Duplicate JSON members are invalid.
- Use a unique local `id` and a `deck` label of up to 64 characters each. Begin with a lowercase ASCII letter, then use lowercase ASCII letters, digits or hyphens. The host qualifies card IDs as `pack-id/local-id`. A deck label alone grants no permission to change another pack.
- Supply a printable name of 1–80 Unicode code points without leading or trailing whitespace. Use an integer `copies` from 1 through 99. Timing is `before-roll`, `action` or `on-draw`.
- All cards inherit their pack's own action and rule. Do not copy those fields into a card. Distinguish cards in the policy inputs, as the example does. Describe the behavior in Specs Core and include the exact rule reference in both source files. A manifest field alone cannot grant an effect.
- Run `hextler lint-cards /path/to/your/pack` with a trusted binary. Use a stationary directory and regular files up to 1 MiB each. Match filename case exactly, including `manifest.json`, `rain.star` and `Rain.lean` in the example. The checker rejects directory and file symlinks and rules that override themselves. It checks citation text only. It cannot confirm that a requirement exists or that the code implements it.
- Pack IDs already in the binary are reserved. To change one of those providers, use its own tests and the [reviewed pin update](extensions.md) in a trusted integration checkout. A provider with an older host pin needs a compatible host before adding this field.
- `lint-cards` and `test-cards` are reserved CLI names and cannot name a gameplay action.

## Declare card reads

Use the same scoped policy for built-in and independently published packs. In the action's pinned `.star`, give every card its own phases and declare each phase's allowed reads. Use an empty list when a phase requires no facts. Names for cards and phases use the same local ID syntax. This example starts with public selection and then asks for the one authorized rival's progress hand.

```python
CARD_REQUIREMENTS = {
    "quiet-inquiry": {
        "select": ["public:seats", "public:progress-counts"],
        "take": ["actor:progress-hand", "target:progress-hand"],
    },
}
```

Declare the dictionary once at module scope. Use it inside functions after module initialization. The checker rejects module-level aliases and edits, and policy compilation checks that initialization preserved the declared dictionary.

| Scope | Authorized data | Domains |
| --- | --- | --- |
| `public` | Everyone can see these facts | `turn`, `seats`, `scores`, `map-geometry`, `terrain`, `sites`, `roads`, `progress-counts`, `knight-readiness`, `piece-stock`, `rules` |
| `public` | One public fact from the selected pack | `<pack-id>.<fact>` such as `rain-signals.forecast` |
| `actor` | Current effect initiator's data | `progress-hand`, `resources`, `commodities` |
| `responder` | Current authorized responder's data | `progress-hand`, `resources`, `commodities` |
| `target` | One seat in the authority's resolved target set for the phase | `progress-hand`, `resources`, `commodities`, `resource-count`, `commodity-count`, `blind-card` |
| `server` | Specific fact available to the policy and authority | `progress-choice`, `progress-queue`, `progress-deck`, `progress-turn`, `entropy`, `resource-supply` |

Each public extension fact has a local ID after the pack namespace. The host supplies only public data under that namespace. Keep hidden state out of public facts. The match resolves the phase's specific `progress-deck`, resource or commodity for `resource-supply`, `resource-count` and `commodity-count`, and a single authority-sampled identity for `blind-card`. The policy cannot pass a deck name, card kind, sample or state key. It cannot show a fact to another player.

Implement `def card_effect(card, phase, command, read):`. The profile supplies the local card ID, authorized phase and vetted command input. The supplied `read` requests a fact lazily. Use `read("public:turn")`, `read("actor:progress-hand")` and `read("responder:resources")` without seat arguments. A target read uses `read("target:progress-hand", seat)`, with authorization checked against the authority's pre-resolved set before the fact is loaded. Returned facts are immutable, and repeated reads of the same fact use the command's first value. The effect returns JSON-compatible proposals in the profile's effect contract. The authority validates the proposal and filters any private information before applying or showing it to a viewer.

The placed Cities profile passes the scoped runner to `city_progress(state, op, arg, runner=None)`. Forward it to card selection, execution and reveal helpers. Live authority code cannot call the raw `card_effect` entry point. For a play or response, the match binds the call to the authorized `progress-play` choice or pending `progressPlayed` and `progressPhase`, the normalized move, the actor and the current seat. A declared phase menu uses the current pending state and no move. Supply `progress_card_targets(state, phase, actor)` as a read-only authority helper. The match calls it independently and verifies the returned targets against the effect invocation before the SDK may load a fact.

A placed-profile `draw` phase must declare zero reads. The draw invocation occurs after the authority removes the queued entry. It uses no move, responder or targets, and the match compares its card and seat against additions to the public `revealed` piles. Those piles are checked on every live hook. A future on-draw rule that needs facts requires a contract that authorizes its actor and fact scope before removing the queued draw.

Scoped calls share a per-command limit of 32. The authority hook and targets helper still see the full rules state and must be reviewed as trusted code, including fact selection, plan application and projections. A compatible hook signature establishes the calling convention only.

## Test the card policy in your pack

Run `hextler test-cards PACK_DIRECTORY CASES.json` with your own trusted Starlark source and fixture. The command accepts built-in and independently published pack IDs for testing. It uses the same policy entry point and read guard as a scoped profile. It executes Starlark without a module loader, host API, Go, Lean or shell. Its execution budget limits Starlark steps. Run submissions you do not trust in credential-free isolation, since that budget does not bound interpreter allocations.

Each case supplies `name`, local `card`, `phase`, vetted `command` (which can be `null`), and the positive `actor` seat. Set `responder` and `targets` only where authorized. The `values` list contains objects with `need`, a `seat` for private scopes and a JSON `value`. `want` gives the expected JSON policy result. An optional `wantReads` lists the expected first request for each fact, in order, using `need` and `seat`. Include both an applicable case and an ineligible case where the rules permit one. Exercise every phase and every declared need at least once. Prefer exact `wantReads` assertions for selection and private phases. Add another seat's private fact as a decoy and keep that seat out of `targets` when checking which target can be read.

The command fails an undeclared or unauthorized read before consulting fixture values. It also fails unexercised phases, unused grants and mismatched results. Commands, facts and results each allow up to 1 MiB and 64 nested JSON containers. The Starlark parser caps source nesting independently. Runtime failures identify the policy source line when available. Read-sequence mismatches report the first differing position or the expected and observed lengths. A trusted host can inspect a fact loader error with `errors.Is` or `errors.As`. Keep the underlying cause out of messages to players. These checks cover behavior exercised by the fixture. Verify that a real match uses the same scoped policy, resolves authority and targets correctly, restricts viewer data, and preserves replay under the exact pin.

## Review and composition

A reviewed embedded selection reports active declarations via `hextler --packs=ID,... compose`, sorted by action and then in manifest order. No declarations means the output omits `progressCards`. A replacement suppresses all original declarations. It may add its own under its own ID. Replacing a card's quantity changes the pack fingerprint.

The local checker cannot install a pack. The Rain Signals fixture stays outside the embedded catalogue. Follow the [mandatory gameplay contract](decisions.md#rule-contract) for real behaviors. Run untrusted submissions only in credential-free isolation.
