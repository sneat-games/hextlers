# Decisions

## Rule contract

Every gameplay rule uses the same public pack interface, including the official ones. An official pack gets no private shortcut, so it always works as an example for creators.

Each rule needs:

- a stable requirement and acceptance criteria in [`spec/`](../spec/README.md);
- a Lean 4 model with proofs;
- a Starlark policy;
- a manifest that lists its actions, facts, refusals and event;
- automated checks that the policy and the model agree.

A replacement rule names the requirement it replaces and needs the same evidence. A change to gameplay that is presented as a theme is still a gameplay rule.

Go code handles what every match needs: input limits, whole-or-nothing changes, privacy and event recording. Costs, thresholds, timing and eligibility belong in packs. A pack cannot override the safety checks.

## Fixed selection

Packs are chosen before a match starts and do not change during it. Conflicts and missing providers stop the match from starting. The chosen files have a fingerprint, so a saved match can be reopened with the same rules.

## Extension ownership

Each extension has its own public repository named `hextlers-ext-{id}`. Creators keep theirs under their own account. This repository holds reviewed, pinned copies of the official packs.

## Bots

Each bot is one Starlark script in its own repository, named `hextlers-bot-{id}`. A bot sees only what its seat may see. Playing style is separate from skill.
