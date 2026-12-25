"""LP2-170 reading. Compare closure -kinds order with actionlint and docker compose config.

usage: python3 -I oracle.py FATHOM_LANG ACTIONSNEEDS DOCKER_COMPOSE OUT.jsonl REPO...

ACTIONSNEEDS is actionsneeds.go built in a scratch module with
github.com/rhysd/actionlint. Each REPO is a scratch clone: the run edits one
line at a time and puts it back. It prints names, paths, lines and counts only.
A case already in OUT.jsonl is not run again. To keep the run short, give each
REPO as a copy of the clone that holds its tracked .yml, .yaml and .env files only: no other
file holds an order edge.
"""

import glob
import json
import os
import re
import subprocess
import sys

DANGLING, SUFFIX = 70, "-lp170gone"
fathom, actionsneeds, compose, out = sys.argv[1:5]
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


def run(args, cwd=None):
    return subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=300)


def closure(repo, seed, reverse=False):
    args = [fathom, "closure", "-root", repo, "-kinds", "order"]
    got = run(args + (["-reverse"] if reverse else []) + [seed])
    return json.loads(got.stdout) if got.stdout else None


def stem(path):
    """The prefix the reader puts on the symbol keys of a file."""
    return os.path.splitext(os.path.basename(path))[0] + "."


def name_of(node, path):
    """The job or service name of a symbol node ID, without its ~ twin mark."""
    return re.sub(r"~\d+$", "", node.split("#", 1)[1].removeprefix(stem(path)))


def subjects(repo):
    """Workflow files and Compose files, sorted."""
    flows = glob.glob(".github/workflows/*.y*ml", root_dir=repo, include_hidden=True)
    comps = [
        p
        for p in glob.glob("**/*compose*.y*ml", root_dir=repo, recursive=True)
        if re.fullmatch(r"(docker-)?compose([.-].*)?\.ya?ml", os.path.basename(p))
    ]
    return [(p, "ci") for p in sorted(flows)] + [(p, "compose") for p in sorted(comps)]


def native(repo, path, kind):
    """(edges as (from, to) pairs, or None where the native tool refuses)."""
    if kind == "ci":
        got = run([actionsneeds, path], cwd=repo)
        return {(e["from"], e["to"]) for e in json.loads(got.stdout)["edges"]}
    got = run([compose, "-f", path, "--profile", "*", "config", "--format", "json", "--no-interpolate"], cwd=repo)
    if got.returncode != 0:
        return None
    services = json.loads(got.stdout).get("services", {})
    return {(name, to) for name, s in services.items() for to in s.get("depends_on", {})}


def refused(repo, path, kind, name):
    """Does the native tool report the dangling name?"""
    if kind == "ci":
        return bool(json.loads(run([actionsneeds, path], cwd=repo).stdout)["dangling"])
    got = run([compose, "-f", path, "--profile", "*", "config", "--quiet"], cwd=repo)
    return got.returncode != 0 and name in got.stderr


edges = []
for repo in repos:
    label = os.path.basename(repo)
    for path, kind in subjects(repo):
        ident = f"file {label} {path}"
        if ident not in done:
            answer = closure(repo, path)
            prefix = "s:" + path + "#"
            arcs = {
                (name_of(a["from"], path), name_of(a["to"], path)): (a["line"], a["from"])
                for a in answer["arcs"]
                if a["kind"] == "order" and a["from"].startswith(prefix)
            }
            want = native(repo, path, kind)
            case = {"id": ident, "repo": label, "path": path, "kind": kind, "complete": answer["complete"]}
            case["stops"] = sorted({s["code"] + " " + s["reason"] for t in answer["stoppers"] for s in t["stops"]})
            case["refused"] = want is None
            if want is not None:
                case["native"] = len(want)
                case["equal"] = sorted([f, t, *arcs[(f, t)]] for f, t in want & set(arcs))
                case["native_only"] = sorted(want - set(arcs))
                case["arcs_only"] = sorted(set(arcs) - want)
            save(case)
        case = done[ident]
        edges += [(repo, path, kind, f, t, line, node) for f, t, line, node in case.get("equal", [])]

# Fixed rule: of the equal edges in repo, path and name order, every k-th of each
# kind, up to DANGLING in all, half of them Compose where there are enough.
by_kind = {k: [e for e in edges if e[2] == k] for k in ("ci", "compose")}
picked = []
for i, kind in enumerate(("compose", "ci")):
    want = min(len(by_kind[kind]), (DANGLING + 1) // 2 if i == 0 else DANGLING - len(picked))
    picked += [by_kind[kind][j * len(by_kind[kind]) // want] for j in range(want)]

for repo, path, kind, source, target, line, node in picked:
    label = os.path.basename(repo)
    ident = f"dangle {label} {path} {source} {target}"
    if ident in done:
        continue
    full = os.path.join(repo, path)
    with open(full, "rb") as f:
        original = f.read()
    lines = original.split(b"\n")
    name = rb"(?<![\w-])" + re.escape(target.encode()) + rb"(?![\w-])"
    found = list(re.finditer(name, lines[line - 1]))
    case = {"id": ident, "repo": label, "path": path, "kind": kind, "line": line, "seeded": bool(found)}
    if found:
        at = found[-1].end()
        lines[line - 1] = lines[line - 1][:at] + SUFFIX.encode() + lines[line - 1][at:]
        try:
            with open(full, "wb") as f:
                f.write(b"\n".join(lines))
            # The arc's own node ID names one twin of a shared key.
            answer = closure(repo, node)
            case["complete"] = answer["complete"]
            stops = [s for t in answer["stoppers"] for s in t["stops"]]
            case["declared"] = not any(s["reason"] == "undeclared-symbol" for s in stops)
            case["unresolved"] = any(s["code"] == "order-unresolved" and s["line"] == line for s in stops)
            case["native_reports"] = refused(repo, path, kind, target + SUFFIX)
        finally:
            with open(full, "wb") as f:
                f.write(original)
    save(case)

files = [c for c in done.values() if c["id"].startswith("file ")]
seeds = [c for c in done.values() if c["id"].startswith("dangle ") and c["seeded"]]
for label in sorted({c["repo"] for c in files}):
    for kind in ("ci", "compose"):
        some = [c for c in files if c["repo"] == label and c["kind"] == kind]
        if some:
            print(
                label, kind, "files", len(some), "refused", sum(c["refused"] for c in some),
                "complete", sum(c["complete"] for c in some),
                "equal", sum(len(c.get("equal", [])) for c in some),
                "native_only", sum(len(c.get("native_only", [])) for c in some),
                "arcs_only", sum(len(c.get("arcs_only", [])) for c in some),
            )
print("seeded", len(seeds), "incomplete", sum(not c["complete"] for c in seeds),
      "declared", sum(c["declared"] for c in seeds),
      "stop_on_line", sum(c["unresolved"] for c in seeds),
      "native_reports", sum(c["native_reports"] for c in seeds))
