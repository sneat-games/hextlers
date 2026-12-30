"""Negative controls run on copies without accessing the network."""
import json
import shutil
import tempfile
from pathlib import Path

from extensions import (LOCK, ROOT, SOURCES, check, check_wasm_archive, folder,
                        wasm_sources, local_path, paths, require_ancestor, write_wasm_archive)


def reject(fn, *args):
    try:
        fn(*args)
    except (ValueError, FileNotFoundError):
        return
    raise RuntimeError("Unexpected verification success")


# specscore:verifies feature/public-extensions#ac:integrity
lock = json.loads(LOCK.read_text())
for name in SOURCES:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp).resolve()
        value = lock[name]
        for directory in (folder(name), Path(paths(name)[-1]).parent):
            shutil.copytree(ROOT / directory, base / directory)
        check(name, value, base)
        reject(check, name, dict(value, repository="sneat-games/other"), base)
        extra = base / folder(name) / "extra.star"
        extra.write_text("pass")
        reject(check, name, value, base)
        extra.unlink()
        for item in paths(name):
            path = base / local_path(name, item)
            original = path.read_bytes()
            path.unlink()
            reject(check, name, value, base)
            path.write_bytes(original + b"\n")
            reject(check, name, value, base)
            if item.endswith("README.md"):
                path.write_bytes(original.replace(b"/spec/features/", b"/spec/features/wrong/", 1))
                reject(check, name, value, base)
            if item.endswith("manifest.json"):
                path.write_text(json.dumps(dict(json.loads(original), id="unknown")))
                reject(check, name, value, base)
            path.write_bytes(original)

with tempfile.TemporaryDirectory() as tmp:
    base = Path(tmp)
    for model in wasm_sources(ROOT):
        relative = Path("packs") / model
        (base / relative).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / relative, base / relative)
    write_wasm_archive(base)
    check_wasm_archive(base)
    (base / relative).write_text("different bytes")
    reject(check_wasm_archive, base)

# Simulate a fork-only commit with a real object outside the selected history.
with tempfile.TemporaryDirectory() as repo:
    from extensions import git
    git(repo, "init", "-q", "--bare")
    import subprocess
    tree = git(repo, "hash-object", "-t", "tree", "-w", "/dev/null").strip().decode()
    def commit(message):
        return git(repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
                   "commit-tree", tree, "-m", message).decode().strip()
    main, fork = commit("main"), commit("unrelated")
    require_ancestor(repo, main, main)
    reject(require_ancestor, repo, fork, main)
print("Rejected local drift, changed IDs, banner changes and unrelated history")
