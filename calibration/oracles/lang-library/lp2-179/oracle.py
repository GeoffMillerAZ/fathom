"""LP2-179 reading. Compare closure -kinds order with task --summary.

usage: python3 -I oracle.py FATHOM_LANG SHFREE TASK OUT.jsonl REPO...

SHFREE is shfree.go built. Each REPO is a scratch clone holding its tracked .yml
and .yaml files only, under a folder named c. A folder of go-task's testdata is
its own REPO, as that project's tests read it. task only ever sees a copy that SHFREE rewrote, and only
--summary is run. It prints names, paths, lines and counts only. A case already
in OUT.jsonl is not run again.
"""

import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

DANGLING, SUFFIX = 30, "-lp179gone"
NAMES = re.compile(r"(?i)^taskfile(\.dist)?\.ya?ml$")
fathom, shfree, task, out = sys.argv[1:5]
repos = sys.argv[5:]
done = {}
if os.path.exists(out):
    with open(out) as f:
        for line in f:
            case = json.loads(line)
            done[case["id"]] = case


def save(case):
    done[case["id"]] = case
    with open(out, "a") as f:
        f.write(json.dumps(case, sort_keys=True) + "\n")


def run(args, cwd=None, env=None):
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, text=True, timeout=120)


def closure(repo, seed, reverse=False):
    args = [fathom, "closure", "-root", repo, "-kinds", "order"]
    got = run(args + (["-reverse"] if reverse else []) + [seed])
    return json.loads(got.stdout) if got.stdout else None


def tree(repo):
    """The folder under the c/ folder of the scratch copies."""
    return repo.split("/c/", 1)[1]


def prefix_of(path):
    """A symbol key starts with its file's stem."""
    return os.path.splitext(os.path.basename(path))[0] + "."


def name_of(node):
    path, key = node.removeprefix("s:").split("#", 1)
    return key.removeprefix(prefix_of(path))


def summary(copy, path, name):
    """The dependencies task --summary prints for one task, or None if it refuses."""
    env = {"PATH": "/usr/bin:/bin", "HOME": copy}
    folder = os.path.join(copy, os.path.dirname(path))
    got = run([task, "-t", os.path.basename(path), "--summary", name], cwd=folder, env=env)
    if got.returncode != 0:
        return None
    deps, inside = [], False
    for line in got.stdout.split("\n"):
        if line == "dependencies:":
            inside = True
        elif inside and line.startswith(" - "):
            deps.append(line[3:])
        else:
            inside = False
    return deps


def rewritten(repo):
    copy = tempfile.mkdtemp()
    shutil.copytree(repo, copy, symlinks=True, dirs_exist_ok=True, ignore=shutil.ignore_patterns(".git"))
    subprocess.run([shfree, copy], check=True)
    return copy


edges = []
for repo in repos:
    label = tree(repo)
    paths = sorted(
        os.path.relpath(os.path.join(d, f), repo)
        for d, _, files in os.walk(repo)
        for f in files
        if NAMES.match(f) and not os.path.islink(os.path.join(d, f))
    )
    copy = rewritten(repo)
    for path in paths:
        ident = f"file {label} {path}"
        if ident not in done:
            answer = closure(repo, path)
            prefix = "s:" + path + "#" + prefix_of(path)
            tasks = sorted(n["id"] for n in (answer or {}).get("nodes", []) if n["id"].startswith(prefix))
            case = {"id": ident, "repo": label, "path": path, "complete": bool(answer and answer["complete"])}
            case["stops"] = sorted({s["code"] + " " + s["reason"] for t in (answer or {}).get("stoppers", []) for s in t["stops"]})
            arcs = {
                (name_of(a["from"]), name_of(a["to"])): (a["line"], a["from"])
                for a in (answer or {}).get("arcs", [])
                if a["kind"] == "order" and a["from"].startswith(prefix)
            }
            want, refused = set(), []
            for node in tasks:
                name = name_of(node)
                if name == os.path.basename(path):
                    continue
                deps = summary(copy, path, name)
                if deps is None:
                    refused.append(name)
                else:
                    want |= {(name, d) for d in deps}
            # An arc of a task that task refused to summarise is not compared.
            compared = {a: v for a, v in arcs.items() if a[0] not in refused}
            case["tasks"], case["refused"] = len(tasks), refused
            case["native"] = len(want)
            case["equal"] = sorted([f, t, *compared[(f, t)]] for f, t in want & set(compared))
            case["native_only"] = sorted(want - set(compared))
            case["arcs_only"] = sorted(set(compared) - want)
            save(case)
        case = done[ident]
        edges += [(repo, path, f, t, line, node) for f, t, line, node in case["equal"]]
    shutil.rmtree(copy)

# Fixed rule: of the equal edges in repo, path and name order whose line holds the
# name once as a word, every k-th, DANGLING in all.
def word(target):
    return rb"(?<![\w:.-])" + re.escape(target.encode()) + rb"(?![\w:.-])"


def lines_of(repo, path):
    with open(os.path.join(repo, path), "rb") as f:
        return f.read().split(b"\n")


seedable = [e for e in edges if len(re.findall(word(e[3]), lines_of(e[0], e[1])[e[4] - 1])) == 1]
want = min(DANGLING, len(seedable))
for repo, path, source, target, line, node in [seedable[j * len(seedable) // want] for j in range(want)]:
    label = tree(repo)
    ident = f"dangle {label} {path} {source} {target}"
    if ident in done:
        continue
    full = os.path.join(repo, path)
    with open(full, "rb") as f:
        original = f.read()
    lines = original.split(b"\n")
    at = re.search(word(target), lines[line - 1]).end()
    lines[line - 1] = lines[line - 1][:at] + SUFFIX.encode() + lines[line - 1][at:]
    case = {"id": ident, "repo": label, "path": path, "line": line}
    try:
        with open(full, "wb") as f:
            f.write(b"\n".join(lines))
        answer = closure(repo, node)
        case["complete"] = answer["complete"]
        stops = [s for t in answer["stoppers"] for s in t["stops"]]
        case["stop_on_line"] = any(s["code"] == "order-unresolved" and s["line"] == line for s in stops)
        copy = rewritten(repo)
        case["native_reports"] = target + SUFFIX in (summary(copy, path, source) or [])
        shutil.rmtree(copy)
    finally:
        with open(full, "wb") as f:
            f.write(original)
    save(case)

files = [c for c in done.values() if c["id"].startswith("file ")]
seeds = [c for c in done.values() if c["id"].startswith("dangle ")]
for label in sorted({c["repo"].split("/")[0] for c in files}):
    some = [c for c in files if c["repo"].split("/")[0] == label]
    print(
        label, "files", len(some), "complete", sum(c["complete"] for c in some),
        "tasks", sum(c["tasks"] for c in some), "refused", sum(len(c["refused"]) for c in some),
        "native", sum(c["native"] for c in some), "equal", sum(len(c["equal"]) for c in some),
        "native_only", sum(len(c["native_only"]) for c in some),
        "arcs_only", sum(len(c["arcs_only"]) for c in some),
        "complete_with_difference", sum(c["complete"] and bool(c["native_only"] or c["arcs_only"]) for c in some),
    )
print("seedable", len(seedable), "seeded", len(seeds), "incomplete", sum(not c["complete"] for c in seeds),
      "stop_on_line", sum(c["stop_on_line"] for c in seeds), "native_reports", sum(c["native_reports"] for c in seeds))
