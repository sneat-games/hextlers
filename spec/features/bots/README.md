---
format: https://specscore.org/feature-specification
status: Draft
---

# Feature: Starlark bots and decision pacing

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/bots?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/bots?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/bots?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/bots?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Give each bot a dedicated repository and run bounded Starlark decisions at least one second apart.

## Problem

A player offers a trade. A bot can wait, reconsider the offer as the table changes, or choose another legal operation without reacting at machine speed.

## Behavior

#### REQ: policy

Every bot makes its decisions in one Starlark script shared across all supported levels maintained in its own dedicated GitHub repository, one bot per repository. Require hextlers-bot-{id} as the repository name for each bot. First-party bot repositories must include Specs Core requirements, acceptance criteria, a Lean model with relevant decision properties, executable examples and conformance tests. For community bots Lean and Specs Core are recommended and optional. This exception covers strategy only. Every gameplay rule still follows D6 regardless of its author.

Provide a bot only its seat's permitted view and the same discovered legal actions as other players. No board mutation, system time, arbitrary network access, hidden opponent state or unrecorded randomness. Pin the script and version for the seat activation. The authority rechecks a proposed action on current state. Record bot choices, including waits, rejected proposals, discarded operations and their consumed random draws, against logical ticks for reproducible replay. Use the audited game RNG for any random choice.

#### REQ: shared-runtime

Run authored and embedded strategies through the same bounded Starlark runtime with any compatible rule selection. Keep the last successful position frozen between operations. Give state-changing operations detached working state and publish it only on success. Preserve canonical replay semantics, including object key order, arrays and numeric types, and the existing JSON contract for saved positions and public responses. The trusted local simulator accepts a strategy file with one or more extensions, with either bank or peer trading.

Reuse unchanged integer arrays at the same place in consecutive committed positions. A decision can read the frozen board directly when its adapter and price hooks only read those fields. Preserve writable scratch for the player view, custom adapters and rule callbacks. Isolate temporary storage per invocation, clear it before reuse, and support larger layouts without truncation. Reuse indexed board rows within a call only while the same rows occupy the same indices. Always check the chosen action against the current rules and resources.

#### REQ: map-projection

The host may reuse public vertex income across decisions for the same seat in a live session. Keep a bounded cache of up to four seat projections in memory. Each projection records the public production contributed by the tiles touching each vertex. Start a new projection for a different seat when its entry is absent. Start and restore with an empty cache. Forks may share immutable entries and publish their replacements independently.

A road or knight action leaves vertex income reusable while the public tile inputs remain the same. A change to a tile's resource, number, commodity eligibility, robber blockage or corners refreshes the affected vertices when the bot next uses the board. Include both the old and new corners when the tile layout changes. A different number of tiles or vertices rebuilds the projection. Use the original full projection for layouts beyond the cache's supported shape.

Give each decision fresh, detached lists with the same values, types and order as a full projection. Store only public tile facts and vertex income in this cache. Keep it outside committed positions and replay. Publish cache updates after successful decisions.

#### REQ: selection

The host lists available bots. A player chooses a bot and, when supported, its difficulty level. Changing level does not change the script. Hide the level control when the bot declares no difficulty. A bot can independently declare optional strategy parameters such as risk appetite or aggression. A skilled bot can be cautious or aggressive.

For the first implementation use an inclusive integer range, a default and optional names for some or all values. Require a stable unique parameter ID, a readable label, ordered JavaScript-safe integer bounds and an in-range default. Use canonical base-ten integer keys for names, without leading zeroes, plus signs or negative zero. Treat difficulty as an optional dedicated setting with the same shape. Show numeric values for unnamed levels. If there is only one possible value, show it as fixed. For large ranges use a bounded numeric control. Reject invalid declarations, duplicate IDs, out-of-range name keys, unknown inputs, non-integers and out-of-range selections. Never silently clamp a value. Use declared defaults for omitted values. Resolve settings before the first decision of each seat activation, including replacements. Record the authorised chooser and activation tick. Bind settings to the selected script revision and pass them as immutable data. Record resolved numbers for replay independently of display names. Configuration cannot grant extra operations, hidden data or different rules.

Example declarations for a hypothetical bot

