"""Record what go-task answers on the seeded tree of LP2-109.

Run from the repository root: python3 -I calibration/oracles/lang-library/lp2-109/oracle.py record
"""

import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

TREE = pathlib.Path("pkg/lang/view/testdata/taskcalls")
OUT = TREE.with_name("taskcalls.native.json")


def task(root, *args):
    return subprocess.run(["task", *args], cwd=root, capture_output=True, text=True, timeout=60)


def called(summary):
    """The names a task's summary calls, as go-task merged them."""
    names, section = [], None
    for line in summary.splitlines():
        if line in ("dependencies:", "commands:"):
            section = line
        elif section == "dependencies:" and line.startswith(" - "):
            names.append(line[3:])
        elif section == "commands:" and (call := re.fullmatch(r" - (?:Task:|task) (\S+)", line)):
            names.append(call.group(1))
    return names


def record():
    with tempfile.TemporaryDirectory() as scratch:
        root = pathlib.Path(scratch).resolve() / "tree"
        shutil.copytree(TREE, root)
        listed = json.loads(task(root, "--list-all", "--json").stdout)["tasks"]
        runs, fails, targets = [], {}, {}
        declared = {}
        for t in listed:
            at = [pathlib.Path(t["location"]["taskfile"]).relative_to(root).as_posix(), t["location"]["line"]]
            for name in [t["name"], *t["aliases"]]:
                declared[name] = at
        for name in sorted(t["name"] for t in listed):
            if "*" in name:
                continue
            summary = task(root, "--summary", name).stdout
            targets[name] = {c: declared[c] for c in called(summary) if c in declared}
            done = task(root, "--dry", name)
            if done.returncode == 0:
                runs.append(name)
                continue
            missing = re.search(r'Task "([^"]*)" does not exist', done.stderr)
            if not missing:
                sys.exit(f"{name}: failed for another reason")
            fails[name] = missing.group(1)
    version = task(".", "--version").stdout.strip()
    OUT.write_text(json.dumps({"go_task": version, "runs": runs, "missing": fails, "targets": targets, "names": declared},
                              indent=1, sort_keys=True) + "\n")


if sys.argv[1:] == ["record"]:
    record()
else:
    sys.exit(__doc__)
