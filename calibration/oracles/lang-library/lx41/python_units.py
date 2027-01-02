"""LX-41. Check project membership with uv and aggregate the standalone deps rows."""
from collections import Counter, defaultdict
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

PINS = Path(__file__).resolve().parents[2] / "deps-python/pins.json"


def project(repo, revision, root):
    """Read the pinned blobs, without a checkout or a build backend."""
    def git(*args, data=None):
        return subprocess.check_output(
            ["git", "-C", repo, *args], input=data,
            env=dict(os.environ, GIT_NO_LAZY_FETCH="1", GIT_NO_REPLACE_OBJECTS="1"),
        )

    entries = {}
    for record in git("ls-tree", "-rz", revision).split(b"\0"):
        if not record:
            continue
        meta, name = record.split(b"\t", 1)
        mode, _, oid = meta.split()
        rel = Path(name.decode())
        if mode not in (b"100644", b"100755"):
            continue
        if rel.suffix != ".py" and rel.name != "pyproject.toml":
            continue
        assert not rel.is_absolute() and not {"..", ".git"}.intersection(rel.parts)
        entries[rel] = oid
    stream = io.BytesIO(git("cat-file", "--batch", data=b"\n".join(entries.values()) + b"\n"))
    for rel, oid in entries.items():
        actual, kind, size = stream.readline().split()
        assert (actual, kind) == (oid, b"blob")
        data = stream.read(int(size))
        assert stream.read(1) == b"\n"
        assert hashlib.sha1(b"blob " + size + b"\0" + data).hexdigest() == oid.decode()
        dest = root / rel
        dest.parent.mkdir(exist_ok=True, parents=True)
        with dest.open("xb") as out:
            out.write(data)
    return sorted(p.as_posix() for p in entries if p.suffix == ".py")


def native(root, files):
    # Every directory on these pins has one listed project. A multi-project
    # workspace or a native refusal must be measured separately.
    def uv(folder, *args):
        return subprocess.check_output(
            ["uv", "workspace", *args, "--offline", "--no-config", "--no-python-downloads"],
            cwd=root / folder, text=True, env=dict(os.environ, UV_NO_BUILD="1", UV_NO_INDEX="1"),
        ).strip()

    units, owners = {}, {}
    for folder in sorted({Path(p).parent for p in files}):
        name, = uv(folder, "list").splitlines()
        directory = Path(uv(folder, "dir", "--package", name)).resolve()
        assert directory == Path(uv(folder, "dir")).resolve()
        rel = directory.relative_to(root).as_posix()
        ident = "python-project:" + name
        assert units.setdefault(ident, rel) == rel
        owners[folder] = ident
    return units, {p: owners[Path(p).parent] for p in files}, len(owners)


def compare(report, units, owners, rows):
    assert not report["skipped"]
    assert len(units) == len(report["units"])
    for u in report["units"]:
        assert u["kind"] == "python-project" and u["id"] == "python-project:" + u["key"]
        assert u["dir"] == units[u["id"]]
        assert u["members"] == sorted(p for p, owner in owners.items() if owner == u["id"])
    assert {u["id"] for u in report["units"]} == units.keys()
    assert sorted(f["path"] for f in rows) == sorted(owners)

    counts, sources = Counter(), defaultdict(set)
    for f in rows:
        origin = owners[f["path"]]
        for edge in f["edges"]:
            assert edge["resolution"] in ("file", "unknown")
            target = owners[edge["to"]] if edge["resolution"] == "file" else ""
            key = origin, target, edge["kind"]
            counts[key] += 1
            sources[key].add(f["path"])
    seen = {}
    for section in ("edges", "internal", "unresolved"):
        for r in report[section]:
            a = r["from"] if section == "edges" else r["unit"]
            b = r["to"] if section == "edges" else a if section == "internal" else ""
            key = a, b, r["kind"]
            assert key not in seen
            assert section != "edges" or a != b
            seen[key] = r["file_edges"], r["member_files"]
    assert seen == {k: (count, len(sources[k])) for k, count in counts.items()}
    root, = (key for key, folder in units.items() if folder == ".")
    reached = {root}
    while True:
        prior = len(reached)
        reached.update(a for a, b, _ in counts if b in reached)
        if prior == len(reached):
            break
    incomplete = {owners[f["path"]] for f in rows if not f["complete"]}
    incomplete.update(a for a, b, _ in counts if not b)
    reverse = report["dependents"]
    assert reverse["of"] == root and reverse["units"] == sorted(reached - {root})
    assert reverse["complete"] == (not incomplete)
    assert reverse.get("incomplete_units", 0) == len(incomplete)
    return [sum(r["file_edges"] for r in report[k]) for k in ("edges", "internal", "unresolved")]


def main(repos, cli):
    if not __debug__:
        raise RuntimeError("run with assertions enabled")
    print(subprocess.check_output(["uv", "--version"], text=True).strip())
    for pin in json.loads(PINS.read_bytes())["subjects"]:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            files = project(repos / pin["name"], pin["commit"], root)
            assert len(files) == pin["files"]
            units, owners, directories = native(root, files)
            target, = (key for key, folder in units.items() if folder == ".")
            report = json.loads(subprocess.check_output([cli, "rollup", "-root", root, "-dependents", target]))
            rows = json.loads(subprocess.check_output([cli, "deps", "-root", root, "-dialect", "python", *files]))
            totals = compare(report, units, owners, rows["files"])
            print(pin["name"], len(files), directories, len(units), totals, flush=True)


if __name__ == "__main__":
    main(Path(sys.argv[1]), sys.argv[2])
