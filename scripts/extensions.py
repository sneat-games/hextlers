"""Verify reviewed copies. Never load a remote pack at game runtime."""
import argparse
from collections import defaultdict, deque
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / "packs/lock.json"
WASM_ARCHIVE = Path("packs/wasm-sources.lz")
# The first-party catalogue is closed. New owners require a reviewed entry.
SOURCES = {
    "farm": ("farm", "farm", set()),
    "iron-world": ("iron-world", "iron", set()),
    "scout": ("scout", "choose", set()),
    "storm-ports": ("storm-ports", "storm", set()),
    "standard": ("local-match", "standard", set()),
    "cities-and-knights": ("cities-and-knights", "develop", set()),
    "conquestor": ("conquestor-attack", "attack",
                   {"README.md", "pack.go", "pack_test.go", "validate.go"}),
}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def git(directory, *args):
    return subprocess.check_output(["git", *args], cwd=directory, timeout=90,
                                   env=dict({k:v for k,v in os.environ.items() if not k.startswith("GIT_")}, GIT_TERMINAL_PROMPT="0"))


def origin(pack):
    if pack == "scout":
        return "sneat-games/hextlers-bot-scout"
    return "sneat-games/hextlers-ext-" + pack


def paths(pack):
    feature, action, _ = SOURCES[pack]
    return ["pack/manifest.json", "pack/" + action + ".star",
            "pack/" + action.capitalize() + ".lean",
            "spec/features/" + feature + "/README.md"]


def folder(pack):
    return Path("match/scout") if pack == "scout" else Path("packs") / pack


def local_path(pack, path):
    return folder(pack) / Path(path).name if path.startswith("pack/") else Path(path)


def wasm_sources(root):
    sources = {}
    for pack in SOURCES.keys() - {"scout"}:
        for path in paths(pack):
            if path.endswith((".lean", ".star")):
                model = local_path(pack, path)
                sources[model.relative_to("packs").as_posix()] = (root / model).read_bytes().decode("utf-8")
    return sources


def pack_wasm_archive(data):
    """Encode the literal and match tokens read by packs/catalog_wasm.go."""
    packed = bytearray()
    positions = defaultdict(lambda: deque(maxlen=32))

    def literals(start, end):
        for offset in range(start, end, 128):
            run = data[offset:min(offset + 128, end)]
            packed.append(len(run) - 1)
            packed.extend(run)

    cursor, literal_start = 0, 0
    while cursor + 4 <= len(data):
        size, distance, saving = 0, 0, 0
        limit = min(67, len(data) - cursor)
        for previous in reversed(positions[data[cursor:cursor + 4]]):
            gap = cursor - previous
            if gap > 65536:
                break
            match = 4
            while match < limit and data[previous + match] == data[cursor + match]:
                match += 1
            net = match - (2 if gap <= 256 else 3)
            if net > saving:
                size, distance, saving = match, gap, net
            if match == limit and gap <= 256:
                break
        if size:
            literals(literal_start, cursor)
            width = 1 if distance <= 256 else 2
            packed.append((128 if width == 1 else 192) + size - 4)
            packed.extend((distance - 1).to_bytes(width, "little"))
            literal_start = cursor + size
        end = cursor + max(1, size)
        for offset in range(cursor, end):
            positions[data[offset:offset + 4]].append(offset)
        cursor = end
    literals(literal_start, len(data))
    return packed


def unpack_wasm_archive(packed):
    data = bytearray()
    cursor = 0
    while cursor < len(packed):
        control = packed[cursor]
        cursor += 1
        if control < 128:
            end = cursor + control + 1
            require(end <= len(packed), "Truncated source archive literal")
            data.extend(packed[cursor:end])
            cursor = end
        else:
            width = 1 if control < 192 else 2
            end = cursor + width
            require(end <= len(packed), "Truncated source archive match")
            distance = int.from_bytes(packed[cursor:end], "little") + 1
            require(distance <= len(data), "Invalid source archive distance")
            for _ in range(control % 64 + 4):
                data.append(data[-distance])
            cursor = end
    return data


