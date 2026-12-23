#!/usr/bin/env python3
"""Record the native sites of public workflows and Dockerfiles, and what the
native parsers see change under each mutant.

    python3 -I record.py FATHOM_LANG TOOLS OUT OWNER/NAME=CHECKOUT...

FATHOM_LANG is a built binary. TOOLS holds node_modules with
@actions/workflow-parser. Run from the repository root. A record names a commit,
a path, a blob id, the lines of the native sites and one digest of the mutants
the native parsers passed, and no file text. The grade fetches the blobs from
github.com at those ids.
"""
import collections
import hashlib
import json
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path("calibration/oracles/lang-library/lp2-61a").resolve()
ORACLES = pathlib.Path("calibration/oracles").resolve()
WORKFLOW = re.compile(r"^\.github/workflows/[^/]+\.ya?ml$")
DOCKERFILE = re.compile(r"(^|/)(Dockerfile|[^/]+\.dockerfile)$")


def run(*args, cwd=None):
    return subprocess.run(args, check=True, capture_output=True, cwd=cwd).stdout


def native(tools, names, workflow):
    if not names:
        return {}
    if workflow:
        return json.loads(run("node", HERE / "workflow_nodes.mjs", tools, *names))
    return json.loads(run("go", "run", HERE / "dockernodes.go", *names, cwd=ORACLES / "deps-docker"))


def differing(old, new):
    """The nodes of old that new holds differently, or None when the shapes differ."""
    if [n["path"] for n in old] != [n["path"] for n in new]:
        return None
    return [(a, b) for a, b in zip(old, new) if a["value"] != b["value"]]


def as_named(operator, was, now):
    if operator == "raise-grant":
        return was == "read" and now == "write"
    if operator == "pin-to-branch":
        return now == was[:-40] + "refs/heads/fathom-mutant"
    return "@" in was and now == was.rsplit("@", 1)[0]


OPERATORS = ("pin-to-branch", "raise-grant", "drop-digest")


def compact(records):
    """One line per project, then one per file: path, blob, digest and the native
    site lines of each operator. The digest is over the mutants, in listed order,
    in which the parsers saw exactly the named node change."""
    project = ""
    for r in records:
        if r["project"] != project:
            project = r["project"]
            yield {"project": project, "commit": r["commit"]}
        passed = "".join(m["sha256"] for m in r["mutants"] if m["changed"] == 1 and m["named"])
        yield [r["path"], r["blob"], hashlib.sha256(passed.encode()).hexdigest()[:16],
               *(sorted(s["line"] for s in r["sites"] if s["operator"] == o) for o in OPERATORS)]


def main():
    binary, tools, out = (pathlib.Path(a).resolve() for a in sys.argv[1:4])
    records, total = [], collections.Counter()
    for spec in sys.argv[4:]:
        project, repo = spec.split("=", 1)
        commit = run("git", "-C", repo, "rev-parse", "HEAD").decode().strip()
        tree = run("git", "-C", repo, "ls-tree", "-r", "-z", "HEAD").decode().split("\0")
        files = []
        for entry in filter(None, tree):
            meta, path = entry.split("\t", 1)
            mode, _, blob = meta.split()
            if mode != "120000" and (WORKFLOW.match(path) or DOCKERFILE.search(path)):
                files.append((path, blob))
        with tempfile.TemporaryDirectory() as directory:
            root = pathlib.Path(directory)
            names = {True: [], False: []}
            for i, (path, blob) in enumerate(files):
                copy = root / str(i) / path
                copy.parent.mkdir(parents=True)
                copy.write_bytes(run("git", "-C", repo, "cat-file", "blob", blob))
                names[bool(WORKFLOW.match(path))].append(str(copy))
            before = {**native(tools, names[True], True), **native(tools, names[False], False)}
            mutated = {True: [], False: []}
            pending = []
            for i, (path, blob) in enumerate(files):
                copy = root / str(i) / path
                if str(copy) not in before:
                    total["files the native parser rejects"] += 1
                    continue
                listed = json.loads(run(binary, "mutants", "-root", root / str(i), path))
                sites = before[str(copy)]["sites"]
                if not sites and not listed["mutants"]:
                    continue
                record = {"project": project, "commit": commit, "path": path, "blob": blob,
                          "sites": [{"operator": s["operator"], "line": s["line"]} for s in sites], "mutants": []}
                records.append(record)
                src = copy.read_bytes()
                for j, mutant in enumerate(m for m in listed["mutants"] if "edit" in m):
                    edit = mutant["edit"]
                    text = src[:edit["start"]] + edit["replacement"].encode() + src[edit["end"]:]
                    target = root / f"{i}-{j}" / path
                    target.parent.mkdir(parents=True)
                    target.write_bytes(text)
                    mutated[bool(WORKFLOW.match(path))].append(str(target))
                    row = {"operator": mutant["operator"], "line": mutant["line"],
                           "sha256": hashlib.sha256(text).hexdigest()}
                    record["mutants"].append(row)
                    pending.append((str(copy), str(target), row))
            after = {**native(tools, mutated[True], True), **native(tools, mutated[False], False)}
            for original, target, row in pending:
                changed = differing(before[original]["nodes"], after[target]["nodes"]) if target in after else None
                row["changed"] = -1 if changed is None else len(changed)
                named = False
                if changed is not None and len(changed) == 1:
                    was, now = changed[0]
                    named = as_named(row["operator"], was["value"], now["value"]) and any(
                        s["operator"] == row["operator"] and s["line"] == row["line"] and s["path"] == was["path"]
                        for s in before[original]["sites"])
                row["named"] = named
    records.sort(key=lambda r: (r["project"], r["path"]))
    out.write_text("".join(json.dumps(r, separators=(",", ":")) + "\n" for r in compact(records)))
    for r in records:
        for s in r["sites"]:
            total[s["operator"]] += 1
        for m in r["mutants"]:
            total["named " + str(m["named"])] += 1
    print(dict(total))


if __name__ == "__main__":
    main()
