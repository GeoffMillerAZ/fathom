"""List commits that may repair an environment key renamed on one side only. It reads diffs and never runs the engine.

usage: python3 -I history.py HIST OUT

HIST holds one clone with history per repository. A candidate renames a key in manifests or in code, not both, to a
name the other side already held at the parent commit, where the old name was not held. A person reads each diff."""

import json
import pathlib
import re
import subprocess
import sys

K = r"([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)"
CODE = re.compile(r"\.(go|py|js|ts|tsx|jsx|mjs|cjs)$")
MANIFEST = re.compile(r"(\.ya?ml$|(^|/)(Dockerfile|Containerfile)[^/]*$|\.[Dd]ockerfile$)")
READ = re.compile(
    rf'(?:Getenv|LookupEnv|getenv|environ\.get|[Gg]et_?[Ee]nv\w*)\(\s*["\']{K}["\']|environ\[["\']{K}["\']\]|process\.env\.{K}\b|process\.env\[["\']{K}["\']\]'
)
WRITE = re.compile(rf"(?:\bname:\s*[\"']?{K}[\"']?\s*$|^\s*-?\s*[\"']?{K}[\"']?\s*[:=]|^\s*ENV\s+{K}\b)")
PATHS = ["*.go", "*.py", "*.js", "*.ts", "*.tsx", "*.jsx", "*.mjs", "*.cjs", "*.yaml", "*.yml", "*Dockerfile*", "*Containerfile*"]
SKIP = re.compile(r"(^|/)(node_modules|vendor|\.github)/")


def git(root, *args):
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, errors="replace", timeout=150).stdout


def side_of(path):
    if SKIP.search(path):
        return ""
    return "code" if CODE.search(path) else "manifest" if MANIFEST.search(path) else ""


def commits(root):
    log = git(root, "log", "--no-merges", "--format=@@@%H", "-U0", "-M", "-G", "[A-Z0-9]_[A-Z0-9]", "--", *PATHS)
    for chunk in log.split("@@@")[1:]:
        revision, _, diff = chunk.partition("\n")
        removed = {"code": {}, "manifest": {}}
        added = {"code": {}, "manifest": {}}
        side = path = ""
        for line in diff.splitlines():
            if line.startswith("diff --git"):
                path = line.rsplit(" b/", 1)[-1]
                side = side_of(path)
            elif side and line[:1] in "+-" and not line.startswith(("+++", "---")):
                pattern = READ if side == "code" else WRITE
                for found in pattern.finditer(line[1:]):
                    key = next(g for g in found.groups() if g)
                    (added if line[0] == "+" else removed)[side].setdefault(key, path)
        yield revision, removed, added


def held(root, revision, side, key):
    specs = [p for p in PATHS if (side_of(p.replace("*", "x")) or "manifest") == side]
    pattern = READ if side == "code" else WRITE
    out = git(root, "grep", "-hIwF", "-e", key, revision, "--", *specs)
    return any(key in found.groups() for line in out.splitlines() for found in pattern.finditer(line))


def alike(a, b):
    """Whether two names share enough words to be one key renamed."""
    x, y = set(a.split("_")), set(b.split("_"))
    return len(x & y) * 2 >= min(len(x), len(y)) and bool(x & y - {"URL", "ADDR"})


def candidates(root):
    for revision, removed, added in commits(root):
        for side, other in (("manifest", "code"), ("code", "manifest")):
            gone = [k for k in removed[side] if k not in added[side]]
            new = [k for k in added[side] if k not in removed[side]]
            if not gone or not new or len(gone) > 20 or len(new) > 20:
                continue
            for b in new:
                if b in removed[other] or b in added[other] or not any(alike(a, b) for a in gone) or not held(root, revision + "^", other, b):
                    continue
                for a in gone:
                    if alike(a, b) and a not in removed[other] and a not in added[other] and not held(root, revision + "^", other, a):
                        yield {"revision": revision, "side": side, "old": a, "new": b, "path": added[side][b]}


def main(hist, out):
    out = pathlib.Path(out)
    out.mkdir(exist_ok=True)
    for root in sorted(pathlib.Path(hist).iterdir()):
        saved = out / (root.name + ".json")
        if not saved.exists():
            try:
                found = list({(c["revision"], c["old"], c["new"]): c for c in candidates(root)}.values())
            except subprocess.TimeoutExpired:
                print(root.name, "not read: a git command passed 150 seconds")
                continue
            saved.write_text(json.dumps(found, indent=1))
        for c in json.loads(saved.read_text()):
            print(root.name, c["revision"][:12], c["side"], c["old"], c["new"], c["path"])


if __name__ == "__main__":
    main(*sys.argv[1:])
