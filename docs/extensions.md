# Extensions

An extension adds or replaces gameplay rules. **To change how a turn works without touching the engine, write a [house rule](../spec/features/house-rules/README.md).** [Storm Ports](../spec/features/storm-ports/README.md) is a complete one in three small files, and `hextler play -extension FOLDER` [plays it](local-play.md#play-with-your-own-rule). For new pieces or terrain start from a working pack: [Farm](https://github.com/sneat-games/hextlers-ext-farm) or [Iron World](https://github.com/sneat-games/hextlers-ext-iron-world). Then read [how a pack is written](../packs/README.md) and [the rule contract](decisions.md#rule-contract). For progress cards, see [defining cards](progress-card-authoring.md).

Creating an extension does not add it to hextlers.com. Official packs are reviewed first.

## Official packs

| Pack | Repository |
| --- | --- |
| Standard | [hextlers-ext-standard](https://github.com/sneat-games/hextlers-ext-standard) |
| Guilds & Knights | [hextlers-ext-cities-and-knights](https://github.com/sneat-games/hextlers-ext-cities-and-knights) |
| Conquestor | [hextlers-ext-conquestor](https://github.com/sneat-games/hextlers-ext-conquestor) |
| Farm | [hextlers-ext-farm](https://github.com/sneat-games/hextlers-ext-farm) |
| Iron World | [hextlers-ext-iron-world](https://github.com/sneat-games/hextlers-ext-iron-world) |
| Storm Ports | [hextlers-ext-storm-ports](https://github.com/sneat-games/hextlers-ext-storm-ports) |
| Scout bot | [hextlers-bot-scout](https://github.com/sneat-games/hextlers-bot-scout) |

## Update a pinned copy

1. Review the change in the pack's own repository and merge it there.
2. Run `python3 scripts/extensions.py --pin ID COMMIT` here with the full commit ID. It downloads only the listed files and never runs them.
3. Review the difference and the [lock file](../packs/lock.json), then run `scripts/check.sh`.
