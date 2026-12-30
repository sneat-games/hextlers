"""Fail if an unreviewed path or direct dependency enters the source tree."""
import json
import subprocess
import sys

ALLOWED = frozenset("""\
.github/workflows/ci.yml
.gitignore
CONTRIBUTING.md
LICENSE
README.md
cmd/hextler/cards_test.go
cmd/hextler/local.go
cmd/hextler/local_test.go
cmd/hextler/main.go
cmd/hextler/server.go
cmd/hextler/server_test.go
cmd/hextler/testdata/rain-signals/Rain.lean
cmd/hextler/testdata/rain-signals/card-cases.json
cmd/hextler/testdata/rain-signals/manifest.json
cmd/hextler/testdata/rain-signals/rain.star
docs/decisions.md
docs/extensions.md
docs/local-play.md
docs/progress-card-authoring.md
engine/engine.go
engine/engine_test.go
go.mod
go.sum
lean-toolchain
licenses/starlark-go.txt
licenses/x-sys.txt
match/bot_authority_test.go
match/card_authority.go
match/card_context_test.go
match/card_policy.go
match/card_policy_test.go
match/card_witness.go
match/defense_test.go
match/fingerprint.go
match/fingerprint_test.go
match/island_test.go
match/legacy.go
match/legacy/bridge.star
match/legacy/choose.star
match/legacy/develop.star
match/legacy/standard.star
match/map_facts.go
match/map_facts_test.go
match/market_test.go
match/pinned.go
match/pinned_test.go
match/pre_basket.go
match/pre_basket/bridge.star
match/pre_basket/standard.star
match/pre_dealt.go
match/pre_dealt/bridge.star
match/pre_dealt/choose.star
match/pre_dealt/develop.star
match/pre_dealt/manifest.json
match/pre_dealt/standard.star
match/pre_robber.go
match/pre_robber/bridge.star
match/pre_robber/choose.star
match/pre_robber/develop.star
match/pre_robber/manifest.json
match/pre_robber/retained.star
match/pre_robber/standard.star
match/pre_development.go
match/pre_development/standard.star
match/pre_development/choose.star
match/pre_development/bridge.star
match/development_test.go
match/pre_route.go
match/pre_route/bridge.star
match/pre_route/choose.star
match/progress_opening.go
match/progress_test.go
match/quote.go
match/quote_test.go
match/robber_opening_test.go
match/rules.go
match/rules_test.go
match/runtime.go
match/runtime_test.go
match/scout/Choose.lean
match/scout/choose.star
match/scout/manifest.json
match/scout_market_test.go
match/scout_progress_test.go
match/scout_simulate.go
match/session.go
match/snapshot.go
match/snapshot_test.go
match/session_test.go
match/table.go
match/table_market.go
match/table_market_test.go
match/table_position.go
match/table_test.go
match/terrain_test.go
match/victory_test.go
packs/README.md
packs/actions.go
packs/answers.go
packs/answers_test.go
packs/card_conformance.go
packs/card_conformance_test.go
packs/card_policy.go
packs/card_policy_test.go
packs/card_requirements.go
packs/cards.go
packs/cards_test.go
packs/catalog.go
packs/catalog_native.go
packs/catalog_wasm.go
packs/cities-and-knights/Develop.lean
packs/cities-and-knights/develop.star
packs/cities-and-knights/manifest.json
packs/conquestor/Attack.lean
packs/conquestor/README.md
packs/conquestor/attack.star
packs/conquestor/manifest.json
packs/conquestor/pack.go
packs/conquestor/pack_test.go
packs/conquestor/validate.go
packs/farm/Farm.lean
packs/farm/farm.star
packs/farm/manifest.json
packs/iron-world/Iron.lean
packs/iron-world/iron.star
packs/iron-world/manifest.json
packs/wasm-sources.lz
packs/local.go
packs/local_test.go
packs/lock.json
packs/resolve.go
packs/resolve_test.go
packs/rules.go
packs/rules_test.go
packs/standard/Standard.lean
packs/standard/manifest.json
packs/standard/standard.star
packs/storm-ports/Storm.lean
packs/storm-ports/manifest.json
packs/storm-ports/storm.star
packs/testdata/override-example/Attack.lean
packs/testdata/override-example/attack.star
packs/testdata/override-example/manifest.json
packs/testdata/training/manifest.json
packs/validate.go
packs/validate_test.go
scripts/check.sh
scripts/extensions.py
scripts/extensions_test.py
scripts/layout.py
spec/README.md
spec/features/README.md
spec/features/bots/README.md
spec/features/cities-and-knights/README.md
spec/features/conquestor-attack/README.md
spec/features/farm/README.md
spec/features/free-play/README.md
spec/features/house-rules/README.md
spec/features/iron-world/README.md
spec/features/local-match/README.md
spec/features/override-example/README.md
spec/features/progress-cards/README.md
spec/features/public-extensions/README.md
spec/features/rule-composition/README.md
spec/features/scout/README.md
spec/features/storm-ports/README.md
spec/features/trading/Cases.lean
spec/features/trading/README.md
spec/features/trading/Trading.lean
spec/features/trading/trading.star
spec/features/trading/trading_test.go
spec/ideas/README.md
spec/ideas/community-extensions.md
specscore.yaml
""".splitlines())
MODULES = {"go.starlark.net"}

entries = subprocess.check_output(["git", "ls-files", "--stage", "-z"], text=True).split("\0")
extra = []
for entry in filter(None, entries):
    metadata, path = entry.split("\t", 1)
    mode, _, stage = metadata.split()
    if path not in ALLOWED or mode not in {"100644", "100755"} or stage != "0":
        extra.append(path)

mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], text=True))
extra += [r["Path"] for r in mod.get("Require", []) if not r.get("Indirect") and r["Path"] not in MODULES]
if extra:
    sys.exit("Not on the list in scripts/layout.py:\n" + "\n".join(sorted(set(extra))))
