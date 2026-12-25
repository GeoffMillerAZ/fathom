"""Read the two keys of each repair at the parent commit. usage: python3 -I parents.py HIST WORK ENGINE

ENGINE is a fathom-lang of the graded commit. Each commit is saved in WORK and is not read again."""

import collections
import json
import pathlib
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent


def main(hist, work, engine):
    hist, work = pathlib.Path(hist), pathlib.Path(work)
    work.mkdir(exist_ok=True)
    total = collections.Counter()
    for line in (HERE / "repairs.tsv").read_text().splitlines():
        repo, revision, _, old, new = line.split("\t")
        tree, saved = work / f"{repo}-{revision}", work / f"{repo}-{revision}.json"
        if not saved.exists():
            tree.mkdir(exist_ok=True)
            packed = subprocess.run(["git", "-C", str(hist / repo), "archive", revision + "^"], capture_output=True, check=True)
            subprocess.run(["tar", "-x", "-C", str(tree)], input=packed.stdout, check=True)
            ran = subprocess.run([engine, "envjoin", "-root", str(tree)], capture_output=True, text=True, timeout=300)
            saved.write_text(ran.stdout)
        keys = {k["key"]: k["outcome"] for k in json.loads(saved.read_text())["keys"]}
        for key in (old, new):
            outcome = keys.get(key, "absent")
            unmatched = outcome.endswith("-unmatched")
            total.update(["keys", outcome] + ["read-or-written-unmatched"] * unmatched)
            print(repo, revision, key, outcome)
    print(dict(total))


if __name__ == "__main__":
    main(*sys.argv[1:])
