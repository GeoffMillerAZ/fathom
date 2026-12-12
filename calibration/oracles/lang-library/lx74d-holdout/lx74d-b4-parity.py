"""LX-74d B4: Go and Python delta documents stay byte-identical to main's (P7).

Replays the registered Go history (LX-5a, this repository at its pin) and the
LX-54d Python development histories through the candidate and main adapters
(`_adapter/delta.go`) and compares the emitted document bytes. Emits counts.
"""
import argparse
import base64
import collections
import json
import subprocess
from pathlib import Path

GO_PIN = "df1d8001b244ef02dac3e0475ee2917c40529de0"
PYTHON = {"fastapi": "864b569cf8453654fc3bc2c64108c0f644e2918c",
          "flask": "22d924701a6ae2e4cd01e9a15bbaf3946094af65",
          "django": "c14b756185c88f7f2eb745ff061f3c221fea9de7"}


def git(root, *args):
    return subprocess.check_output(["git", "-C", str(root), *args])


def go_history(root):
    """LX-5a: the last 200 Go-touching commits at the pin, against each first parent."""
    commits = git(root, "log", "--format=%H", "-n", "200", GO_PIN, "--", "*.go").decode().split()
    assert len(commits) == 200
    for commit in commits:
        parent = git(root, "rev-parse", commit + "^1").decode().strip()
        raw = git(root, "diff", "--no-renames", "--name-status", "-z", "--diff-filter=AMDT", parent, commit, "--", "*.go").split(b"\0")
        for status, name in zip(raw[:-1:2], raw[1:-1:2]):
            path = name.decode()
            yield ("go", commit, path, [None if status == b"A" else ("%s:%s" % (parent, path)),
                                        None if status == b"D" else ("%s:%s" % (commit, path))])


def python_history(root, pin):
    """LX-54d: 200 first-parent Python-touching commits plus the pin, modified files."""
    selected = git(root, "log", "--first-parent", "-n", "200", "--format=%H", pin, "--", "*.py").decode().split()
    assert len(selected) == 200
    for commit in dict.fromkeys([pin, *selected]):
        parent = git(root, "rev-parse", commit + "^1").decode().strip()
        raw = git(root, "diff", "--no-renames", "--diff-filter=M", "--raw", "--no-abbrev", "-z", parent, commit, "--", "*.py").split(b"\0")
        for meta, name in zip(raw[:-1:2], raw[1:-1:2]):
            _, _, before, after, status = meta.decode().split()
            assert status == "M"
            yield ("python", commit, name.decode(), [before, after])


class Blobs:
    def __init__(self, root):
        self.p = subprocess.Popen(["git", "-C", str(root), "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def read(self, spec):
        if spec is None:
            return b""
        self.p.stdin.write(spec.encode() + b"\n")
        self.p.stdin.flush()
        head = self.p.stdout.readline().split()
        if len(head) != 3 or head[1] != b"blob":
            raise ValueError("missing blob")
        data = self.p.stdout.read(int(head[2]))
        self.p.stdout.read(1)
        return data

    def close(self):
        self.p.stdin.close()
        self.p.wait()


class Adapter:
    def __init__(self, binary):
        self.p = subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self.n = 0

    def ask(self, path, raw):
        self.n += 1
        req = {"id": self.n, "path": path, "paths": [path, path], "source": [base64.b64encode(x).decode() for x in raw]}
        self.p.stdin.write(json.dumps(req, separators=(",", ":")).encode() + b"\n")
        self.p.stdin.flush()
        return base64.b64decode(json.loads(self.p.stdout.readline())["document"])

    def close(self):
        self.p.stdin.close()
        if self.p.wait():
            raise RuntimeError("adapter failed")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("candidate", type=Path)
    ap.add_argument("baseline", type=Path)
    ap.add_argument("--go-root", type=Path, required=True)
    ap.add_argument("--python-root", type=Path, required=True, help="directory holding fastapi, flask and django clones")
    ap.add_argument("--receipts", type=Path, required=True)
    a = ap.parse_args()
    cand, base = Adapter(a.candidate), Adapter(a.baseline)
    counts = collections.Counter()
    receipts = []
    sources = [(a.go_root, go_history(a.go_root))]
    sources += [(a.python_root / name, python_history(a.python_root / name, pin)) for name, pin in PYTHON.items()]
    try:
        for root, rows in sources:
            blobs = Blobs(root)
            for dialect, commit, path, specs in rows:
                raw = [blobs.read(s) for s in specs]
                x, y = cand.ask(path, raw), base.ask(path, raw)
                counts[dialect + ":revisions"] += 1
                counts[dialect + ":entries"] += len(json.loads(x)["entries"] or [])
                if x != y:
                    counts[dialect + ":byte-differences"] += 1
                    receipts.append({"dialect": dialect, "commit": commit, "path": path})
            blobs.close()
    finally:
        cand.close()
        base.close()
    with a.receipts.open("x") as f:
        for r in receipts:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    print(json.dumps(dict(sorted(counts.items())), sort_keys=True))
    raise SystemExit(1 if receipts else 0)


if __name__ == "__main__":
    main()
