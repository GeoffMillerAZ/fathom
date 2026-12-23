#!/usr/bin/env python3
"""Record pins of changed files in public histories with their native hazards.

    python3 -I record.py TOOLS OUT OWNER/NAME=CHECKOUT...

TOOLS holds node_modules with @actions/workflow-parser. Run from the repository
root. GitHub's workflow parser and BuildKit read both sides. The order is
GitHub's documented rule, restated here from the documentation and not from the
reader. A record names a commit, a path and the two blob ids, and no file text.
The grade fetches the blobs from github.com at those ids.
"""
import collections
import json
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path("calibration/oracles/lang-library/lp2-50c").resolve()
ORACLES = pathlib.Path("calibration/oracles").resolve()
WORKFLOW = re.compile(r"^\.github/workflows/[^/]+\.ya?ml$")
DOCKERFILE = re.compile(r"(^|/)Dockerfile$|\.dockerfile$")
COMMIT = re.compile(r"^[0-9a-fA-F]{40}$")
# The bar is 60 of each and 15 through the workflow block. At most half of a
# count is read in reverse, so a count stops reversing at its forward size.
CAPS = {"widened": 90, "workflow": 30, "narrowed": 90, "weakened": 90, "kept": 90}
EQUAL = 20

# Every scope of GitHub's permissions table with what read-all and write-all
# grant it.
SCOPES = ("actions artifact-metadata attestations checks code-quality contents deployments discussions "
          "id-token issues models packages pages pull-requests repository-projects security-events "
          "statuses vulnerability-alerts").split()
RANK = {"none": 0, "read": 1, "write": 2}
READ_ONLY = {"models", "vulnerability-alerts"}


def levels(block):
    if "all" in block:
        if block["all"] == "read-all":
            return {s: 0 if s == "id-token" else 1 for s in SCOPES}
        if block["all"] == "write-all":
            return {s: 1 if s in READ_ONLY else 2 for s in SCOPES}
        return None
    if any(v not in RANK for v in block["scopes"].values()):
        return None
    named = {s: RANK[v] for s, v in block["scopes"].items()}
    return {s: named.get(s, 0) for s in set(SCOPES) | set(named)}


def permissions(old, new):
    widened, narrowed = [], []
    for job in sorted(old["jobs"].keys() & new["jobs"].keys()):
        sides = []
        for side in (old, new):
            own = side["jobs"][job]
            block = own or side["workflow"]
            sides.append((None, None, None) if block is None else (levels(block), "job" if own else "workflow", block))
        (a, av, ab), (b, bv, bb) = sides
        if a is None or b is None:
            continue
        if any(b.get(s, 0) > a.get(s, 0) for s in a.keys() | b.keys()):
            widened.append({"job": job, "via": bv})
        elif (av, ab.get("all"), ab.get("scopes")) != (bv, bb.get("all"), bb.get("scopes")):
            narrowed.append({"job": job, "via": bv})
    return widened, narrowed


def image_pin(value):
    name, _, digest = value.partition("@")
    last = name.rsplit("/", 1)[-1]
    repo = name[: len(name) - len(last)] + last.split(":")[0]
    return repo, 2 if digest else 1 if ":" in last else 0


def pins(old_sites, new_sites, weaker):
    """Pairs the changed sites of one job and name, in line order."""
    groups = collections.defaultdict(lambda: ([], []))
    for side, sites in enumerate((old_sites, new_sites)):
        for s in sorted(sites, key=lambda s: s["line"]):
            groups[s["job"], s["name"]][side].append(s)
    weakened, kept = [], []
    for (job, _), (before, after) in sorted(groups.items()):
        left = collections.Counter(s["ref"] for s in after)
        removed, matched = [], collections.Counter()
        for s in before:
            if left[s["ref"]] > 0:
                left[s["ref"]] -= 1
                matched[s["ref"]] += 1
            else:
                removed.append(s)
        added = []
        for s in after:
            if matched[s["ref"]] > 0:
                matched[s["ref"]] -= 1
            else:
                added.append(s)
        # A side is unlike when which of its sites is taken changes an answer.
        # Where another pairing could answer differently, nothing is graded.
        unlike_before = any(len({weaker(b["rank"], a["rank"]) for b in removed}) > 1 for a in added)
        unlike_after = any(len({weaker(b["rank"], a["rank"]) for a in added}) > 1 for b in removed)
        if unlike_before and unlike_after or len(removed) != len(added) and (unlike_before or unlike_after):
            continue
        for was, now in zip(removed, added):
            row = {"job": job, "old_line": was["line"], "new_line": now["line"]}
            (weakened if weaker(was["rank"], now["rank"]) else kept).append(row)
    return weakened, kept


def action_sites(read):
    out = []
    for u in read["uses"]:
        name, _, ref = u["value"].partition("@")
        out.append({"job": u["job"], "name": name.lower(), "ref": ref, "line": u["line"],
                    "rank": 1 if COMMIT.match(ref) else 0})
    return out


