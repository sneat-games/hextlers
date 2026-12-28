---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Gameplay pack composition

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/rule-composition?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/rule-composition?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/rule-composition?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/rule-composition?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Resolve public gameplay packs and discover the actions they provide.

## Problem

A creator should be able to replace a published rule in a new match and let a player inspect the change without editing the host. A player should know which rule produced the decision.

## Behavior

#### REQ: contract

[The rule contract](../../../docs/decisions.md#rule-contract) applies to all gameplay. Use a public manifest with pack identity, exact revision, provided and required capabilities, rule and action identity, input vocabulary, event, metric, known decisions and optional explicit override. List required theorem names in the manifest. Each named proof must report exactly propext under the pinned Lean toolchain. Supply Specs Core acceptance criteria, Lean proofs, executable Starlark and a failing mutation test. Use one host and validator for every origin. The current format has one action per gameplay pack. The declaration checks use Guilds & Knights and Conquestor. Standard is also in the catalogue and uses Guilds & Knights as its development provider in both presets. Conquestor is optional. Keep the metadata-only provider and example override in testdata. Reject both in the normal CLI. Add their files to an isolated build for testing.

#### REQ: resolve

Resolve the complete selected set from trusted metadata before running any policy. Each capability has exactly one provider at the exact required revision. Reject duplicate pack IDs, unsatisfied or ambiguous capabilities and dependency cycles. Choose the lexicographically first ready pack at each step. Fingerprint the exact manifest, Starlark and Lean bytes with unambiguous length boundaries. Reject stale copies during validation. A replacement must target an original rule by stable ID, preserve its public action contract and depend on the target. Require identical action name, ordered input domains, accept code, ordered refusal list, event kind and metric. Reject implicit collisions, missing targets, duplicate rule IDs, incompatible replacements, competing overrides or chains. No fallback on error. Keep the resolved selection immutable for its lifetime. Expose ordered pack revisions and content fingerprints and the winning rule for each action. These pins describe this build and are not an archive.

#### REQ: discovery

List the selected actions. For an action and valid facts, derive availability and the first reason from the same pure transition as execution. Discovery never commits an event or consumes the caller's slot. Return no action if absent. Execution of an absent action fails. Events name the actual rule, including overrides. Keep the engine directory byte-identical to M1. No gameplay policy in Go, CLI or resolution code.

## Acceptance Criteria

### AC: compatibility

**Given** a pack set, **when** its input order changes, **then** the canonical pins and actions or error text are identical. Exercise alternative providers, missing, duplicate and incompatible providers, duplicate packs, cycles and all override conflicts before any Starlark runs.

### AC: parity

**Given** two game packs and one test-only gameplay fixture, **when** checked independently against Lean, **then** discovery and execution agree across all 72 base attacks, 72 overridden attacks and 168 development fixtures. Each pack must fail a semantic mutation. Broken citations or missing proof evidence must fail validation.

### AC: journey

**Given** a trusted checkout, **when** a player uses the CLI to develop a knight and inspect and attempt attacks, **then** the selected pack controls the result, repeated inspection changes nothing, removing the test override restores the base result and removing Conquestor removes the attack. Invalid sets exit non-zero with stderr only. Bare validate reports the attack rule only. Use validate all on both selections in CI. Each returns a report per action with 72 attack and 168 development cases. The second runs the same development rule, so 312 distinct transitions are checked across both builds. Remove a required theorem to prove the gate fails.

## Dependencies

- conquestor-attack

## Open Questions

How should publishing preserve historical bundles and support multiple actions or chains? Loading arbitrary packages is not supported yet.

---
*This document follows the https://specscore.org/feature-specification*
