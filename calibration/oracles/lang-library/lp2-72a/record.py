#!/usr/bin/env python3
"""Record pins of changed files in public histories with their native fact changes.

    python3 -I record.py TOOLS OUT OWNER/NAME=CHECKOUT...

TOOLS holds node_modules with @actions/workflow-parser. Run from the repository
root. A record names a commit, a path and the two blob ids, and no file text.
The grade fetches the blobs from github.com at those ids.
"""
import collections
import json
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path("calibration/oracles/lang-library/lp2-72a").resolve()
ORACLES = pathlib.Path("calibration/oracles").resolve()
WORKFLOW = re.compile(r"^\.github/workflows/[^/]+\.ya?ml$")
DOCKERFILE = re.compile(r"(^|/)Dockerfile(\.[^/]*)?$")
CAPS = {"reference": 170, "permission": 150, "image": 170}
EQUAL = 140


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True).stdout


def candidates(name, repo):
    log = git(repo, "log", "--no-merges", "--no-renames", "--diff-filter=M", "--raw", "--no-abbrev",
              "--format=commit %H", "--", ".github/workflows", "*Dockerfile*").decode()
    commit = ""
    for line in log.splitlines():
        if line.startswith("commit "):
            commit = line.split()[1]
        elif line.startswith(":"):
            meta, path = line.split("\t", 1)
            old, new = meta.split()[2:4]
            if WORKFLOW.match(path) or DOCKERFILE.search(path):
                yield {"project": name, "repo": repo, "commit": commit, "path": path, "blobs": (old, new)}


def native(tools, directory, rows):
    workflows = [f for r in rows for f in r["files"] if WORKFLOW.match(r["path"])]
    dockerfiles = [f for r in rows for f in r["files"] if not WORKFLOW.match(r["path"])]
    facts = {}
    if workflows:
        facts.update(json.loads(subprocess.run(["node", HERE / "workflow_facts.mjs", tools, *workflows],
                                               check=True, capture_output=True).stdout))
    if dockerfiles:
        facts.update(json.loads(subprocess.run(["go", "run", HERE / "dockerfrom.go", *dockerfiles],
                                               cwd=ORACLES / "deps-docker", check=True, capture_output=True).stdout))
    return facts


def changes(old, new):
    """The multiset rule: values under one family, unit and key."""
    groups = collections.defaultdict(lambda: ([], []))
    for side, facts in enumerate((old, new)):
        for f in sorted(facts, key=lambda f: (f["line"], f["value"])):
            groups[f["family"], f["unit"], f["key"]][side].append(f)
    out = []
    for (family, unit, key), (before, after) in sorted(groups.items()):
        left = collections.Counter(f["value"] for f in after)
        removed, matched = [], collections.Counter()
        for f in before:
            if left[f["value"]] > 0:
                left[f["value"]] -= 1
                matched[f["value"]] += 1
            else:
                removed.append(f)
        added = []
        for f in after:
            if matched[f["value"]] > 0:
                matched[f["value"]] -= 1
            else:
                added.append(f)
        if len(removed) == 1 and len(added) == 1:
            rows = [("changed", removed[0], added[0])]
        else:
            rows = [("removed", f, None) for f in removed] + [("added", None, f) for f in added]
        for change, was, now in rows:
            if family == "image" and all(f is None or f["value"] == "none" for f in (was, now)):
                continue
            out.append({"family": family, "unit": unit, "key": key, "change": change,
                        "old_line": was["line"] if was else 0, "new_line": now["line"] if now else 0})
    return out


def main():
    tools, out = pathlib.Path(sys.argv[1]).resolve(), pathlib.Path(sys.argv[2]).resolve()
    seen, records, have, equal = set(), [], collections.Counter(), collections.Counter()
    queues = {}
    for spec in sys.argv[3:]:
        name, repo = spec.split("=", 1)
        queues[name] = candidates(name, repo)
    share = EQUAL // len(queues) + 1
    with tempfile.TemporaryDirectory() as directory:
        number = 0
        while queues and (any(have[f] < CAPS[f] for f in CAPS) or sum(equal.values()) < EQUAL):
            # Projects take turns, a batch each, so none fills the record alone.
            for name in list(queues):
                batch = []
                for row in queues[name]:
                    if row["blobs"] in seen:
                        continue
                    seen.add(row["blobs"])
                    sources = [git(row["repo"], "cat-file", "blob", b) for b in row["blobs"]]
                    if any(len(s) > 40000 for s in sources):
                        continue
                    row["sources"], row["files"] = sources, []
                    for source in sources:
                        number += 1
                        file = pathlib.Path(directory, str(number))
                        file.write_bytes(source)
                        row["files"].append(str(file))
                    batch.append(row)
                    if len(batch) == 25:
                        break
                if not batch:
                    del queues[name]
                    continue
                facts = native(tools, directory, batch)
                for row in batch:
                    if not all(f in facts for f in row["files"]):
                        continue
                    found = changes(*(facts[f] for f in row["files"]))
                    if found:
                        families = {c["family"] for c in found}
                        if all(have[f] >= CAPS[f] for f in families):
                            continue
                        have.update(c["family"] for c in found)
                    elif equal[name] >= share:
                        continue
                    else:
                        equal[name] += 1
                    records.append({"project": name, "commit": row["commit"], "path": row["path"],
                                    "old": row["blobs"][0], "new": row["blobs"][1], "native": found})
    records.sort(key=lambda r: (r["project"], r["commit"], r["path"]))
    body = "".join(json.dumps(r, sort_keys=True) + "\n" for r in records).encode()
    out.write_bytes(body)
    print(len(records), "pairs", dict(have), "equal", dict(equal))


main()
