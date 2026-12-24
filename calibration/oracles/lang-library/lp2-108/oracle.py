#!/usr/bin/env python3
"""Record what go-task runs on the seeded tree of TestTaskAliasesAgreeWithGoTask.

  python3 -I oracle.py pkg/lang/view/testdata/taskaliases pkg/lang/view/testdata/taskaliases.native.json

Needs task. The tree is written by hand, so it runs without a sandbox. Every listed name and alias must pass
`task --dry` and every seeded wrong name must be one go-task says does not exist. Output holds names only.
"""
import json
import subprocess
import sys

WRONG = ["dd", "o1", "dp", "nn", "n", "d0", "hid", "flat:fmt", "a:deep", "al:dp", "s:d", "here:dp",
         "a:nn:nope", "sb:default:x", "b:default"]


def task(tree, *args):
    return subprocess.run(["task", "--dir", tree, *args], capture_output=True, text=True, timeout=60,
                          stdin=subprocess.DEVNULL)


def main(tree, out):
    listed = json.loads(task(tree, "--list-all", "--json").stdout)["tasks"]
    tasks = sorted(({"name": t["name"], "aliases": sorted(set(t.get("aliases") or []))} for t in listed),
                   key=lambda t: t["name"])
    runs = sorted({n for t in tasks for n in [t["name"], *t["aliases"]]})
    for name in runs:
        p = task(tree, "--dry", name)
        if p.returncode != 0:
            sys.exit("go-task does not run " + name)
    for name in WRONG:
        if "does not exist" not in task(tree, "--dry", name).stderr:
            sys.exit("go-task knows " + name)
    with open(out, "w") as f:
        json.dump({"tasks": tasks, "runs": runs, "wrong": sorted(WRONG)}, f, indent=1)
        f.write("\n")
    print(len(tasks), "tasks,", len(runs), "names run,", len(WRONG), "wrong")


if __name__ == "__main__":
    main(*sys.argv[1:])
