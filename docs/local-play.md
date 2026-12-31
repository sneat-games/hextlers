# Local games

Build with Go 1.27.3 from the repository root.

```sh
go build -o ./hextler ./cmd/hextler
./hextler play -seats 3 -goal 4 -seed 7
```

You are seat one. The other seats use Scout. Enter the number beside a move, starting at zero. Type `trade` followed by a JSON command [as shown below](#trading), `board` to see terrain, numbered corners, occupants and roads, `scout` for one assisted decision, or `quit` to abandon the game. A roll or a hidden draw happens automatically. A menu starting with `wait` lets you finish the current phase. Terminal play has no wall clock. When a Scout invites you to trade, the game displays the offer and waits for your reply. You can inspect the board before responding.

Choose `-mode standard` (default, 10 points) or `-mode expansion` (Guilds & Knights, 13 points). Each accepts 2–4 total seats and a custom goal of 4–30. For terminal play and simulation the seed defaults to 1. The default limit is 2,000 decisions. Supply `-limit` from 1 through 100,000 to change it. `-starting-cards` chooses the [starting cards](../spec/features/local-match/README.md#req-starting-cards): `second` (default) for the tiles at your second building, `each` for 1 of each resource, `both` or `none`. Every new game plays the [classic rules](../spec/features/local-match/README.md#req-classic). `-bonus-cards` keeps the [free cards of the active player](../spec/features/local-match/README.md#req-bonus-cards). `-island` chooses the board: `shuffled` (default), `intro` for the introductory island of the mode or `homes` to begin with its homes in place (Standard only). `-first` names the seat that starts. Without it the seed draws one. The final JSON line gives the seed, selected pack fingerprints, decisions, limit, scores and winner. A winner of zero means the limit was reached. Seat arrays reserve index zero.

## Simulate four Scouts

```sh
./hextler simulate -peer-trades -seats 4 -seed 1
./hextler simulate -peer-trades -seats 4 -mode expansion -seed 1
go test ./match -run '^$' -bench '^BenchmarkFourScoutGames$' -benchtime=5x
```

The simulation runs each available bot decision immediately. It visits unanswered invitees before the active seat can resolve their offer. With `-peer-trades`, the result includes `PeerOffers`. Plain `simulate` uses bank trades. Both modes use the same Starlark runtime as play and serve, including with a custom bot and extensions. The runtime keeps the committed position in memory between decisions. Reuse the same seed, game settings, bot source and pinned rules to reproduce a game.

### Run a local bot

```sh
./hextler simulate -bot ./my-bot.star -peer-trades -extension packs/storm-ports -extension packs/farm -seed 7
```

Use a trusted Starlark source file. Each bot provides `choose(menu, level, risk, aggression, pending=False, board=None)` and `trade(view, level, risk, aggression)`. `choose` returns an index into the legal menu. `trade` returns a [market command](../spec/features/local-match/README.md#req-market), or `None` for an active seat to choose from the ordinary menu when no offer is pending. An invited bot can reply or pass. See [Scout's strategy](../match/scout/choose.star) for the visible facts and command format.

A four-argument `choose` plays the short Standard profile of earlier versions, without the robber, development cards or the classic rules. A strategy that also answers `development-buy`, `development-play` and `development-resource` gets the development cards. For the robber and Guilds & Knights progress profiles, the strategy must also handle their response menus. Go callers can combine a local bot and a rule selection using `match.OpenTableWithBot`. `match.OpenTableWith` also takes the starting cards. With a four-argument bot, Standard always starts with both kinds of starting cards and without the classic rules.

## Play with your own rule

```sh
./hextler play -extension packs/storm-ports -goal 6
```

This game uses [Storm Ports](../spec/features/storm-ports/README.md): when a seven is rolled, ports close for the rest of that turn. The terminal says when that happens and why. The last line counts the turns with closed ports for each seat. Repeat `-extension` to add more folders, for example `-extension packs/farm`.

A [house rule](../spec/features/house-rules/README.md) is a folder with three files. The [manifest](../packs/storm-ports/manifest.json) names it, the [Starlark policy](../packs/storm-ports/storm.star) answers the game's questions and the [Lean model](../packs/storm-ports/Storm.lean) describes the same rule for a proof. The first question is whether ports are open. `play` runs only the Starlark policy, which has no access to files or the network. It limits steps but not memory.

## Check a trusted extension

```sh
./hextler simulate -seed 7 -goal 4
./hextler simulate -extension packs/farm -seed 7
./hextler simulate -extension packs/storm-ports -extension packs/farm -seed 7
./hextler simulate -extension packs/testdata/override-example -seed 7
```

**Only use a trusted folder.** The extension check executes Lean 4.36.0 with your permissions. Direct requirements can select the bundled Conquestor, Farm and Iron World providers in addition to Standard and development. Other external dependencies are unsupported. Point it at the directory containing `manifest.json`, the policy and the Lean model, such as a local extension checkout's `pack/`. The checker composes the pack with its bundled prerequisites, compares its policy to the model and runs Scout players with that selection. Look for `Validation.cases` and the selected pack's fingerprint. Without an extension, the simulation uses bundled rules and the validation counts stay zero. A missing hook, failed proof comparison or invalid game exits nonzero.

Use a [house rule](#play-with-your-own-rule), an existing gameplay provider ID or a compatible override of its action. The supported hooks are Standard, development, attack, Farm and Iron World. To exercise Guilds & Knights, add `-mode expansion`. A simulation checks one game, so it may never encounter a particular move. Keep focused rule tests as well. The command leaves the repository and server catalogue unchanged.

## Host one game

```sh
./hextler serve -listen 127.0.0.1:8080 -seats 3 -humans 2
```

The host prints a base URL and a join code. Give the code to your players. The first two players to join in this example take seats 1 and 2. Seat 3 is Scout. By default two humans play without bots. Set `-humans` to any number from one through the seat count. The server uses bundled rules and a fresh private seed. **Stopping the server ends the game and invalidates every token.** Start another process for a new game.

The default address accepts connections on this computer only. For a trusted private network choose the host's LAN address instead. This is plain HTTP. Anyone observing the connection can read the code, hands and seat tokens. Keep it off public networks. There are no accounts, saved games, spectators or web interface.

## HTTP protocol version 1

Use the printed base URL ending in `/v1`. Request and response fields are case sensitive. Successful requests return JSON and status 200. Send one JSON object per POST, up to 1,024 bytes. Never put tokens or nonces in URLs.

Before joining, generate a fresh secret of 16 cryptographically random bytes for this client and game, for example with `openssl rand -hex 16`. Keep that 32-digit hexadecimal nonce private. If the connection drops before you receive your seat token, retry with the **same code and nonce**. The server returns the original seat and token even when the game is full. A different nonce requests a new seat. Neither secret is logged.

| Method and path | Request | Result |
| --- | --- | --- |
| `GET /v1` | None | `Version`, `Mode`, `Goal`, total `Seats`, `Humans`, `Joined` and `Warning`. Stop if Version differs from 1. |
| `POST /v1/join` | `{"Code":"PRINTED_CODE","Nonce":"YOUR_RANDOM_HEX"}` | `{"Seat":1,"Token":"…"}`. Keep the token secret until the game ends. |
| `GET /v1/view` | Seat token | Latest snapshot for this seat. Reconnect with the same token. No new join is needed. |
| `GET /v1/view?after=2` | Seat token and last revision | Long poll. Returns immediately when the revision differs, otherwise on change or after ten seconds. Repeat with the returned revision. At most eight polls may wait at once. |
| `POST /v1/action` | Seat token and `{"Revision":2,"Choice":0}` | Submit one current menu index and receive a fresh snapshot. |
| `POST /v1/trade` | Seat token and `{"Revision":2,"Trade":{"Op":"pass"}}` | Submit one trade command against this revision and receive a fresh snapshot. |

For a seat token send `Authorization: Bearer TOKEN`. A lost action response is safe to resolve by fetching the latest view. A successful move changes the revision, so its original request cannot apply twice. Errors may be plain text. Handle 400 for malformed input, 401 for a missing or unknown token, 403 for an invalid code or nonce or a full table, 404 for an unknown route, 409 for an unavailable move or trade and 429 for excess polling. Use one poll per client. Refresh the view after 409.

The snapshot contains `Revision`, `Joined`, `Humans`, `Deadline`, `Failed` and `Game`. Stop on `Failed`. Play begins when all human seats join. The game fields follow [the match rules](../spec/features/local-match/README.md).

- `Seat` identifies you. `P` is the player being asked to act. Show only the returned `Menu`, an array of move tuples. Submit its zero-based index. An empty or null menu means wait, unless a private offer needs your reply. Never send a board, dice or hand.
- `Opening`, `Turn`, `Before`, `Dice`, `Goal`, `Score` and `Won` track play. A positive `Won` is the winning seat. `Terrain` gives resource and number per tile. `Tiles` lists its corner IDs. `Sites` holds owner, building rank and knights. Roads give two endpoints and an owner.
- `Hand` lists your wood, stone, brick, iron, grain and wool. `Goods` lists paper, coin and cloth when present. `ProgressCards` is your own hand. Everyone sees the pending `Phase` and seat `P`, card counts, `Revealed` point cards, `ProgressPlayed`, `Merchant` tile and `MerchantSeat` in expansion play. Everyone sees `HandTotals`, the combined resource and commodity count per seat. `Cards` counts progress cards separately and `Stock` counts available road pieces. During ordinary discards everyone sees `Phase` set to `discard` and the responding seat in `P`. Only that seat gets its pending `Discard` count and choices. Optional arrays can be null.
- `Deadline` is an RFC 3339 timestamp. Year 0001 means no timer. Placement is untimed for humans. On expiry the server chooses index zero. The pre-roll window lasts five seconds. A regular turn starts with 60 seconds and earns ten seconds for each continuing regular action. Mandatory responses have their own 60-second window. A seat shares one deadline across its discards. Scout waits one second per decision.

## Trading

At a terminal prompt use, for example, `trade {"Op":"pass"}`. Over HTTP put the same object in `Trade` with the latest snapshot's `Revision`. Both sides describe terms **from the active player's perspective**. Each basket has nine integer counts from 0 to 99 in wood, stone, brick, iron, grain, wool, paper, coin and cloth order. Disabled kinds must be zero. `Market.Kinds` lists the enabled indices and `Market.Ports` the port edges and specialties.

When `Market.Open` is true on your turn, inspect `Market.Rates` for the cost of each payment kind. For example, with a wood rate of four, pay four wood for one stone or ask a player for a better deal.

```json
{"Op":"bank","Give":[4,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}
```

```json
{"Op":"offer","Peers":[2,3],"Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}
```

- Invited seats may answer in any order, including Scouts. Only invited seats can answer an offer. Use `{"Op":"reply","Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}` to agree or change the baskets to counter. Use `{"Op":"pass"}` to decline or withdraw. The seat comes from your token.
- The active player sees all replies under `Market.Offer.Replies`, keyed by seat. Each invitee sees only their own response. A missing key means undecided, a null value means declined. Only the active player can confirm with `{"Op":"accept","Peer":2}` or withdraw with `{"Op":"cancel"}`.
- Optionally include `"Flex":[0,1]` on an offer with an all-zero Take basket to request any one card. The first count applies to Give and the second to Take. Replies must always be concrete.
- The server grants ten seconds only for a completed exchange. Another move or a turn timeout clears the offer. `Trades` shows up to 16 recent completed trades to everyone. Peer zero denotes the bank. See [the full trade rules](../spec/features/trading/README.md).

Run the two-client example, including a real idle pre-roll, reconnect and victory, with `go test -count=1 -run '^TestRoomProtocol$' -v ./cmd/hextler`. The [test client](../cmd/hextler/server_test.go) uses only the printed address, code and HTTP responses.
