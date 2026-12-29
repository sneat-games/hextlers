# Hextlers

[Play free](https://hextlers.com/play/) · [Rules](spec/features/README.md) · [Make an extension](docs/extensions.md) · [Contribute](CONTRIBUTING.md)

Hextlers is a hex strategy game for two to four players. Settle an island, trade with your neighbours and race to the goal.

This repository holds the open rules and engine: the rule packs, the match runner that plays them, and the `hextler` command-line tool. Every gameplay rule is written three ways and checked against the others: a readable specification, a [Starlark](https://github.com/google/starlark-go) policy that runs in the game, and a [Lean](https://lean-lang.org) model with proofs.

| Folder | What it holds |
| --- | --- |
| [`packs/`](packs/README.md) | Standard, Guilds & Knights, Conquestor, Farm and Iron World |
| `match/` | Runs a match from the selected packs, and the Scout bot |
| `engine/` | Applies one accepted action and records its event |
| `cmd/hextler/` | Command-line tool |
| [`spec/`](spec/README.md) | The rules in plain language, with acceptance criteria |

## Try a ruling

You need Go 1.27.3. From the repository root:

```sh
go build -o ./hextler ./cmd/hextler
./hextler attack 2 city adjacent enemy ready
./hextler attack 3 city adjacent enemy ready
```

The first attack is refused, because a knight must outrank its target. The second is accepted. Each command starts from a fresh position.

With [Lean 4.36.0](https://github.com/leanprover/lean4/releases/tag/v4.36.0) installed, compare the packs with their formal models:

```sh
./hextler --packs=standard,cities-and-knights,conquestor,farm,iron-world,storm-ports validate all
```

## Play locally

```sh
./hextler play -goal 4
./hextler play -extension packs/storm-ports
./hextler simulate -extension packs/farm -seed 7
./hextler serve -seats 3 -humans 2
```

Play against Scout, add [your own rule](docs/local-play.md#play-with-your-own-rule) from a folder, test a trusted pack with Lean and a seeded match, or host one game for local clients. Stopping the server ends its game. See [local play and the HTTP protocol](docs/local-play.md).

## Licence

[GNU AGPL-3.0-only](LICENSE). The licence covers the code, not the Hextlers name.
