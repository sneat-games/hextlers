---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: House rules

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/house-rules?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/house-rules?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/house-rules?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/house-rules?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Play with a rule from a folder. The game asks it questions, applies the answers and records what the rule did.

## Problem

A player has a rule for their own table. Today a game can use only the packs that were built into it, and Standard names each of them. A new rule needs a change in the engine.

## Behavior

A house rule is a pack that requires `match.house-rules@1`. It changes nothing by itself. [Standard asks it](../local-match/README.md#req-house-rules) and applies the answer. The rule never sees the match, a hand or another rule.

#### REQ: load

Compile each rule by itself, without files, network, clock, loader or host values. Its manifest lists the moments it answers under `records`. For each of them the policy defines a function with that name and one argument. Refuse a missing function before the game starts and name the rule and the function. Limit the steps of every call. A rule that fails, answers wrongly or takes too many steps ends the command with an error and leaves the match as it was.

#### REQ: isolation

Some built-in packs receive the whole match, hands included: Standard, Guilds & Knights, Conquestor, Farm and Iron World. A house rule must not take the ID or the action name of one, override another rule or declare progress cards. Refuse such a manifest before running any of its code.

#### REQ: answers

The proof covers the rule's decision, but the game acts on its answer. So the Lean model also prints the answer for no roll and for every roll from 2 to 12: `ask ports 7|closed` and the reason, or `ask ports 6|open`. Compare each with the policy. Compile and call the rule for this check exactly as in a game, so that a rule cannot pass the one and fail the other.

#### REQ: labels

For every moment the manifest gives two labels in the author's words: `event` for the log and `stat` for the final statistics. Each is one line of 1 to 40 printable characters, without spaces at the ends. Refuse a pack with a missing or unknown moment, and refuse labels on a pack that is not a house rule. Labels are text from a stranger. Escape them wherever they are shown.

#### REQ: folders

`hextler play` and `hextler simulate` take `-extension` with a folder, once for each extension. Use the folder in place of a built-in pack with the same ID. Refuse two folders with the same ID and any pack that the game cannot use. `play` never runs Lean. `simulate` first compares every folder with its Lean model, so use it only for folders you trust. Read each file once, so that the checked rule is the one that plays. Report the revision and SHA-256 digest of every pack.

#### REQ: shared

A game can use a rule from a stranger without running the author's code in the match. Read it first: accept a manifest of at most 16 KB and a policy of at most 32 KB that need nothing but the local match and house rules. Ask the rule once for no roll and once for every roll from 2 to 12, the only facts it can be given. Keep its ID, revision, labels and these answers, and drop the code. The step limit bounds neither memory nor one huge calculation, so the host reads the rule where it can end it, such as a separate worker with a memory limit.

Check the answers again when a match starts, because they can come from a saved file. Then write a policy that only repeats them. The game is the same as with the author's policy, except for that ID. Refuse at reading everything that a match would refuse later, also an answer that Standard does not accept as one plain line. A match takes one shared rule and asks it after the bundled ones. There its ID starts with `shared/`, so it never appears as a bundled rule. Reading never runs Lean, so say that the rule is not checked.

#### REQ: record

Show the latest 16 events to every seat, with the turn, the seat whose turn it was, the rule and its label. Show for each rule and seat the counted turns and in how many of them the seat held a port. Both come from [what Standard recorded](../local-match/README.md#req-rule-events), never from the rule. A game without house rules has none of these fields. The terminal prints each event once, after the decision that led to it, and writes out control characters from a rule instead of sending them. Further lines of an error are indented. The final report contains the counts. Keep them in the game. Nothing is sent anywhere.

#### REQ: official

Reviewed house rules are bundled like other [public extensions](../public-extensions/README.md). A host starts a match with their IDs. Refuse an unknown ID, a pack that is not a house rule and the same ID twice.

Online rooms play the pinned rules only and accept no house rule yet.

## Acceptance Criteria

### AC: load

**Given** a policy that is empty, has a syntax error, loads a file, takes no argument, asks for hands, answers with a number or loops for ever, **when** a game starts or the question is asked, **then** each is refused with a message that names the cause.

### AC: labels

**Given** labels that are empty, padded, longer than 40 characters, on two lines or that contain a hidden character, an unknown moment, or labels without the capability, **when** reading the manifest, **then** each is refused. Letters outside English are accepted.

### AC: official

**Given** Storm Ports by its ID together with Farm, **when** a match starts, **then** its state names the rule and has its counts. **Given** the ID of Farm, an unknown ID, two IDs in one text or the same ID twice, **when** starting, **then** it is refused.

### AC: isolation

**Given** a house rule whose action is called `farm` or `standard`, whose ID is `conquestor` or that overrides Farm, **when** reading its manifest, **then** it is refused.

### AC: terminal

**Given** games that stop after 20, 30 or 40 decisions or at the end, **when** played in the terminal, **then** the number of printed events equals the final counts. **Given** a message with an escape sequence, **when** printed, **then** the terminal shows its code and is not controlled by it.

### AC: shared

**Given** Storm Ports as a pack and as answers, **when** both play a game with the same dice, **then** every position is the same apart from the ID of the rule. **Given** a rule that is too large, needs Conquestor, has no function, loads a file, never ends or answers with a number, an empty text or two lines, **when** read, **then** it is refused with the cause. **Given** any character that a reason may contain, **when** Standard checks it, **then** it is accepted. **Given** saved answers with the ID of Farm, a missing answer, a long text or a control character, **when** a match starts, **then** it is refused. Text that looks like code stays text.

### AC: folders

**Given** Storm Ports and Farm in two folders, **when** opened together, **then** both are active. **Given** a copy of Storm Ports that closes ports on an eight, **when** opened for play, **then** it plays. **When** checked, **then** the check names the pack and the first case that differs from Lean, also when only the answer to the game is wrong.

### AC: record

**Given** seeded games between Scouts with Storm Ports, alone, with Farm and in Guilds & Knights, **when** an onlooker counts from the public board which seat rolled a seven and whether it held a port, **then** the game's counts and events are the same.

### AC: bot-games

**Given** seeded games without the rule and with it, **when** they are played to the end, **then** only the first quote port prices on a seven, both quote them on other rolls, and no bank trade beats the quoted price.

## Open Questions

- Which questions come next? The [tutorials](../../ideas/community-extensions.md#tutorials-define-what-must-work) decide.

---
*This document follows the https://specscore.org/feature-specification*
