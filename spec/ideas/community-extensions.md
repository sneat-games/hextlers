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
| Play an extension from a folder or repository | A game can select only the packs built into it. The command-line tool can check a local pack that declares progress cards, but cannot play it. |
| Add an action | Standard refuses any extra pack except Farm and Iron World, and names them in several places. |
| Use several bots | One script, Scout, plays every bot seat. |
| Meet an unfamiliar action | Scout stops with an error on an action it does not know. |
| See the new piece on the board | The board draws farms with code written for Farm. |
| Know why a move is refused | An extension can block a trade, but the player gets no reason. |
| Install the command-line tool | GitHub lists no release (checked 2026-12-28). The instructions build it with Go. |

The Create page's own example, closing ports after a seven, could block the trade today. The player would see the usual port price and then a failure without an explanation.

## Recommended Direction

Open the rules to outside extensions first, then make creating and sharing one short conversation. The skill comes after the open rules, because a skill cannot make a closed game load a new rule.

### The journey

1. **I open hextlers.com/create and type my rule.** *When a seven is rolled, ports close for the rest of that turn.* The page puts it into a sentence for my coding agent, with a Copy button.
2. **I paste it.** The agent installs the `hextler` tool and the skill. It asks me at most two questions about cases I did not think of, such as whether the normal four-for-one bank trade still works. It shows my rule back to me as short examples and I say yes.
3. **I wait.** The agent writes the specification, the rule and its Lean model, checks the examples and plays bot games. At each step I see in a few words what it is doing and why, with a link to learn more. I do nothing.
4. **My browser opens on a real game with my rule on.** After a seven the port shows *Closed this turn · Storm Ports*. I ask for changes in plain words and the game opens again.
5. **I say "publish it".** The agent shows the repository name, the account and that it will be public. I say yes once. I get a public repository and a link.
6. **I send the link to a friend.** In most chat apps the message shows the extension's name, its rule in one line and a picture. The friend taps it and reaches game setup with my rule on, without an account or an install.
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

A repository made this way starts as a copy of our example. Its README says so and shows the next sentence to paste. When the rule is ready, the same `hextler publish` step fills in the Play link, website and topic, and checks that the link opens.

The starter template is a public repository, `sneat-games/hextlers-extension-template`. It is a small working extension with its specification, Lean model, examples, checks and a Play button. Its files live in this repository, and `hextler new` writes the same files, so the template and the tool cannot drift apart. GitHub documents links that choose a template and links that fill in a name, but does not show both together. Test that before the button ships.

### Links

| Purpose | Link |
| --- | --- |
| Share an extension | `https://hextlers.com/play/github.com/ana/hextlers-ext-storm-ports` |
| Fix a version | the same link with `@v1.2.0` or a commit at the end |
| Add official packs or a bot | add `?ext=farm&bot=github.com/cy/hextlers-bot-raider` |
| Combine community extensions, later | add `&ext=github.com/ben/hextlers-ext-tolls` |
| Try a small draft before publishing | `https://hextlers.com/play/#draft=…` |

**Use the path for published extensions.** Anyone can build the link by putting `hextlers.com/play/` before a GitHub address. The deciding reason is the preview. A chat app asks our server for the page, and the part after `#` never reaches a server. With `#ext=` every shared extension would show the same Hextlers card. A path lets our server describe each one. The preview picture is a separate address, with a general Hextlers picture when the extension has none. A link that combines several shows the first one's name and lists the rest.

**A shared link starts with one community extension**, together with any official packs it was checked with. Links that combine extensions from different authors open once the site can test pairs automatically. The command-line tool combines them from the start, because there the player chose them and can test them.

**Use `#` for small drafts**, because there the same property helps. The rule files are compressed into the link and are not sent to us in the request. The page can read them, so drafts must stay out of its analytics and error reports. Farm's manifest and rule fit in about 2,100 characters and Iron World's in about 900. A draft with pictures or several packs does not fit. The page opens those from one file on the creator's device.

A link without a version follows the repository's default branch. When a game starts, it fixes every extension and bot to an exact commit and records them with file digests, the game build and the setup. *Share this rule* offers the latest version. *Share this setup* fixes all commits. If one of them has disappeared, the page names it and does not start a different game. Neither link contains the moves that were played. Those stay in the downloadable replay, which also carries the rule files. A replay opens only with the game build it names, so released builds must stay available.

### How a shared link loads

