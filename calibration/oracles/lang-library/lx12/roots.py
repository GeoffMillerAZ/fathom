"""LX-12. Require identical sibling context at a real directory and its symlink.

From the repository root run roots.py SUBJECTS BASELINE CANDIDATE. Each
registered subject is a clean local Git checkout. No inputs are executed.
"""
from collections import Counter, defaultdict
from hashlib import sha256
from pathlib import Path
import json
import os
import re
import subprocess
import sys

GROUPS = {"github-actions": 87, "docker-compose": 87, "helm": 165,
          "kustomize": 162, "kubernetes": 164, "terraform": 0}


def includes(dialect, rel, tracked):
    p = Path(rel)
    if dialect == "terraform":
        return p.suffix == ".tf"
    if p.suffix.lower() not in (".yml", ".yaml"):
        return False
    if dialect == "github-actions":
        return p.parent.as_posix() == ".github/workflows" or p.stem == "action"
    if dialect == "docker-compose":
        return bool(re.fullmatch(r"(docker-)?compose([.-].+)?", p.stem))
    if dialect == "helm":
        return any(q.name == "templates" and (q.parent / "Chart.yaml").as_posix() in tracked
                   for q in p.parents)
    if dialect == "kustomize":
        return p.stem.lower() == "kustomization"
    return dialect == "kubernetes"


def pin_files(root, pin):
    def git(*args):
        return subprocess.check_output(["git", "-C", root, *args])
    if git("rev-parse", "HEAD").decode().strip() != pin or git("status", "--porcelain", "--ignored"):
        raise ValueError(f"dirty or unpinned {root}")
    data = git("ls-tree", "-rz", "--full-tree", "HEAD").split(b"\0")
    return {os.fsdecode(entry.split(b"\t", 1)[1]) for entry in data
            if entry.startswith((b"100644 ", b"100755 "))}


def select(subjects):
    base = Path.cwd()
    for dialect, group in GROUPS.items():
        if group:
            entries = json.loads((base / f"calibration/oracles/lang-library/lp2-{group}/subjects.json").read_text())
            pins = {r["subject"]: r["revision"] for r in entries}
        else:
            entries = json.loads((base / "docs/bench/readings/lang/terraform.json").read_text())["subjects"]
            pins = {r["name"].replace("/", "-"): r["sha"] for r in entries}
        candidates = {}
        for name, pin in pins.items():
            root = subjects / name
            tracked = pin_files(root, pin)
            for path in tracked:
                if includes(dialect, path, tracked):
                    file = root / path
                    if not file.is_file() or file.is_symlink():
                        raise ValueError(f"missing file {file}")
                    candidates[os.fsencode(name) + b"\0" + os.fsencode(path)] = (name, path)
        chosen = sorted(candidates, key=lambda key: (sha256(key).digest(), key))[:64]
        if not chosen:
            raise ValueError(dialect)
        paths = defaultdict(list)
        for key in chosen:
            name, path = candidates[key]
            paths[name].append(path)
        yield dialect, paths, len(candidates), sha256(b"".join(k + b"\0" for k in chosen)).hexdigest()


def extract(binary, root, files, *, walk=True):
    flags = ["-walk"] if walk else []
    data = subprocess.check_output([binary, "extract", "-in-process", *flags,
                                    "-root", root, "--", *files], timeout=300)
    records = json.loads(data)["files"]
    if Counter(row["path"] for row in records) != Counter(files):
        raise ValueError("file set changed")
    return data, {row["path"]: row for row in records}


def run(subjects, baseline, candidate):
    import tempfile
    selected = list(select(subjects))
    total = Counter()
    with tempfile.TemporaryDirectory(prefix="walk-check-") as tmp:
        for dialect, paths, n, digest in selected:
            counts = Counter()
            for name, files in paths.items():
                root = (subjects / name).resolve()
                alias = Path(tmp) / name
                if not alias.is_symlink():
                    alias.symlink_to(root, target_is_directory=True)
                real, before = extract(baseline, root, files)
                _, linked = extract(baseline, alias, files)
                for arg in (root, alias):
                    data, _ = extract(candidate, arg, files)
                    if data != real:
                        raise ValueError(f"{name} {dialect}: output differs from real-root baseline")
                for path in files:
                    file = before[path]
                    result = file["result"]
                    counts["files"] += 1
                    counts["changed"] += file != linked[path]
                    if not result or file["error"] or result["skipped"] or result["dialect"] != dialect:
                        counts["outside"] += 1
                    else:
                        counts["incomplete"] += result["incomplete"]
                        counts["read"] += 1
                        counts["old-alias-read"] += (linked[path]["result"] or {}).get("dialect") == dialect
            print(dialect, n, digest, json.dumps(counts, sort_keys=True), flush=True)
            total.update(counts)
    if selected != list(select(subjects)):
        raise ValueError("selection changed")
    print("pooled", json.dumps(total, sort_keys=True))


if __name__ == "__main__":
    os.environ["GIT_NO_LAZY_FETCH"] = "1"
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
