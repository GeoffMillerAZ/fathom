"""Ask importlib.util.find_spec about the arcs TestPythonInitializerCensus listed.

usage: python3 -I oracle.py PROJECT CENSUS.json ANSWERS.jsonl

Each parent package is imported in a fresh interpreter, under sandbox-exec with
no network and no writes. Answers are appended, so a second start goes on.
At most 1200 parents a project are asked: every k-th in sorted order.
"""

import collections
import concurrent.futures
import json
import os
import subprocess
import sys

LIMIT = 1200
PROFILE = '(version 1)(allow default)(deny network*)(deny file-write*)(allow file-write* (literal "/dev/null"))'
CHILD = """import json, os, sys
roots, parent, names = json.load(sys.stdin)
sys.path[:0] = roots
sys.dont_write_bytecode = True
out, sys.stdout = sys.stdout, sys.stderr
import importlib, importlib.util
answer = {"imported": True, "origins": {}}
try:
    if parent:
        importlib.import_module(parent)
except BaseException:
    answer["imported"] = False
else:
    for name in names:
        try:
            spec = importlib.util.find_spec(name)
            origin = spec.origin if spec else None
            answer["origins"][name] = os.path.realpath(origin) if origin and os.path.isabs(origin) else origin
        except BaseException:
            answer["origins"][name] = None
out.write(json.dumps(answer))
out.flush()
os._exit(0)
"""


def module(path):
    parts = path[:-3].split("/")
    if parts[0] == "src":
        parts = parts[1:]
    return parts[:-1] if parts[-1] == "__init__" else parts


def name_of(arc):
    """The module name under which the import statement reaches the target."""
    parts = module(arc["to"])
    raw = arc["raw"]
    # The reader masks a raw text that climbs more than one folder.
    if raw.startswith(".") or raw == "***":
        return ".".join(parts)
    want = raw.split(".")
    depth = min(len(parts), len(want))
    if parts[:depth] == want[:depth]:
        return ".".join(parts)
    return ".".join(want)


def main():
    project, census, answers = os.path.realpath(sys.argv[1]), sys.argv[2], sys.argv[3]
    with open(census) as f:
        arcs = json.load(f)["arcs"] or []
    wanted = collections.defaultdict(set)
    for arc in arcs:
        name = name_of(arc)
        wanted[name.rpartition(".")[0]].add((name, arc["to"]))
    parents = sorted(wanted)
    step = max(1, -(-len(parents) // LIMIT))
    parents = parents[::step]
    done = {}
    if os.path.exists(answers):
        with open(answers) as f:
            for line in f:
                row = json.loads(line)
                done[row["parent"]] = row
    roots = [project] + [p for p in [os.path.join(project, "src")] if os.path.isdir(p)]

    def ask(parent):
        names = sorted({name for name, _ in wanted[parent]})
        try:
            run = subprocess.run(
                ["sandbox-exec", "-p", PROFILE, sys.executable, "-I", "-B", "-c", CHILD],
                input=json.dumps([roots, parent, names]), capture_output=True, text=True,
                timeout=20, cwd="/", env={"PATH": "/usr/bin:/bin", "HOME": "/var/empty"})
            answer = json.loads(run.stdout)
        except (subprocess.TimeoutExpired, ValueError):
            answer = {"imported": False, "origins": {}}
        return dict(answer, parent=parent)

    with open(answers, "a") as f, concurrent.futures.ThreadPoolExecutor(3) as pool:
        for row in pool.map(ask, [p for p in parents if p not in done]):
            done[row["parent"]] = row
            f.write(json.dumps(row) + "\n")
            f.flush()

    count = collections.Counter(parents=len(parents), step=step)
    wrong = []
    for parent in parents:
        row = done[parent]
        for name, to in sorted(wanted[parent]):
            if not row["imported"]:
                count["parent_failed"] += 1
                continue
            origin = row["origins"].get(name)
            if origin == os.path.join(project, to):
                count["agree"] += 1
            else:
                count["wrong"] += 1
                where = os.path.relpath(origin, project) if origin and os.path.isabs(origin) else origin
                wrong.append((name, to, where))
    print(json.dumps(count, sort_keys=True))
    for item in wrong[:30]:
        print(*item)


main()
