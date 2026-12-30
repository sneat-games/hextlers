---
format: https://specscore.org/features-index-specification
---

# Features

Feature specifications for this project.

## Index

| Feature | Status | Description |
|---------|--------|-------------|
| [Conquestor structure attack](conquestor-attack/README.md) | Implementing | Check a knight’s proposed attack against a single structure. |
| [Gameplay pack composition](rule-composition/README.md) | Implementing | Resolve public gameplay packs and discover the actions they provide. |
| [Cities & Knights development](cities-and-knights/README.md) | Implementing | Place and promote knights and improve structures through the public gameplay contract. |
| [Test-only settlement override](override-example/README.md) | Implementing | Exercise an explicit override in an isolated test catalogue. This fixture is excluded from the game. |
| [Public extension ownership](public-extensions/README.md) | Implementing | Use one public hextlers-ext-{id} repository per extension and verify pinned offline snapshots. |
| [Starlark bots and decision pacing](bots/README.md) | Draft | Give each bot a dedicated repository and run bounded Starlark decisions at least one second apart. |
| [Match play](free-play/README.md) | Implementing | Run a complete match from the selected packs. |
| [Standard local match](local-match/README.md) | Implementing | Run a game for two to four players on a compact island. |
| [Scout bot](scout/README.md) | Implementing | Choose legal actions, including scored route tactics and Cities & Knights progress cards, and negotiate exchanges with other seats or the bank. |
| [Farm production](farm/README.md) | Implementing | Build beside your city or metropolis and earn one extra resource whenever that tile produces. |
| [Iron World](iron-world/README.md) | Implementing | Add iron terrain and charge one iron for cities and new knights. |
| [House rules](house-rules/README.md) | Implementing | Play with a rule from a folder. The game asks it questions, applies the answers and records what the rule did. |
| [Storm Ports](storm-ports/README.md) | Implementing | When a seven is rolled, ports close for the rest of that turn. |
| [Trading](trading/README.md) | Implementing | Exchange resources and commodities with the bank or other players. Control ports to earn better bank rates. |
| [Progress cards](progress-cards/README.md) | Implementing | Declare card quantities, timing and rule bindings in extension manifests. Draw and play three progress decks in placed Guilds & Knights games. |

## Open Questions

See [Trading defaults](trading/README.md#open-questions).

---
*This document follows the https://specscore.org/features-index-specification*
