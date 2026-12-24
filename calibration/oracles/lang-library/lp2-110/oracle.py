#!/usr/bin/env python3
"""Records the calls of the seeded tree of LP2-110.

`oracle.py record` runs `lefthook dump` on a git-init scratch copy, takes the
calls of every run string it prints and of the shell files listed here, and
places each on the one source line that holds it. Seeded names are rNN (right)
and wNN (wrong), and each is called once.
"""
import json, pathlib, re, shutil, subprocess, sys, tempfile

root = pathlib.Path(__file__).resolve().parents[4]
tree = root / "pkg/lang/view/testdata/hookcalls"
out = root / "pkg/lang/view/testdata/hookcalls.native.json"
scripts = [".lefthook/pre-push/check.sh", "ci.sh", "build.bash", "scripts/deploy", ".githooks/pre-commit", "release.sh"]
call = re.compile(r"\b(make|task|npm|pnpm|yarn)\b((?:[ \t]+(?:-C[ \t]+\S+|run|[rw]\d\d))+)")


def runs(node):
    if isinstance(node, dict):
        for key, value in node.items():
            if key == "run" and isinstance(value, str):
                yield value
            else:
                yield from runs(value)
    elif isinstance(node, list):
        for value in node:
            yield from runs(value)


def calls(text):
    for found in call.finditer(text):
        for name in re.findall(r"\b[rw]\d\d\b", found.group(2)):
            yield found.group(1), name


def place(file, tool, name):
    lines = (tree / file).read_text().split("\n")
    at = [i + 1 for i, line in enumerate(lines) if re.search(r"\b%s\b" % name, line)]
    assert len(at) == 1, (file, name, at)
    return {"file": file, "line": at[0], "tool": tool, "name": name}


def record():
    with tempfile.TemporaryDirectory() as scratch:
        copy = pathlib.Path(scratch) / "tree"
        shutil.copytree(tree, copy)
        subprocess.run(["git", "init", "-q"], cwd=copy, check=True)
        dump = subprocess.run(["lefthook", "dump", "--format", "json"], cwd=copy, check=True, capture_output=True).stdout
    found = [place("lefthook.yml", *c) for text in runs(json.loads(dump)) for c in calls(text)]
    for file in scripts:
        found += [place(file, *c) for c in calls((tree / file).read_text())]
    found.sort(key=lambda c: (c["file"], c["line"], c["name"]))
    names = [c["name"] for c in found]
    assert len(names) == len(set(names))
    out.write_text("[\n" + ",\n".join(json.dumps(c) for c in found) + "\n]\n")
    print(len(found), "calls", sum(n[0] == "w" for n in names), "wrong")


if __name__ == "__main__":
    assert sys.argv[1:] == ["record"], __doc__
    record()
