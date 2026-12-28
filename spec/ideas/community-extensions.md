---
format: https://specscore.org/idea-specification
status: Draft
---
# Idea: Community extensions

**Status:** Draft
**Date:** 2026-12-28
**Owner:** trakhimenok
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might we let someone describe a house rule in one sentence, play it a few minutes later, and share it as a public GitHub repository and one link?

## Context

Owner request, 2026-12-28:

> I want users to be able easily generate, publish, play, and share their own extension.

> it should be very smooth experience that encourage public repos creation on GitHub and links sharing

The work has two goals, in this order (owner, 2026-12-28):

1. **Develop the game ecosystem.** More rules, more creators, more games played.
2. **Promote the Sneat Dev ecosystem, first of all [SpecsCore](https://specscore.md).**

The pattern to match is [Retake](https://nodetool.ai/retake/#install). Its site gives one sentence to paste into a coding agent. The agent installs the tool, its skill and opens it.

**Today nobody outside this project can play their own rule.** The [Create page](https://hextlers.com/create/) offers a README draft and says that a personal fork won't load. Checked in the source on 2026-12-28:

| What a creator needs | Today |
| --- | --- |
| Load an extension from a folder or repository | Only the packs built into the program can be selected. |
| Add an action | Standard refuses any extra pack except Farm and Iron World, and names them in several places. |
| Use several bots | One script, Scout, plays every bot seat. |
| Meet an unfamiliar action | Scout stops with an error on an action it does not know. |
| See the new piece on the board | The board draws farms with code written for Farm. |
| Know why a move is refused | An extension can block a trade, but the player gets no reason. |
| Install the command-line tool | There is no release. It must be built with Go. |

The Create page's own example, closing ports after a seven, could block the trade today. The player would see the usual port price and then a failure without an explanation.

## Recommended Direction

Open the rules to outside extensions first, then make creating and sharing one short conversation. The skill comes after the open rules, because a skill cannot make a closed game load a new rule.

### The journey

1. **I open hextlers.com/create and type my rule.** *When a seven is rolled, ports close for the rest of that turn.* The page puts it into a sentence for my coding agent, with a Copy button.
2. **I paste it.** The agent installs the `hextler` tool and the skill. It asks me at most two questions about cases I did not think of, such as whether the normal four-for-one bank trade still works. It shows my rule back to me as short examples and I say yes.
3. **I wait.** The agent writes the specification, the rule and its Lean model, runs the checks and plays bot games. At each step I see in a few words what it is doing and why, with a link to learn more. I do nothing.
4. **My browser opens on a real game with my rule on.** After a seven the port shows *Closed this turn · Storm Ports*. I ask for changes in plain words and the game opens again.
5. **I say "publish it".** The agent shows the repository name, the account and that it will be public. I say yes once. I get a public repository and a link.
6. **I send the link to a friend.** The message shows the extension's name, its rule in one line and a picture. The friend taps it and reaches game setup with my rule on, without an account or an install.
7. **The friend finishes a game** and sees *Share this rule* and *Make your own version*. The second one starts this journey again from my extension.

### What to paste

> Install Hextlers from https://github.com/sneat-games/hextlers and help me make my own rule: *when a seven is rolled, ports close for the rest of that turn.*

Use this address only after `hextlers-go` has taken the name `hextlers`. The repository README starts with the same sentence.

### Two ways in

| | With an agent on your computer | From the browser |
| --- | --- | --- |
| Start | Paste the sentence | Press **Create on GitHub** |
| What happens | The tool and skill are installed. The repository is created at the end. | GitHub opens its new-repository form on our starter template, with the name and description filled in. |
| Then | Play and publish from the conversation | Open the new repository in any agent. It already contains the instructions. |

The starter template is a public repository, `sneat-games/hextlers-extension-template`. It is a small working extension with its specification, Lean model, examples, checks and a Play button. Its files live in this repository, and `hextler new` writes the same files, so the template and the tool cannot drift apart. GitHub documents links that choose a template and links that fill in a name, but does not show both together. Test that before the button ships.

### Links

| Purpose | Link |
| --- | --- |
| Share an extension | `https://hextlers.com/play/github.com/ana/hextlers-ext-storm-ports` |
| Fix a version | the same link with `@v1.2.0` or a commit at the end |
| Combine more | add `?ext=github.com/ben/hextlers-ext-tolls&bot=github.com/cy/hextlers-bot-raider` |
| Try a draft before publishing | `https://hextlers.com/play/#draft=…` |

**Use the path for published extensions.** Anyone can build the link by putting `hextlers.com/play/` before a GitHub address. The deciding reason is the preview. A chat app asks our server for the page, and the part after `#` never reaches a server. With `#ext=` every shared extension would show the same Hextlers card. A path lets each one show its own name, rule and picture.

**Use `#` for drafts**, because there the same property helps. The rule files are compressed into the link and never sent to us. Farm's manifest and rule fit in about 2,100 characters and Iron World's in about 900.

A link without a version follows the repository's default branch. The game shows the exact commit and stores it with the match, so a replay keeps its rules. *Share this rule* offers the latest version. *Share this game* fixes the commit.

### How a shared link loads

Our server downloads one archive of the repository from GitHub, takes only the named rule files, checks their size and shape, and places them in the page as data. A test with Farm took one request of 26 KB. The archive also names its exact commit, so no GitHub token is needed. The game page itself still makes no network requests. There is no database and no upload form.

- Extensions contain Starlark rules, text and small PNG or WebP pictures. They never contain JavaScript, HTML or SVG.
- Starlark has no access to the network, files or clock. It runs in the player's browser under the existing step limits. Test memory limits with hostile examples before release, and give the player a working Stop.
- Names and descriptions are length-limited and shown as text only. The current page builds parts of the screen from HTML strings, so this needs its own tests.
- The setup screen says *Made by ana on GitHub. Not checked by Hextlers.*
- Lean files from a shared repository are never run by our servers, the browser or `hextler play`.
- A short list in the site's source blocks repositories we have to take down.

### Lean without a big install

Creators should not have to install Lean. The full download is 638 MB.

| Where Lean runs | Use it for |
| --- | --- |
| **GitHub Actions in the creator's repository** | The default. The template includes it. Standard runners are free for public repositories and GitHub isolates the job. |
| **The creator's computer** | Optional, for a proof result before publishing. If Lean is present, `hextler check` uses it. Otherwise it can offer a smaller copy. A trimmed macOS copy came to 128 MB. It gave the same results as the full one for Farm and Standard, each in about 2 seconds. It works only for models that import nothing, so community models must import nothing. |
| **Our own checking service** | Later, for a *Verified* badge. A badge we stand behind needs a check we ran ourselves. The service would run strangers' code, so it needs isolation, limits and an owner. |
| **The public Lean website** | Do not use. We found no documented interface or permission for automated use. |

A new rule can be played before its proofs are checked. Until then it is a draft. The skill always writes the Lean model, and the repository's badge shows whether the proofs passed. Official packs keep the full [rule contract](../../docs/decisions.md#rule-contract).

### The command-line tool

| Command | Result |
| --- | --- |
| `hextler new storm-ports` | A working extension folder. Add `--bot` for a bot. |
| `hextler check` | Checks the files, examples, specification and Lean if available, then plays bot games to the end. Every failure names the file, the line and what to change. |
| `hextler play` | Starts a table in the terminal. Add `--browser` to open the same table on hextlers.com. |
| `hextler publish` | Runs the checks, asks once, creates the public repository, and prints the link and a ready-to-send message. |

`hextler play` takes any number of extensions and up to three bots (four with `--watch`), from folders, repositories or the built-in set:

```sh
hextler play \
  --ext ./storm-ports \
  --ext github.com/ben/hextlers-ext-tolls@v1.2.0 \
  --ext farm \
  --bot github.com/cy/hextlers-bot-raider \
  --bot scout
```

- You take the first seat and each `--bot` takes the next. Add `--watch` for a table of bots only.
- `--games 200 --seed 7` plays many games without a screen and reports wins, length, blocked moves and failures. This is also how a creator tests a combination.
- `--json` lets an agent read the table and choose moves.
- The tool prints the exact commit of everything it downloaded. It reads only the rule files and never runs anything else from a repository.

`hextler publish` uses the GitHub tool if it is signed in, and otherwise opens GitHub's form. It sets the repository's website to the play link, adds the `hextlers-extension` topic and puts a **Play** button at the top of the README. It never publishes without a yes to the exact name and account.

### Several extensions at one table

Extensions from different authors must combine without knowing about each other.

1. An extension reads the table and **returns the effects it wants**, such as *seat 2 gains one wood*. The game applies them. It cannot change the table directly. This also makes rules easier to model in Lean.
2. Each extension has its own private memory and its own action names. Two repositories with the same short name do not collide.
3. If any extension blocks a move, the move is blocked, and the player sees whose rule it was.
4. Extra income and price changes add up. A price never goes below zero.
5. Two extensions that replace the same rule or claim the same tile cannot start together. The message names both.
6. The order given by the player never changes the result.
7. A new action carries a label, a target, a picture and a rough value, so the board can show it and any bot can consider it.

Farm and Iron World move to this same interface. If official packs kept a private path, creators would hit limits we never notice.

### Tutorials define what must work

Each tutorial is one short page and one small public repository with a Play button. It starts with the sentence to paste and the finished game. The files and the reasons come after that, for those who want them. The interface is ready when all of them work without special handling, so they are its acceptance tests.

| # | Tutorial | Example rule | Works today |
| --- | --- | --- | --- |
| 1 | Change a price | Roads cost one wood less after your fifth road. | Partly. Fixed prices only. |
| 2 | Forbid a move | Ports close after a seven. | Partly. No reason is shown. |
| 3 | Change an existing rule | A player cannot be robbed twice in a row. | No. Robber choices never ask extensions. |
| 4 | Pay a bonus | Rolling a double gives everyone one resource of their choice. | No |
| 5 | Add a building | A watchtower on a road protects the two tiles beside it from the robber. | No. Only Farm can do this. |
| 6 | Add a piece that stands on a tile | A merchant on a tile gives its owner two-for-one trades in that resource. | No |
| 7 | Add a card | *Fair Wind*. Name, description, picture, number of copies, when it can be played and what it does. | No. Only the Guilds & Knights pack can supply playable cards, and they have no description or picture. |
| 8 | Add a way to score | Two points for holding the most ports. | No |
| 9 | Help the last player | The player with the fewest points draws one extra resource on a seven. | No |
| 10 | Write a bot | A bot that never trades with the leader. | No. Scout is the only bot. |

Release 1 to 4 first. They cover changing, blocking, replacing and rewarding. Then 10, then 5 and 6, then 7, 8 and 9. Factions already have [their own contribution guide](https://github.com/sneat-games/hextlers-ext-factions).

### Learning how it works

> it should be possible to create extension without knowing how it works but we probably should give links and ideas on how this works and educate how it is done and why it's done in this specific way

> yes on what is happening and why. Especially on writing specs, lean rules, starlark code, etc. With brief on what it is and why and learn more.

**Nothing has to be learned first, and every step explains itself as it happens.** A creator can go deeper or turn it down:

| Depth | Where | What it gives |
| --- | --- | --- |
| Brief, the default | While the agent works | At each step, what it is doing, what the thing is, why we do it and where to learn more. |
| Quiet | After *just build it* | Only questions, results and the game. |
| Their own rule, explained | `HOW-IT-WORKS.md` in the new repository | The agent follows this creator's rule from the sentence to the examples, code, proof and bot games, naming the real files. |
| The idea behind it | **How it works** on hextlers.com, linked from the Create page, every tutorial and *How this rule works* in the game | One rule followed through every step, with the reasons below and links to learn SpecsCore, Starlark and Lean properly. |

The brief for each step is written in the skill, so every agent says the same correct thing. The agent adds the creator's own rule to it. For Storm Ports:

| Step | What the creator reads | Learn more |
| --- | --- | --- |
| Specification | **Writing down your rule with examples.** A specification says what must happen before anyone writes code. SpecsCore keeps it in a form that people can read and tools can check. *Why:* your sentence did not say whether the four-for-one trade closes too. Now it does. | [SpecsCore](https://specscore.md) |
| Starlark | **Writing the rule the game will run.** Starlark is a small language that looks like Python. *Why:* it can make decisions about the game but cannot touch files or the network, so your friends can open it safely. | [Starlark](https://github.com/bazelbuild/starlark) |
| Lean | **Describing the same rule again, for a proof.** Lean is a language in which a computer checks mathematical proofs. *Why:* I want to be sure that ports open again on the next turn in every case the model covers, not only the ones we try. | [Lean](https://lean-lang.org) |
| Comparison | **Checking that both versions agree.** *Why:* the proof is about the Lean version and the game runs the Starlark one. If they differ, one of them is wrong. | How it works |
| Bot games | **Playing 200 games with bots.** *Why:* a correct rule can still make a game endless or unfair. | How it works |
| Publishing | **Putting your rule in a public repository.** *Why:* anyone can read the rule they are playing, and make their own version. | How it works |

Rules for these texts:

- At most three short sentences, shown when the step starts. The work never waits for the reader.
- Say what happened too, especially a catch. *The comparison found a mistake. My Starlark version kept ports closed for two turns. Fixed.* A real mistake teaches more than any description.
- Explain each idea fully once. When a step repeats, one line is enough.
- *Explain more* opens the file and walks through it. *Just build it* turns the briefs off.
- Never test people or make them read before they play.

The reasons to teach, each with an example from a real rule:

| What we do | Why |
| --- | --- |
| Agree on examples before writing code | "Ports close after a seven" does not say whether the four-for-one trade closes too. It is cheaper to notice that in a sentence than in a finished game. |
| Write the rule in Starlark | It can only decide things about the game. It cannot read files or use the network, so a friend can safely open a stranger's rule. |
| Describe it a second time in Lean | One person or agent writing one version can be wrong without noticing. Two separate versions that disagree show the mistake. Lean can also prove a statement for every case in its model, where a test tries only some. |
| Compare the two versions | A proof is about the Lean model, not the code that runs. The comparison connects them for the listed cases. We say this openly, because "proved" is easily read as "has no bugs". |
| Play bot games | Proofs do not show whether a rule is fun, fair or makes games endless. |
| Return effects instead of changing the table | Rules from people who never met can then work at the same table. |
| Publish in a public repository | Anyone can read the rule they are playing, improve it and credit its author. |
| Fix the exact version in a match | A saved game must not change because an author edited the rule later. |

### Skills

**Install one skill, `hextlers`, kept in `skills/hextlers/` in this repository.** People say "make me a Hextlers rule", not "run the Lean step", and one skill gives one thing to install and update. It opens a short guide only when it needs one:

| Guide | Used when |
| --- | --- |
| Shape the rule | Turning a sentence into examples, asking about gaps, and saying honestly when the game cannot do it yet |
| Write it | Specification, Starlark and Lean together, from the closest tutorial |
| Check and fix | Reading `hextler check`, never weakening an example or proof to get a pass |
| Play and balance | Opening the game, running bot games, explaining the numbers |
| Publish and share | Repository, link and message, always with a yes first |
| Write a bot | A bot instead of a rule |
| Explain | Answering *how* and *why* at the depth the person asked for, using their own rule |

If a rule cannot be made yet, the skill offers to open an issue that describes it. Those issues decide what the interface opens next.

### A page for AI agents

Yes, one: `https://hextlers.com/create/agent.md`. It is the skill file in plain Markdown, copied at release so there is one source. An agent that was only given the website can follow it without installing a skill. `https://hextlers.com/llms.txt` lists it with the rules and tutorials. People keep the Create page.

### How it spreads

Each step of making or playing an extension should show Hextlers to someone new.

1. **Every repository is a doorway.** Play button, website link and the shared GitHub topic are there from the first commit.
2. **Every link has its own card** with the rule in one line. "Ports close after a seven" is a better invitation than "play my game".
3. **Every finished game offers *Make your own version*.** This copies a sentence that starts from the extension just played and credits its author.
4. **The Extensions page shows a hand-picked shelf** and links to the GitHub topic for everything else. It needs no database and no scheduled job.
5. **Launch with the ten tutorials already playable**, each with a clip of about 20 seconds showing the sentence, then the game.
6. **Tell three groups three different things.** Board-game players: *play your house rule tonight*. People who use coding agents: *one sentence to a playable game*. The Lean and SpecsCore communities: *a small rule with a proof you can play*.
7. **Run a house-rule challenge.** One theme, a fixed closing date and the winner on the shelf.

Watch one number for each goal. For the game: extensions played by someone other than their author. For SpecsCore: extension creators who later use it in a repository that is not a Hextlers extension. Count from public repositories where possible, and otherwise only within the consent rules of the site and the [SpecsCore telemetry policy](https://specscore.md/cli/telemetry).

### How it promotes SpecsCore

**Making a game rule is a first SpecsCore project that takes minutes and ends in something to play.** Creators should meet SpecsCore because it helped them, not because we put a logo in their way.

| Moment | What the creator or player sees |
| --- | --- |
| Agreeing on the rule | The examples the agent shows for a yes *are* the SpecsCore acceptance criteria. The brief says so in one sentence, so the creator learns that they have just reviewed a specification. |
| A failed check | The message names the example that broke: *Example 2 says the four-for-one trade still works. Your rule blocks it.* |
| Game setup | **How this rule works** shows those same examples, with a link to the full specification. |
| The new repository | A small line in the README: *Rule specified with SpecsCore, proved in Lean.* The checks use the public [setup-specscore](https://github.com/specscore/setup-specscore) action. |
| After the first publish | One sentence, once: *You just wrote a tested specification. The same tool works for your own software.* It links to a SpecsCore start page and offers the plugin. |
| Tutorials | Each has three parts: *Make it*, *Look inside* and *Why it is done this way*. The last one shows a mistake that the specification or the proof caught. SpecsCore's own site gets the same story as *Learn SpecsCore by making a game rule*. |

- **The game wins when the goals conflict.** Nobody needs an account, a sign-in or any knowledge of SpecsCore to make, play or share a rule. Specifications open on GitHub, which shows them to everyone.
- The installer adds the `specscore` tool because the checks need it. It offers the SpecsCore plugin and never installs it silently.
- Mention another Sneat Dev tool only where this work really uses it. A list of our products in every creator's repository would look like advertising, and people would delete it.
- Creators may remove the README line. The specification stays because the checks use it.
- The SpecsCore marketplace lists the Hextlers skill as a worked example, which also brings its users to the game.

### SpecsCore Studio: not yet

> Specs Core Studio is a bit left behind. Don't promote it yet.

Creators and players see no Studio links for now. The `specscore` checks add a row of Studio links to every specification and fail without it, so the starter template sets `studio: null` in `specscore.yaml`. A test with version 0.68.1 passed with the links removed. Extensions already published keep theirs until the owner decides otherwise.

**Studio could be useful in one place first: a readable page for one rule.** GitHub shows the specification, the Starlark rule and the Lean model as three separate files. Studio could show each example beside the code that plays it and the proof that covers it, with the result of the latest check. That is the clearest way to teach why this method works, and GitHub cannot do it. Editing in the browser comes later, because agents already cover it.

| Needed before we link to it | Today |
| --- | --- |
| A public specification opens without signing in | Farm's page asks for a GitHub sign-in (checked on 2026-12-28) |
| It keeps working when many visitors arrive | Specifications are read through GitHub's interface, which limits visitors who are not signed in. Read public files directly instead, as the app already does for pictures. |
| Each example sits beside its code and proof | Not built. The `specscore:implements` and `specscore:formalizes` comments already contain the connections. |
| The page shows the version being played | A link must accept a commit or version, matching the play link |
| It reads well on a phone and has a **Play** button | Not checked |
| The Explore, Edit, Ask and Request change links do what they say | Not checked |

When all six work for Farm and one community extension, link to Studio from *How this rule works* and the tutorials, and remove the `studio: null` setting from the template. Until then this work does not hold up anything else here.

## Alternatives Considered

- **Skill first, on today's game.** Quickest to show, but it would lead people to a repository that nobody can play.
- **Only reviewed extensions.** Safest, and it stays for official packs. It puts us between a creator and their first friend, which ends the sharing loop.
- **An editor on our site.** It needs accounts, storage and moderation, and creators would not own a repository. Agents already provide the editor.
- **Several skills, one per step.** Harder to install and to choose from, with no benefit to someone who only has a sentence.
- **One community extension per game.** Simpler, but the owner asked for several extensions and bots at one table, and adding that later would break every published extension.
- **Everything after `#`.** Needs no server work, but shared links would all look alike.

## MVP Scope

One person with a coding agent turns one sentence into a public repository, and a friend opens its link and plays. Work in this order, each step useful alone:

1. **Open rules.** The interface above, with Farm, Iron World and tutorials 1 to 4 running through it, bots that accept unfamiliar actions, and several bots at one table.
2. **The tool.** `new`, `check` and `play` with several extensions and bots from folders and repositories, and an installable release.
3. **The game page.** Generic pieces, refusal reasons, drafts and shared links with previews. This page is in the private `hextlers-cloud` repository.
4. **The front door.** Skill, `publish`, starter template, Create page, agent page, tutorial pages and *How it works*.
5. **Launch.** The shelf, clips, posts, challenge and the SpecsCore tutorial.

Test the whole journey with a fresh computer, a new GitHub account and a second person's phone before launch.

## Not Doing (and Why)

- Community extensions in online rooms — our server would run strangers' rules there and must also protect hidden hands. Shared links first open a game on one device, with bots or friends sharing it.
- Paid extensions — wait for creators, and for the licence question below.
- A *Verified* badge — it needs our own checking service.
- Community JavaScript, sounds or board layouts — too much risk or design work for a first release.
- Accounts, uploads or a database of extensions — GitHub already does this.

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | An agent can write a correct rule from one sentence. | Give the skill 20 house rules collected from players. Seek 15 playable without a person editing files, and record why the others failed. |
| Must-be-true | People will create a public repository to share a rule. | Watch five people outside the project. Seek three who publish and send the link. |
| Must-be-true | Hostile rules cannot freeze, crash or alter the page. | Attack the loader with endless loops, huge values and text containing HTML before links go live. |
| Should-be-true | Independent extensions combine sensibly. | Play bot games for every pair of tutorials and read the failures. |
| Should-be-true | GitHub serves archives reliably without a token. | Measure refusals under expected load. Keep recent copies by commit. |
| Should-be-true | Making a rule leads people to SpecsCore for other work. | Ask the first 20 creators a month later, and look for `specscore.yaml` in their other public repositories. |
| Might-be-true | Friends make their own version. | Count new repositories that credit an earlier extension. |

These targets are proposals. No demand has been shown yet.

## SpecsCore Integration

- **New Features this would create:** extension interface, extension tool, shared extension links, creator skill and tutorials.
- **Existing Features affected:** [Pack composition](../features/rule-composition/README.md), [public extension ownership](../features/public-extensions/README.md), [bots](../features/bots/README.md), [Scout](../features/scout/README.md), [Farm](../features/farm/README.md), [Iron World](../features/iron-world/README.md), [progress cards](../features/progress-cards/README.md) and [local match](../features/local-match/README.md).
- **Dependencies:** `hextlers-go` taking the name `hextlers`. The game page and website in `hextlers-cloud`. For the second goal, the SpecsCore site and marketplace. Nothing here waits for SpecsCore Studio.
- **Earlier decision narrowed:** decision D25 in the game repository says to finish conflict declarations and automatic pair testing before accepting outside extensions. That stays true for official packs. Links to community extensions rely on the combination rules above and a clear label instead.

## Open Questions

- Which licences may a creator choose? The game is AGPL-3.0-only and has no exception for extensions. The template uses the same licence until a lawyer has answered.
- May an extension's name or text mention Catan? Proposed: the tool warns, and we take down names that look official.
- Should the community rules be allowed to replace a whole expansion, or only add to a game? Proposed: only add, for the first release.

---
*This document follows the https://specscore.org/idea-specification*
