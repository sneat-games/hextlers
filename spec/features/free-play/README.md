---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Match play

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/free-play?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/free-play?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/free-play?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/free-play?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Run a complete match from the selected packs.

## Problem

Packs define single rules. Players and extension authors need those rules to work together through a whole match.

## Behavior

#### REQ: play

Start Standard or Guilds & Knights for two to four seats, each held by a person or a bot. Conquestor, Farm and Iron World are optional in both. The scheduled seat acts until it wins, ends its turn or runs out of time. Rebuild the legal menu before accepting a move, and reject anything not on it. A rejected move changes nothing.

#### REQ: earlier-rules

A saved game or a replay records menu positions, so it continues only under the rules it started with. When a release changes a menu or an effect, keep the released sources of Standard, Guilds & Knights, Conquestor, the adapter and the Scout, and open games of that release with them. A new game always uses the current rules.

#### REQ: defense

After a seven, use Standard's discard count, order and menu. In Iron World, pay all iron income, including linked farms, before working out any discard, and never pay it twice. Stop normal play until every affected seat has discarded. Losing a walled city removes its wall and protection before the next action.

#### REQ: terrain

Both presets have four forests, four pastures, four grain fields, three brick hills, three stone mountains and one desert. The desert pays nothing and cannot hold a farm. Iron World replaces only the desert, with an iron mountain that produces on seven. Site and road numbers stay the same. The selected packs supply every price and payout.

## Acceptance Criteria

### AC: start

**Given** two to four seats, **when** placing, **then** homes and roads follow seat order out and back. For four seats that is 1, 2, 3, 4, 4, 3, 2, 1. Reject early rolls and roads that do not touch the new home.

### AC: corners

**Given** an opening island, **when** reading its layout, **then** its 19 hexes have 54 corners and 72 road edges. Every home and knight is on a corner, and every road joins two neighbouring corners of one hex.

### AC: island

**Given** each preset, **when** choosing where the desert or iron goes, **then** it can be random, in the centre, at a tip, or replaced by a base resource. Check terrain totals, numbers and city production, and reject conflicting choices.

### AC: economy

**Given** any mix of extensions, **when** building and producing, **then** each price is paid once, each payout goes to the current owner, and a disabled extension neither charges nor pays. A provider missing a required function is rejected before play.

### AC: guilds

**Given** Guilds & Knights, **when** placing, producing and spending, **then** the opening grants no commodity, goods are spent once and a metropolis can be reached.

### AC: defense

**Given** a seven, **when** seats hold more than their limit, **then** each discards the right number after all iron income is paid, with no further income. Walls raise the limit. Only the discarded cards leave a hand.

### AC: siege

**Given** a guarded city of strength three, **when** two adjacent level-two knights attack, **then** four beats three. A tie fails. Ignore knights that are distant or not connected.

### AC: knights

**Given** whole games between bots with and without Conquestor, **when** checking the board after every action, **then** a knight appears only at a corner outside, no home holds a knight without Conquestor, and with it no knight enters a full home. Knights disappear only through a battle, a card or a displacement that leaves no free corner. **When** a knight chases the robber, **then** only its readiness changes until the player chooses the new tile, and the same turn goes on after the theft.

### AC: earlier-rules

**Given** eight whole games recorded by each of the two previous releases, with every rule pack among them, **when** replaying them under their rules, **then** every decision and every complete state is the same.

### AC: privacy

**Given** a progress-card match, **when** the window before a roll opens, **then** every seat gets the same time whatever it holds, and only the entitled seat sees its legal card actions.

### AC: offline

**Given** any supported combination of packs, **when** bots play it with no network, **then** the match finishes and its replay gives the same result. Altered evidence is rejected.

## Open Questions

How should these parameters change after balance trials?

---
*This document follows the https://specscore.org/feature-specification*