def image_sites(images):
    out = []
    for i in images:
        if i["value"] == "none" or "$" in i["value"]:
            continue
        name, rank = image_pin(i["value"])
        out.append({"job": i.get("job", ""), "name": name, "ref": i["value"], "line": i["line"], "rank": rank})
    return out


def verdict(path, old, new):
    out = {"widened": [], "narrowed": [], "weakened": [], "kept": []}
    weaker = lambda was, now: now < was
    if WORKFLOW.match(path):
        out["widened"], out["narrowed"] = permissions(old, new)
        for sites in ((action_sites(old), action_sites(new)), (image_sites(old["images"]), image_sites(new["images"]))):
            weakened, kept = pins(*sites, weaker)
            out["weakened"] += weakened
            out["kept"] += kept
    else:
        stages = [image_sites([{"value": f["value"], "line": f["line"]} for f in side]) for side in (old, new)]
        out["weakened"], out["kept"] = pins(*stages, weaker)
    return out


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True).stdout


def candidates(name, repo):
    log = git(repo, "log", "--no-merges", "--no-renames", "--diff-filter=M", "--raw", "--no-abbrev",
              "--format=commit %H", "--", ".github/workflows", "*Dockerfile", "*.dockerfile").decode()
    commit = ""
    for line in log.splitlines():
        if line.startswith("commit "):
            commit = line.split()[1]
        elif line.startswith(":"):
            meta, path = line.split("\t", 1)
            old, new = meta.split()[2:4]
            if WORKFLOW.match(path) or DOCKERFILE.search(path):
                yield {"project": name, "commit": commit, "path": path, "old": old, "new": new, "repo": repo}


def native(tools, rows):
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


def counts(found):
    return {"widened": len(found["widened"]), "workflow": sum(w["via"] == "workflow" for w in found["widened"]),
            "narrowed": len(found["narrowed"]), "weakened": len(found["weakened"]), "kept": len(found["kept"])}


def main():
    tools, out = pathlib.Path(sys.argv[1]).resolve(), pathlib.Path(sys.argv[2]).resolve()
    seen, read = set(), []
    with tempfile.TemporaryDirectory() as directory:
        number = 0
        for spec in sys.argv[3:]:
            name, repo = spec.split("=", 1)
            batch = []
            for row in candidates(name, repo):
                if (row["old"], row["new"]) in seen:
                    continue
                seen.add((row["old"], row["new"]))
                sources = [git(repo, "cat-file", "blob", row[s]) for s in ("old", "new")]
                if any(len(s) > 40000 for s in sources):
                    continue
                row["files"] = []
                for source in sources:
                    number += 1
                    file = pathlib.Path(directory, str(number))
                    file.write_bytes(source)
                    row["files"].append(str(file))
                batch.append(row)
            for start in range(0, len(batch), 200):
                part = batch[start:start + 200]
                facts = native(tools, part)
                for row in part:
                    if all(f in facts for f in row["files"]):
                        row["sides"] = [facts[f] for f in row["files"]]
                        read.append(row)
            print(name, len(batch), file=sys.stderr)

    # Forward readings first, then reversed ones for what is still short. Within
    # a pass, projects take turns so none fills the record alone.
    queues = collections.defaultdict(list)
    for row in read:
        queues[row["project"]].append(row)
    order = [row for turn in range(max(map(len, queues.values()))) for q in queues.values() for row in q[turn:turn + 1]]
    have, forward, records, taken, equal = collections.Counter(), collections.Counter(), [], set(), 0
    for reverse in (False, True):
        for i, row in enumerate(order):
            if i in taken:
                continue
            sides = row["sides"][::-1] if reverse else row["sides"]
            found = verdict(row["path"], *sides)
            n = counts(found)
            if reverse:
                # A reversed reading may not pass the forward count.
                wanted = any(n[k] and have[k] < CAPS[k] and have[k] + n[k] <= 2 * forward[k] for k in n)
                over = any(have[k] - forward[k] + n[k] > forward[k] for k in n if k != "workflow")
                if not wanted or over:
                    continue
            elif not any(n.values()):
                if equal >= EQUAL or sides[0] == sides[1]:
                    continue
                equal += 1
            elif not any(n[k] and have[k] < CAPS[k] for k in n):
                continue
            taken.add(i)
            have.update(n)
            if not reverse:
                forward.update(n)
            # Only what the grade reads: the changes that stay unflagged are
            # counts, and an empty field is left out.
            found["narrowed"], found["kept"] = len(found["narrowed"]), len(found["kept"])
            records.append({"project": row["project"], "commit": row["commit"][:12], "path": row["path"],
                            "old": row["old"], "new": row["new"],
                            **{k: v for k, v in {"reverse": reverse, **found}.items() if v}})
    records.sort(key=lambda r: (r["project"], r["commit"], r["path"]))
    out.write_bytes("".join(json.dumps(r, sort_keys=True, separators=(",", ":")) + "\n" for r in records).encode())
    print(len(records), "pairs", "have", dict(have), "forward", dict(forward), "equal", equal)


main()
