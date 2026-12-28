# A creator's first rule check

Start with a player who has just placed a knight. Can it attack a neighbouring enemy settlement? Build from the [trusted checkout](../README.md#try-a-ruling) and inspect a selection.

```sh
./hextler compose
./hextler develop vacant 1 own ready
./hextler discover attack 1 settlement adjacent enemy ready
./hextler attack 1 settlement adjacent enemy ready
./hextler develop 1 2 own ready
./hextler attack 2 settlement adjacent enemy ready
./hextler --packs=cities-and-knights discover attack 1 settlement adjacent enemy ready
```

The development event records the new level in its second fact. Use it with a fresh slot in a separate attack fixture. Conquestor refuses level one. Promote the knight and level two can declare an attack against a settlement. Dropping Conquestor leaves an empty attack discovery list. Valid refusals are JSON decisions. Invalid arguments and incompatible selections exit non-zero with a diagnostic on stderr. No invocation writes a board.

| Gameplay example | Manifest | Formal model | Policy | Human rule |
| --- | --- | --- | --- | --- |
| Guilds & Knights | [manifest](cities-and-knights/manifest.json) | [Develop](cities-and-knights/Develop.lean) | [develop](cities-and-knights/develop.star) | [five permitted steps](../spec/features/cities-and-knights/README.md) |
| Conquestor | [manifest](conquestor/manifest.json) | [Attack](conquestor/Attack.lean) | [attack](conquestor/attack.star) | [three successful declarations](../spec/features/conquestor-attack/README.md) |

## Try an override in isolation

Run `scripts/check.sh` from the repository root. The Go tests add the [test-only extension](testdata/override-example/manifest.json) and a metadata fixture to the catalogue. The normal executable rejects both IDs.

Compare the [test rule](testdata/override-example/attack.star) and [proofs](testdata/override-example/Attack.lean) with Conquestor. For a level-one knight targeting a distant enemy settlement, Conquestor checks distance first. The example checks the need to promote first. Both refuse. This changes exactly one [decision](../spec/features/override-example/README.md) across 72 inputs and preserves the three successes. Run `go test -count=1 -v ./packs -run TestOnlyOneDecisionChanges` to check the difference alone.

## Authoring contract for this experiment

Edit first-party rules in their [dedicated repositories](../docs/extensions.md). The host contains reviewed snapshots.

[The rule contract](../docs/decisions.md#rule-contract) applies to all gameplay. Use a reviewed, first-party checkout only. Each gameplay pack currently supplies one action. Follow [the composition spec](../spec/features/rule-composition/README.md).

1. Give the requirement a stable Specs Core ID and observable examples. Create pack/manifest.json in hextlers-ext-{id}. The corresponding host snapshot lives in packs/{id}. Its id matches the directory and its revision is a positive integer. Exact capabilities use `name@revision`. The training fixture only supplies metadata to test substitution.
2. Declare the rule ID, ordered input domains, accept and refusal codes, event kind and metric. Use closed token vocabularies. Reserve `spent` for the host. Include the expected success count over the full domain. For an override, copy the complete action contract unchanged and name the original requirement in `override`. The [resolver](resolve.go) orders prerequisites first with a lexical tie break. Conflicts, chains and missing providers fail before execution.
3. Put the policy in the action's lowercase .star file. Cite the requirement with `specscore:implements`. The pure propose function gets immutable string facts and returns one decision token. The host checks the slot, then commits one event carrying the winning rule, kind and original facts on acceptance. Use Selection.Count with the original selection to project metrics.
4. Independently define the transition in the matching .lean file with an initial capital. Cite it with `specscore:formalizes`. Define and list the required theorems under proofs in output order. Print their axioms, then every keyed transition, including spent slots. The initial checker pins the exact audited output of these proofs (only propext). Even an axiom-free reformulation changes that output and needs an explicit evidence update before acceptance. See the [comparator](validate.go) and [conformance tests](validate_test.go) for the exact closed-domain format.
5. Register the example and its required proofs in the tests. Update TestCatalogue and its validation selections in [the Go tests](resolve_test.go) for a new bundled pack. Include its new model and mutant in TestDifferential. Add a failing semantic mutation, explicit boundaries, a CLI journey and a selection that exercises it. Rebuild and run `scripts/check.sh`. A changed rule needs new evidence. No pack-specific Go handler is required.

The [catalogue](catalog.go) is embedded at build time. The selection exposes ordered revisions, SHA-256 fingerprints of length-prefixed manifest, policy and model bytes, and the active action bindings. The fingerprint identifies those files only. It excludes the toolchain and host. It cannot retrieve an old release or authenticate an author. Untrusted packages, external loading, multi-action bundles, persistent games and publication remain future work.
