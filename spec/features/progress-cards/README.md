---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Progress cards

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/progress-cards?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/progress-cards?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/progress-cards?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/progress-cards?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Declare card quantities, timing and rule bindings in extension manifests. Draw and play three progress decks in placed Guilds & Knights games.

## Problem

An extension author needs a way to define the cards a pack contributes without changing the engine or running code from an unpublished pack.

A player who invests in city improvements needs a choice of useful cards throughout a match, with private hands and a way to resolve decisions involving other seats.

## Behavior

#### REQ: progress-cards

An author can [declare progress cards](../../../docs/progress-card-authoring.md) in a gameplay pack. Bind every declaration to that pack's own action and Specs Core rule. Use a pack-qualified card ID. Require unique local IDs, a deck, display name, positive copy count and timing. Accept at most 64 types per pack and 99 copies per type. Reject ambiguous fields. Expose only declarations of winning providers, ordered by action then manifest order. A replacement can declare its own cards. Never inherit cards from a replaced rule.

Provide a local declaration check for a new pack directory. Confirm a directory before opening it and recheck identity before reading. Read only bounded, regular manifest and source files. Reject links and embedded pack ID collisions. Require matching Specs Core references in Lean and Starlark. Do not execute, install, or select author code. List local card IDs absent from every action input domain. Explicitly report that rule ownership, dependency resolution and behavior have not been verified. Drawing and playing require a reviewed rule implementation under [the rule contract](../../../docs/decisions.md#rule-contract).

#### REQ: card-read-scopes

Every card enabled by a scoped profile declares the information its policy needs in each phase. Built-in and independently authored packs use the same contract. The winning provider's pinned Starlark source contains a literal `CARD_REQUIREMENTS` mapping from manifest card IDs to phase IDs, and from each phase ID to a list of distinct `scope:domain` tokens. A phase with no reads declares an empty list. Reject undeclared cards and phases before reading state. Preserve the historical behavior of receipts bound to earlier profiles and their original pins.

Use the [named authoring domains](../../../docs/progress-card-authoring.md#declare-card-reads). Public facts have no private payload. An extension may declare public facts under its own pack namespace. The actor is the seat that started the effect; a responder is the seat authorized for the current response. A target is a seat the authority resolved from a legal choice, or from the rule's authorized public selection, for this command and phase. Naming a seat in the input alone grants no permission. A selection phase that only lists public rivals does not read their private inventories. A later phase that takes an item from the selected rival can read that rival's inventory and the actor's when the policy needs both. The server scope covers specific authority data such as the phase-resolved deck. It grants no complete state, all-seat hand list or arbitrary deck selector.

The provider's `card_effect(card, phase, command, read)` receives the vetted phase input as detached data and obtains other facts through the authority's lazy read capability. Before requesting data from its source, check the selected declaration and scope the request to the current subject. A denial fails the operation. Result handling checks proposed changes and limits viewer disclosure to the current authorized choice. Server data and private facts read by the policy require that separate projection check.

The offline declaration checker inspects only literals. A separate conformance command for pack authors executes the actual card policy with the same guard and a fixture-backed data source. It compares observed policy results with author-provided expectations, requires exercised phases and reports unused declared needs across the fixtures. This evidence covers the executed paths. It does not activate a pack or prove that a match applies its results correctly.

#### REQ: rain-signal

The [isolated author example](../../../cmd/hextler/testdata/rain-signals/manifest.json) declares three Cloud Call copies for the action phase and one Clear Skies copy before rolling. Given a ready slot and the matching phase, the example signals the selected card, emits one `weather.signalled` event and increments `weather.signals` once. Reject other phases without consuming the slot. A spent slot stays spent. This fixture models permission only and never enters a match.

## Dependencies

- rule-composition

## Acceptance Criteria

### AC: progress-cards

**Given** a local pack directory, **when** its author checks the declarations, **then** the CLI prints the qualified IDs, counts, timing and declared action and rule. Require exact filename case even on a case-insensitive filesystem. Reject duplicate keys, aliases, unsupported timing, bad quantities, a missing or misattributed source, a rule overriding itself and a pack that shadows a bundled ID. A successful check alone cannot activate a card. Reordering selected providers must leave the description unchanged. Changing a quantity must change the pack fingerprint. Test replacements both with and without their own declarations.

### AC: card-read-scopes

**Given** a separately authored card pack and cases using its actual policy, **when** its author checks the scoped reads, **then** a public selection phase reads only public facts and a private phase reads only the named domains of its permitted subjects. An injected attempt to read any undeclared domain or an unselected seat fails before the data source receives it, even when the fixture contains the private data. An injected declaration always unused by the exercised cases also fails. Include a rule refusal, a phase with no reads and a changed result. Static lint rejects dynamic or ambiguous declarations without executing the source. Run the same tests and guard for bundled and reviewed replacement packs.

### AC: rain-signal

**Given** both example cards, **when** checking both phases and both slot states, **then** Lean and Starlark outcomes agree in all eight cases. Only two succeed. Changing a declared phase or allowing the wrong phase must fail the example check.

## Open Questions

How should a future reviewed profile combine multiple independently authored contributions to the same deck? The first playable profile resolves one winning Guilds & Knights provider.

---
*This document follows the https://specscore.org/feature-specification*