Our server downloads one archive of each repository from GitHub, takes only the named rule files and places them in the page as data. A test with Farm took one request of 26 KB. The archive also names its exact commit, so no GitHub token is needed. After it has loaded, the game page makes no network requests for the game. There is no database and no upload form.

**A shared link must be safe to open even if its author is hostile.** Shared links stay off until all of these are tested with deliberately hostile extensions:

- **Download.** Only public GitHub repositories, and only GitHub's own redirect. Read the archive as a stream without unpacking it to disk. Accept a fixed list of file names. Refuse links, unsafe paths and duplicate entries. Limit the number of entries, the compressed and unpacked size, the time, the number of repositories and the total work. The command-line tool, drafts in links and files opened from a device follow the same limits, before anything is unpacked.
- **Page.** Repository text enters the page as data that cannot end a script or a tag, and preview text is escaped for its place. The page builds parts of the screen from HTML strings today and shares its address with account pages, so names, labels, reasons and card texts must be shown as text only.
- **Content.** Extensions contain Starlark rules, text and small PNG or WebP pictures with checked type and size. They never contain JavaScript, HTML or SVG.
- **Running.** Starlark has no access to the network, files or clock. Its step limit does not limit memory, and today the game runs on the page's own thread, where a Stop button could not interrupt it. Run the rules in a separate worker that the page can end, with limits on memory, output and time for the whole game. The command-line tool runs them in a separate limited process without credentials.
- **People.** The setup screen says *Made by ana on GitHub. Not checked by Hextlers.* A short list in the site's source blocks repositories we have to take down.
- **Lean** files from a shared repository are never run by our servers, the browser or `hextler play`.

### Lean without a big install

Creators should not have to install Lean. The full download is 638 MB.

| Where Lean runs | Use it for |
| --- | --- |
| **GitHub Actions in the creator's repository** | The default. The template includes it, with read-only permissions and no secrets. It checks the proofs and compares the Lean model with the Starlark rule. Standard runners are free for public repositories. |
| **The creator's computer** | Only when they ask for it, with `hextler check --lean`. A trimmed macOS copy came to 128 MB. It gave the same results as the full one for Farm and Standard, each in about 2 seconds. It works only for models that import nothing, so community models must import nothing. Offer that copy later if people want it. |
| **Our own checking service** | Later, for a *Verified* badge. A badge we stand behind needs a check we ran ourselves. The service would run strangers' code, so it needs isolation, limits and an owner. |
| **The public Lean website** | Do not use. We found no documented interface or permission for automated use. |

An extension therefore has two honest states. A **draft** passed its examples and bot games, and can be played and shared at once. **Proofs passed** appears only after the repository's own checks succeeded for that exact commit. The extension page links to the checks of the commit being played. The README badge follows the main branch, so it says *latest checks*, not *proved*. A draft is not a release under the [rule contract](../../docs/decisions.md#rule-contract). Official packs, and any community extension we call released, need the full contract. Lean stays optional for community bots, as [the bot rules](../features/bots/README.md#req-policy) already say.

### The command-line tool

| Command | Result |
| --- | --- |
| `hextler new storm-ports` | A working extension folder. Add `--bot` for a bot. |
| `hextler check` | Checks the files, the specification and every example, then plays bot games. No Lean needed. A failure names the step and the extension or rule, with the file, line and a suggested fix where there is one. |
| `hextler play` | Starts a table in the terminal. Add `--browser` to open the same setup as a new game on hextlers.com. |
| `hextler publish` | Runs the checks, asks once, creates the public repository, pushes the files, waits until the play link opens that commit, then prints the link and a ready-to-send message. |

`hextler play` takes several extensions and up to three bots (four with `--watch`), from folders, repositories or the built-in set:

```sh
hextler play \
  --ext ./storm-ports \
  --ext github.com/ben/hextlers-ext-tolls@v1.2.0 \
  --ext farm \
  --bot github.com/cy/hextlers-bot-raider \
  --bot scout
```

- You take the first seat and each `--bot` takes the next. Add `--watch` for a table of bots only.
- `--games 200 --seed 7` plays many games without a screen and reports wins, length and blocked moves. Every game has a limit on moves and time, because some goals can never be reached. The report separates finished, stalled and broken games. This is also how a creator tests a combination.
- `--json` lets an agent read the table and choose moves, seeing only what that seat may see.
- The tool prints the exact commit of everything it downloaded. It reads only the rule files and never runs anything else from a repository.

`hextler publish` needs a signed-in GitHub tool. Without one it opens GitHub's form, says plainly that the files are not published yet, and continues when run again. It sets the repository's website to the play link, adds the `hextlers-extension` topic and puts a **Play** button at the top of the README. It never publishes without a yes to the exact name and account.

