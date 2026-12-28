"""Fail if a file or dependency sits outside what this repository is meant to hold."""
import json
import re
import subprocess
import sys

ALLOWED = [
    r"\.github/workflows/ci\.yml", r"\.gitignore", r"CONTRIBUTING\.md", r"LICENSE", r"README\.md",
    r"go\.(mod|sum)", r"lean-toolchain", r"specscore\.yaml",
    r"cmd/hextler/([a-z_]+\.go|testdata/.+)",
    r"docs/(decisions|extensions|progress-card-authoring)\.md",
    r"engine/[a-z_]+\.go",
    r"licenses/[a-z-]+\.txt",
    r"match/([a-z_]+\.go|(legacy|scout)/[A-Za-z]+\.(star|lean|json))",
    r"packs/([a-z_]+\.go|README\.md|lock\.json|testdata/.+)",
    r"packs/(cities-and-knights|conquestor|farm|iron-world|standard)/[A-Za-z_]+\.(star|lean|json|go|md)",
    r"scripts/(check\.sh|extensions\.py|extensions_test\.py|layout\.py)",
    r"spec/(README\.md|features/README\.md)",
    r"spec/features/(bots|cities-and-knights|conquestor-attack|farm|free-play|iron-world|local-match|"
    r"override-example|progress-cards|public-extensions|rule-composition|scout|trading)/[A-Za-z_]+\.(md|lean|star|go)",
]
MODULES = {"go.starlark.net"}

files = subprocess.check_output(["git", "ls-files"], text=True).splitlines()
extra = [f for f in files if not any(re.fullmatch(p, f) for p in ALLOWED)]
mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], text=True))
extra += [r["Path"] for r in mod.get("Require", []) if not r.get("Indirect") and r["Path"] not in MODULES]
if extra:
    sys.exit("Not on the list in scripts/layout.py:\n" + "\n".join(sorted(extra)))