```json
{
  "level": {"label":"Difficulty", "min":1, "max":3, "default":2, "names":{"1":"Novice","2":"Regular","3":"Expert"}},
  "parameters": [
    {"id":"risk", "label":"Risk appetite", "min":0, "max":4, "default":2, "names":{"0":"Cautious","4":"Daring"}},
    {"id":"aggression", "label":"Aggression", "min":1, "max":5, "default":3}
  ]
}
```

#### REQ: cadence

In live play use an authoritative monotonic clock per match seat. A bot change cannot reset its cooldown. At most one decision may start per second and it can propose at most one operation. Also enforce at least 1,000 ms between actual submitted operations by the same bot, even across turn boundaries, retries or trade updates. Never overlap invocations. A wait or rejected choice consumes the decision opportunity. A later invocation takes a fresh snapshot. Coalesce missed ticks without a catch-up burst. Discard an early operation and take a fresh decision at the next eligible tick. Never hold it for later submission. Preserve cooldown across restarts. Wait a full interval after recovery if elapsed time is unknown. A pause must not accumulate credits. This is a minimum interval, distinct from an execution time budget.

An outstanding trade does not force the bot to keep trading. On the next eligible tick it may keep waiting, accept or decline a current offer, withdraw its own offer, or choose another legal action permitted by the turn and trade rules. Never queue a second implicit operation. Independent bots have independent limits. Offline simulation and replay use the same timing semantics on a logical clock.

#### REQ: safe-move

A bot without a usable decision never stops a live game. That covers an error in its script, the step limit and a move or trade that the rules refuse. The host then plays the safe move for that seat: an invited seat declines, a seat with an open offer withdraws it, and any other seat takes the first legal choice, as on a timeout. Log the failure. A simulation reports it instead, so that a broken strategy is found.

## Dependencies

- rule-composition

## Acceptance Criteria

### AC: selection

**Given** a fixed bot and a configurable bot, **when** a player switches between them, **then** show only declared settings and clear values from the previous bot. Verify unnamed values and both endpoints, a customised expert with low risk and high aggression, default resolution, malformed declarations, tampered submissions, a single script across levels and an exact replay of the selected configuration.

### AC: pacing

**Given** a bot evaluated at time zero with an open trade, **when** the offer changes at 400 ms and the host ticks at 999 and 1,000 ms, **then** there is no early invocation and the next decision sees the updated offer. Allow one operation, including choosing a different legal action. If the previous operation was submitted at 150 ms, discard any proposed operation at 1,000 ms and require a fresh eligible decision before submitting again. Reject stale actions. Test a long evaluation, a rejected command, two bots, a ten-second pause and clock rollback. Verify no overlaps, catch-up bursts or second operation from one result.

### AC: authorship

**Given** a candidate bot, **when** registered for play, **then** require a unique repository, pinned Starlark entry point and controlled capabilities. Refuse a first-party bot missing formal or Specs Core evidence. Permit a community strategy without these optional artefacts subject to the same runtime restrictions. Compare two replays of a fixture and check hidden information stays unavailable.

### AC: shared-runtime

**Given** a custom strategy with Farm and Storm Ports, **when** the same seeded game runs through the shared runtime and the JSON reference runner, **then** decisions, committed positions, draws, trades and rule events agree after each action in both trading modes. Full player views expose the same menu, market restrictions and rule statistics. Unsupported or cyclic values fail without changing the last committed position or random stream.

**Given** four trading bots playing Guilds & Knights with seeds 5 through 8, **when** the runtime reuses board data, **then** the ordered decisions match the recorded transcripts of the previous release and of the current one. A promoted knight changes its own site while unchanged rows remain shared. Editing a trade view, replacing a row or advancing a concurrent fork cannot change an earlier position or a sibling game.

### AC: safe-move

**Given** a bot that uses up its steps on every decision, **when** a live table plays on, **then** placement and ten turns go by with safe moves. As an invited seat it declines, and with an open offer it withdraws the offer. The same bot makes a simulation return the error.

### AC: map-projection

**Given** a cached map, **when** a road is built, a knight moves, or the robber is placed or moved, **then** the next decision reuses all unchanged vertex incomes and matches a full recomputation. Verify number swaps, terrain, commodity and corner changes, a different seat, oversized layouts, restore and forked sessions. A custom strategy can edit the lists in its projection without changing a later projection.

## Open Questions

Scout demonstrates local play. How should it evaluate army positioning and change an outstanding offer? Bidirectional trading remains open.

---
*This document follows the https://specscore.org/feature-specification*
