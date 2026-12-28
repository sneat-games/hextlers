# Conquestor · trusted declaration experiment

This package implements [one draft rule](../../spec/features/conquestor-attack/README.md). It works from a source checkout. It is not installable, published or certified.

| Role | Source |
| --- | --- |
| Rule identity | `conquestor-attack#req:declare` |
| Human examples | [boundaries, transaction, differential, journey](../../spec/features/conquestor-attack/README.md#acceptance-criteria) |
| Formal semantics | [Attack.lean](Attack.lean) · step, success, rejection, once |
| Starlark policy | [attack.star](attack.star) · propose(level, target, distance, owner) |
| Go binding | [pack.go](pack.go) · Attack, Declarations |
| Host | [engine.Apply](../../engine/engine.go) · accept only known proposals, spend once |
| Observation | `attack.declared` carries the immutable fixture facts. `conquestor.declarations` counts these events for this rule. |
| Verification | [compare](../validate.go), [rule tests](pack_test.go), [host tests](../../engine/engine_test.go) |

A pack supplies a stable rule ID, Starlark source, an acceptance code, allowed refusal codes and an event kind. The Go facade selects the default composition. Shared [pack code](../actions.go) checks the selected input domain. The [test-only example](../README.md) overrides this rule in isolation. Each selection counts declarations by its winning rule. The host gives the interpreter immutable strings and consumes only a string proposal. There is no shared mutable interpreter state across actions. Spent slots skip policy execution entirely.

From the root, run `scripts/check.sh`. After editing Go or pack files, rebuild hextler before validating. The evaluations count is derived from ready slots, not a runtime counter. The host test uses a broken script to verify spent slots skip execution. The model enumerates its own domain and emits one pipe-delimited row per key. Key order is irrelevant. Event order, count, identity, kind and payload all matter. This narrow format relies on a closed vocabulary. It is not a wire protocol.