### The extension interface

Extensions from different authors must combine without knowing about each other. An extension sees only what the player it acts for may see, and does only what the game allows at that moment.

**What an extension may do**

1. It is asked at named moments: setup, prices, trade rates, before a move is offered, before and after a roll, production, the robber, after a move or combat, and scoring. For the robber that means twice: before victims are listed, so that a protected player is never picked automatically, and after a card was really taken.
2. It sees only the facts it declared, for the seat it is acting for. Hidden hands and decks stay hidden, also from labels and refusal texts. This is the [scoped-read rule](../features/progress-cards/README.md) that progress cards already follow.
3. It **returns effects** from a fixed list, such as *seat 2 gains one wood*. It never changes the table. The game checks the effects and applies all of them or none, together with the extension's own small memory.
4. It can ask a player to choose. The game keeps a short queue of questions, each with the seat that may answer, a fresh list of legal answers, a safe answer if time runs out, and the point where play continues. *Everyone chooses a resource* needs this.
5. A new action or piece carries a label, a target (tile, corner or road), a picture and a rough value for bots. A piece can depend on another, as a farm depends on its city, and leaves with it.
6. Points are worked out again from the table each time, never handed out, so a bonus goes away when its reason does.

**How several combine**

1. Each extension declares what it changes. If two change the same thing in a way the game cannot merge, they cannot start together, and the message names both. Nothing is switched off silently.
2. At each moment every extension sees the same table. Price changes are added up and limited to zero once, at the end. The order given by the player never changes the result.
3. If any extension blocks a move, the move is blocked, and the player sees whose rule it was. The board, the bots and the final check all use the same answer.
4. Action names and memory belong to the repository address, so equal short names do not collide.
5. Bots that do not know an action can weigh or skip it, and a bad answer gets a safe default. Each seat has its own bot, fixed to a commit. A bot sees public scores and who is offering or answering a trade. The game checks every answer against the current table.
6. In the command-line tool, a combination that has not been tested says so before it starts.

Farm and Iron World move to this same interface. If official packs kept a private path, creators would hit limits we never notice. Two cases prove the move: both packs together on a seven, where iron arrives before discards are counted, and a city's fall removing its farms before scoring.

### Tutorials define what must work

Each tutorial is one short page and one small public repository with a Play button. It starts with the sentence to paste and the finished game. The files and the reasons come after that, for those who want them. The interface is ready for a group when its tutorials work without special handling, so they are its acceptance tests.

| Group | Tutorial | Example rule | Works today |
| --- | --- | --- | --- |
| **First** | Forbid a move | *Storm Ports.* After a seven, ports close for the rest of the turn. The normal four-for-one trade and a merchant's rate still work, because neither is a port. | Partly. The trade can be refused, but the port price still shows and no reason is given. |
| **Second** | Change a price | Roads cost one wood less after your fifth road. | Partly. An add-on can set prices only at the start. |
| | Change an existing rule | Nobody can be robbed twice in a row. If only one player could be robbed and they were last, nobody is. | No. Robber choices never ask extensions. |
| | Pay a bonus | After a double, everyone chooses one resource. | No. Only the Guilds & Knights pack can ask other players to choose. |
| | Write a bot | A bot that never trades with the leader. | No. Scout is the only bot, and the trade view has no scores. |
| **Third** | Add a building | A watchtower on a road keeps the robber off the two tiles beside it. | No. Only Farm can add one. |
| | Add a piece that stands on a tile | A merchant on a tile gives its owner two-for-one trades in that resource. | Only as a built-in Guilds & Knights card. |
| | Add a card | *Fair Wind.* Name, description, picture, number of copies, when it can be played and what it does. | No. The game accepts exactly three full decks from one pack, and its pictures and texts are built in. |
| | Add a way to score | Two points while you hold the most ports. Nobody scores on a tie. | No |
| | Help the last player | On a seven, whoever is alone in last place draws one random resource. Places are taken when the dice land, among players still in the game. The draw comes after Iron World's income and before discards are counted, and uses the game's recorded dice. | No |