def write_wasm_archive(root=ROOT):
    data = json.dumps(wasm_sources(root), ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    (root / WASM_ARCHIVE).write_bytes(pack_wasm_archive(data.encode("utf-8")))


def check_wasm_archive(root=ROOT):
    archived = json.loads(unpack_wasm_archive((root / WASM_ARCHIVE).read_bytes()))
    require(archived == wasm_sources(root), "WASM source archive differs from the native sources")


def project(data, source, target):
    lines = data.splitlines(keepends=True)
    links = [i for i, line in enumerate(lines) if line.startswith(b"> [SpecsCore.**Studio**]")]
    require(len(links) == 1, "Missing or duplicate Studio banner")
    i = links[0]
    prefix = b"https://specscore.studio/app/github.com/"
    before = prefix + source.encode() + b"/spec/"
    require(lines[i].count(before) == 4, "Unexpected Studio repository")
    lines[i] = lines[i].replace(before, prefix + target.encode() + b"/spec/")
    return b"".join(lines)


def verify_files(pack, files):
    require(set(files) == set(paths(pack)), f"Unexpected files for {pack}")
    for path, data in files.items():
        require(data, f"Empty file {path}")
    meta = json.loads(files["pack/manifest.json"])
    require(meta["id"] == pack and meta["rule"].split("#")[0] == SOURCES[pack][0],
            "Wrong extension identity")
    require(meta["action"]["name"] == SOURCES[pack][1], "Wrong action")


def entry(pack, rev, files):
    require(re.fullmatch(r"[a-f0-9]{40}", rev), "Expected full commit ID")
    verify_files(pack, files)
    return {"repository": origin(pack), "commit": rev,
            "sha256": {name: digest(files[name]) for name in paths(pack)}}


def require_ancestor(repo, revision, tip):
    require(revision in git(repo, "rev-list", "--first-parent", tip).decode().splitlines(),
            "Revision is not on first-parent history of upstream main")


# specscore:implements feature/public-extensions#req:source
def upstream(pack, rev):
    require(re.fullmatch(r"[a-f0-9]{40}", rev), "Expected full commit ID")
    with tempfile.TemporaryDirectory() as repo:
        git(repo, "init", "-q", "--bare")
        git(repo, "fetch", "-q", "--no-tags", "https://github.com/" + origin(pack) + ".git",
            "refs/heads/main:refs/heads/upstream")
        require_ancestor(repo, rev, "refs/heads/upstream")
        # No checkout or execution. Only regular, explicitly listed files.
        manifest = git(repo, "ls-tree", "-r", rev, "--", "pack", "spec/features", "lean-toolchain")
        rows = [line.split("\t", 1) for line in manifest.decode().splitlines()]
        require(all(mode.startswith("100644 blob ") for mode, _ in rows), "Unexpected file mode")
        names = {path for _, path in rows} - {"spec/features/README.md"}
        require(names == set(paths(pack)) | {"lean-toolchain"}, f"Wrong upstream files {names}")
        require(git(repo, "show", rev + ":lean-toolchain") == (ROOT / "lean-toolchain").read_bytes(),
                "Lean toolchain mismatch")
        return {name: git(repo, "show", rev + ":" + name) for name in paths(pack)}


# specscore:implements feature/public-extensions#req:lock
def local(pack, root):
    directory = root / folder(pack)
    expected = {Path(p).name for p in paths(pack) if p.startswith("pack/")} | SOURCES[pack][2]
    require({p.name for p in directory.iterdir()} == expected, f"Local inventory changed for {pack}")
    files = {}
    for name in paths(pack):
        path = root / local_path(pack, name)
        require(path.is_file() and path.resolve() == path, f"Invalid source {path}")
        data = path.read_bytes()
        files[name] = project(data, "sneat-games/hextlers", origin(pack)) if name.startswith("spec/") else data
    return files


def check(pack, value, root=ROOT, remote=False):
    files = local(pack, root)
    require(value == entry(pack, value["commit"], files), f"Source drift in {pack}")
    if remote:
        require(files == upstream(pack, value["commit"]), f"Remote drift in {pack}")


def pin(pack, rev, lock):
    files = upstream(pack, rev)
    lock[pack] = entry(pack, rev, files)
    projected = {}
    for name, data in files.items():
        path = ROOT / local_path(pack, name)
        require(path.resolve() == path, f"Unexpected link {path}")
        if name.startswith("spec/"):
            data = project(data, origin(pack), "sneat-games/hextlers")
        projected[path] = data
    for path, data in projected.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
    check(pack, lock[pack])
    write_wasm_archive()
    LOCK.write_text(json.dumps(lock, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--upstream", action="store_true")
    parser.add_argument("--pin", nargs=2, metavar=("ID", "COMMIT"))
    args = parser.parse_args()
    lock = json.loads(LOCK.read_text()) if LOCK.exists() else {}
    if args.pin:
        name, revision = args.pin
        require(name in SOURCES, "Unknown pack")
        pin(name, revision, lock)
    else:
        require(set(lock) == set(SOURCES), "Incomplete catalogue")
        check_wasm_archive()
        for name, recorded in lock.items():
            check(name, recorded, remote=args.upstream)
            print(name, recorded["commit"], "verified", "against upstream" if args.upstream else "locally")
