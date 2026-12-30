---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Trading

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/trading?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/trading?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/trading?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/trading?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Exchange resources and commodities with the bank or other players. Control ports to earn better bank rates.

## Problem

I want to upgrade a settlement but lack one stone. I need to compare a guaranteed bank quote with offers from other seats, keep my intended location private and return to it after trading.

In local play, the exchange icon opens a private draft after the roll, including when you lack wood. A Trade track improvement spends cloth and is a separate action. The prior fixed exchange is retired in new games. Old receipts require their original build.

## Behavior

#### REQ: ports

A port labels a coastal edge. Its two endpoint intersections confer access independently on the current owner of a settlement, city or metropolis there. A road, knight, nearby inland building or rival building alone gives no access. Show the rate and the eligible payment on the map, including a text alternative. Recompute from the current buildings when quoting and committing, including after conquest. Multiple eligible ports never stack.

| What the active player controls | Pay for one different card |
|---|---|
| A **2:1** port matching the kind given | Two identical cards of that kind |
| A **3:1** port without a matching specialist | Three identical cards of one enabled kind |
| Neither | Four identical cards at the default rate |

Use the best applicable rate. With both ports a wood specialist takes two wood for stone. Buying wood with stone takes three stone unless a stone specialist also applies. The wanted card cannot grant the discount. A port does not dictate prices between players.

#### REQ: bank

The living active player can exchange one or more whole lots of the same exchange after rolling and before the turn ends. Reject underpayment, overpayment, fractional quantities, mixed requests, mixed payments, identical kinds and disabled cards. Multiply the rate by the quantity requested. When exactly one payment kind covers an unpaired request, show the full price and allow immediate purchase with a single tap. Both counts must fit the 99-card limit. The local economy has unlimited bank supply like its tile production. Resources and commodities enabled in this game qualify. Action cards never do. All enabled cards qualify for a general port. Specialist ports name a resource.

#### REQ: players

Invite one or more eligible players at once. Either side of an invitation can specify 1–99 of Any card instead of a fixed basket. Require an exact reply and a final confirmation before settling. Each exact basket contains 0–99 of each enabled kind, at least one card overall and no kind appearing on both sides. Check only the sender's funds on offer and only the responder's on reply. A recipient can pass, agree or counter once, in the recipient's own perspective. A counter binds that partner to the revised terms alone. A pass closes a response. Only the active player can settle one response. Recheck both balances against those exact terms. Settling closes every other response. The active player can withdraw the whole offer.

Allow three published proposals, including withdrawn proposals, and one completed negotiated deal per distinct opponent per active turn. Reset both limits on rotation. Bank trades can repeat because each consumes more cards than it returns. Scout starts with a modest offer and can improve the terms when no acceptable reply arrives. Stop raising the offer at the proposal limit or when the bank is as cheap.

Apply the [bot schedule](../bots/README.md) to trade decisions, including waiting, acceptance, changing a quote or withdrawing. There is no instant extra invocation on a counteroffer. No operation reads opponents’ private inventories. The authority evaluates both sides and returns a neutral unavailable result to others on failure. Never broadcast underlying inventory changes or internal revision numbers. Explicit terms go only to the participants until settlement. Completed trades identify the parties and exchanged lots in the public log. Count volume and partners once per completion.

Terminal play waits at the human's prompt for a reply. All-Scout simulations service invitees and resolve offers in order without timing delays.

#### REQ: settle

The authority serialises commands. Bind proposals and consent to the match, turn, exact parties, ordered kinds and quantities and a fresh internal revision. Advance it for changes to terms, assent, eligibility, inventories, ports or turn. On acceptance bind consent to the resulting revision. Expiry, withdrawal, replacement, elimination and End turn invalidate the deal. Never restore an expired offer on reconnect. Check the current phase, authenticated caller, exact revision, enabled kinds, current price or assent, balances and partner limit before mutation. An invalid command changes nothing. A successful exchange commits both sides together, consumes assent, advances revision and records one event. The same command cannot commit twice.

Follow the match's turn timing. Only a completed exchange adds ten seconds to a continuing active turn. No time for edits, responses, failed submissions or cancellation. If expiry and confirmation coincide, expiry wins. Record ordered decisions and the active rule identity for deterministic replay. Always check the move again when it is submitted.

## Dependencies

- rule-composition

## Acceptance Criteria

### AC: ports

**Given** both port kinds in either order, **when** checking levels zero through three, each endpoint, wrong owners, a distant city, duplicate ports, razing and payment direction, **then** apply exactly 2, 3 or 4 as specified. Test the post-loss rate even if the old quote would have been affordable.

### AC: payments

**Given** one valid lot, **when** either party is short or terms differ from the legal price, **then** preserve the state. On player settlement conserve each kind and strictly decrease the active player's total for bank trades. Audit the proofs and compare complete projected transitions with Starlark using [the conformance test](trading_test.go).

### AC: negotiation

**Given** a player exchange, **when** terms, phase, parties, funds, revision or consent change, **then** reject stale submissions. Check self-trade, inactive seats, elimination, absent assent, altered terms, duplicate commitment and a fresh reverse deal with the same partner. Test a new turn separately. The model checks supplied turn-local history. Test reset in the host.

## Open Questions

Playtest the three-offer and partner limits against longer turns. Would finite supply improve this economy enough to justify shortages and the risk that visible reserves expose individual hands? Should ports rotate in future seeded maps?

---
*This document follows the https://specscore.org/feature-specification*