The card tutorial starts with its own small deck in Standard and one clear way to draw, such as after rolling a double. Adding cards to the Guilds & Knights decks comes later. Factions already have [their own contribution guide](https://github.com/sneat-games/hextlers-ext-factions).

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
| Starlark | **Writing the rule the game will run.** Starlark is a small language that looks like Python. *Why:* the game decides exactly what a Starlark rule may see and do, gives it no files or network and stops it if it runs too long. That is what lets a friend open your rule safely. | [Starlark in our products](https://sneat.dev/starlark/) |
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
- The Starlark page on sneat.dev explains what the language is, why we chose it and where our products use it, then links to the [language itself](https://github.com/bazelbuild/starlark). Publish it before the skill links to it.

The reasons to teach, each with an example from a real rule:

| What we do | Why |
| --- | --- |
| Agree on examples before writing code | "Ports close after a seven" does not say whether the four-for-one trade closes too. It is cheaper to notice that in a sentence than in a finished game. |
| Write the rule in Starlark | It was made to run inside another program, which decides what it may see and do. The game gives a rule no files or network, runs it apart from the page and limits its time and memory. Those protections make a stranger's rule safe to open, not the language alone. |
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

1. **Every published repository is a doorway.** `hextler publish` adds the Play button, website link and shared GitHub topic.
2. **Every link offers its own card** with the rule in one line, for apps that show previews. "Ports close after a seven" is a better invitation than "play my game".
3. **Every finished game offers *Make your own version*.** This copies a sentence that starts from the extension just played and credits its author.
4. **The Extensions page shows a hand-picked shelf** and links to the GitHub topic for everything else. It needs no database and no scheduled job.
5. **Launch with every finished tutorial playable**, each with a clip of about 20 seconds showing the sentence, then the game.
6. **Tell three groups three different things.** Board-game players: *play your house rule tonight*. People who use coding agents: *one sentence to a playable game*. The Lean and SpecsCore communities: *a small rule with a proof you can play*.
7. **Run a house-rule challenge.** One theme, a fixed closing date and the winner on the shelf.

Watch one number for each goal. For the game: creators whose extension was played by a friend. For SpecsCore: creators who later chose it for other work. Neither can be read from public repositories, because a repository does not show who played or why someone picked a tool. Ask instead, through friend playtests and a short follow-up with creators who agree to it. Public repository counts are supporting evidence only.

### How it promotes SpecsCore

**Making a game rule is a first SpecsCore project that takes minutes and ends in something to play.** Creators should meet SpecsCore because it helped them, not because we put a logo in their way.

| Moment | What the creator or player sees |
| --- | --- |
| Agreeing on the rule | The examples the agent shows for a yes *are* the SpecsCore acceptance criteria. The brief says so in one sentence, so the creator learns that they have just reviewed a specification. |
| A failed check | The message names the example that broke: *Example 2 says the four-for-one trade still works. Your rule blocks it.* |
| Game setup | **How this rule works** shows those same examples, with a link to the full specification. |
| The new repository | A small line in the README: *Rule specified with SpecsCore*, with the state of the proofs beside it. The checks use the public [setup-specscore](https://github.com/specscore/setup-specscore) action. |
| After the first publish | One sentence, once: *You just wrote a tested specification. The same tool works for your own software.* It links to a SpecsCore start page and offers the plugin. |
| Tutorials | Each has three parts: *Make it*, *Look inside* and *Why it is done this way*. The last one shows a mistake that the specification or the proof caught. SpecsCore's own site gets the same story as *Learn SpecsCore by making a game rule*. |

- **The game wins when the goals conflict.** Nobody needs any knowledge of SpecsCore to make, play or share a rule. Playing and passing on a link needs no account. Publishing needs only a GitHub account. Specifications open on GitHub, which shows them to everyone.
- The installer adds the `specscore` tool because the checks need it. It offers the SpecsCore plugin and never installs it silently.
- Mention another Sneat Dev tool only where this work really uses it. A list of our products in every creator's repository would look like advertising, and people would delete it.
- Creators may remove the README line. The specification stays because the checks use it.
- Later, the SpecsCore marketplace can list the Hextlers skill as a worked example, which also brings its users to the game.

### SpecsCore Studio: improve first, then link

> Specs Core Studio is a bit left behind. Don't promote it yet.

> Let's improve Studio to make it usable for our use case

Our own pages, skill and starter template do not link to Studio until it is ready. The `specscore` checks add a row of Studio links to every specification and fail without it, so the template sets `studio: null` in `specscore.yaml`. A test with version 0.68.1 passed with the links removed. Farm and the other published examples still show that row. If Studio is not ready when the skill ships, they get the same setting.

**Studio's job here is a readable page for one rule.** GitHub shows the specification, the Starlark rule and the Lean model as three separate files. Studio can show each requirement beside the code that plays it and the proof that covers it. That is the clearest way to teach why this method works, and GitHub cannot do it. Editing in the browser comes later, because agents already cover it.

It is ready to link from *How this rule works* and the tutorials when, for Farm and one community extension:

1. a public specification opens without signing in, and keeps opening when many people arrive;
2. each requirement sits beside its code, proof and tests;
3. a link can fix the version, and the page says which one it shows;
4. it reads well on a phone, with a **Play** button once play links exist;
5. Edit, Ask and Request change lead to the right place on GitHub. Editing inside Studio is not needed.

Work happens in the `specscore-studio-app` repository. Nothing else here waits for it.

## Alternatives Considered

- **Skill first, on today's game.** Quickest to show, but it would lead people to a repository that nobody can play.
- **Only reviewed extensions.** Safest, and it stays for official packs. It puts us between a creator and their first friend, which ends the sharing loop.
- **An editor on our site.** It needs accounts, storage and moderation, and creators would not own a repository. Agents already provide the editor.
- **Several skills, one per step.** Harder to install and to choose from, with no benefit to someone who only has a sentence.
- **One community extension per game.** Simpler, but the owner asked for several extensions and bots at one table, and adding that later would break every published extension.
- **Everything after `#`.** Needs no server work, but shared links would all look alike.

## MVP Scope

**Storm Ports, all the way through.** One person with a coding agent turns that sentence into a public repository, and a friend opens its link on a phone and plays. Everything the journey needs is built for this one rule first:

1. **Open rules.** The parts of the interface that Storm Ports needs, with Farm and Iron World moved onto it, and several bots at one table.
2. **The tool.** `new`, `check` and `play` with several extensions and bots from folders and repositories, and an installable release.
3. **Safe loading.** The worker, the limits and the hostile tests above. Shared links stay off until these pass.
4. **The game page.** Refusal reasons, drafts and shared links with previews. This page is in the private `hextlers-cloud` repository.
5. **The front door.** Skill, `publish`, starter template, Create page, agent page, the Storm Ports tutorial and *How it works*.

Test the whole journey with a fresh computer, a new GitHub account and a second person's phone. Then open the second group of tutorials, then the third. Announce widely after the second group, when people can make rules that are really different.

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
| Must-be-true | Hostile extensions cannot freeze, crash, alter or spy on the game. | Attack it with endless loops, huge values, broken archives, HTML in every text field and attempts to show hidden cards. Shared links wait for this. |
| Should-be-true | Independent extensions combine sensibly. | Play bot games for every pair of tutorials. Each pair must finish normally or be refused at the start. |
| Should-be-true | GitHub serves archives reliably without a token. | Measure refusals under expected load. Keep recent copies by commit. |
| Should-be-true | Making a rule leads people to SpecsCore for other work. | Ask the first 20 creators who agree to a follow-up, a month later. |
| Might-be-true | Friends make their own version. | Count new repositories that credit an earlier extension. |

These targets are proposals. No demand has been shown yet.

## SpecsCore Integration

- **New Features this would create:** extension interface, extension tool, shared extension links, creator skill and tutorials.
- **Existing Features affected:** [Pack composition](../features/rule-composition/README.md), [public extension ownership](../features/public-extensions/README.md), [bots](../features/bots/README.md), [Scout](../features/scout/README.md), [Farm](../features/farm/README.md), [Iron World](../features/iron-world/README.md), [progress cards](../features/progress-cards/README.md) and [local match](../features/local-match/README.md).
- **Dependencies:** `hextlers-go` taking the name `hextlers`. The game page and website in `hextlers-cloud`.
- **Earlier decision changed for the command-line tool:** decision D25 in the game repository asks for conflict declarations and automatic pair testing before accepting outside extensions. On 2026-12-28 the owner asked that the tool "start and play a board with multiple extensions and multiple bots from multiple repos passed as parameters". So the tool requires declarations, refuses conflicts, and starts an untested combination after saying so. Shared links keep D25 for combinations. They carry one community extension, checked with the official packs, until pair testing is automatic. Record this in D25 when the first feature is specified.

## Open Questions

- Which licences may a creator choose? The game is AGPL-3.0-only and has no exception for extensions. The template uses the same licence until a lawyer has answered.
- May an extension's name or text mention Catan? Proposed: the tool warns, and we take down names that look official.
- Should the community rules be allowed to replace a whole expansion, or only add to a game? Proposed: only add, for the first release.

---
*This document follows the https://specscore.org/idea-specification*
