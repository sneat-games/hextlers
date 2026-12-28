---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Test-only settlement override

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/override-example?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/override-example?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/override-example?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/override-example?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Exercise an explicit override in an isolated test catalogue. This fixture is excluded from the game.

## Problem

A creator wants a knight to learn that an upgrade is necessary before moving toward a distant settlement. The current pack reports distance first. Neither decision should allow the attack.

## Behavior

#### REQ: declare

In a temporary build only, override [conquestor-attack#req:declare](../conquestor-attack/README.md#req-declare) for the attack action. Preserve its inputs, eligibility, outcome shape and metric. Use the first matching row.

| Condition | Decision |
| --- | --- |
| Slot spent | spent |
| Own structure | own |
| Settlement and level below two | level |
| Distant | distant |
| Metropolis | protected |
| City and level below three | level |
| Otherwise | declared |

Every accepted attack requires a knight at least one level higher than the habitation. Successful attack.declared events name override-example#req:declare and count toward conquestor.declarations in this selection.

## Acceptance Criteria

### AC: settlement

**Given** both selections, **when** all 72 inputs are compared, **then** only `1 settlement distant enemy ready` changes from distant to level. Totals are 36 spent, 18 own, 8 distant, 3 protected, 4 level and 3 declared. No level-one knight can declare an attack. Prove the level requirement, changed refusal and city restriction in Lean. Check discovery, the original restoration and the winning rule on every event. Fail mutants that allow a level-one attack or revert the precedence.

## Dependencies

- rule-composition
- conquestor-attack

## Open Questions

Which reason helps players plan a turn? This example makes no product choice.

---
*This document follows the https://specscore.org/feature-specification*
