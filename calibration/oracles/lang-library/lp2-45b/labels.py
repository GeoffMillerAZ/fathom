"""Labels real refactor commits from git show --color-moved. Reads no fathom output.

Usage: python3 -I labels.py CLONES | gzip -n9 > labels.json.gz

A row is a declaration line removed from one file whose name is added in
another. It is labelled a move when it has one destination and more of its
removed lines are colored moved than not. Every proposed row was
then read against the two versions of its declaration. EXCLUDED holds the rows
the labeller refused.
"""

import json
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

DECL = re.compile(r"^(?:func\s+(?:\((?:\w+\s+)?\*?(\w+)[^)]*\)\s+)?(\w+)|type\s+(\w+)|\s*(?:async\s+)?def\s+(\w+)|\s*class\s+(\w+))")

# (commit prefix, name): a shared name and not a move of one declaration.
EXCLUDED = {
    ("583bc01cc9f3", "newListPostings"),  # a test helper of the same name
    ("979aea1d49f3", "addTypeAndUnitLabels"),  # rewritten for a test
    ("812889f3903c", "Variable"),  # more edited than moved
    # The rows below were refused in the second reading, after the first fathom run.
    ("839378d5cbe1", "connect"),  # a test helper and a new function of the same name
    # The body went elsewhere or was written anew. Only the name is kept.
    ("2944f7c3abac", "AddRemote"),
    ("2944f7c3abac", "Remotes"),
    ("2944f7c3abac", "RemotesForPath"),
    ("2944f7c3abac", "SetRemoteResolution"),
    ("2944f7c3abac", "UpdateRemoteURL"),
    ("5efc0c825fe8", "updateIssue"),
    ("cacff4ad6d57", "AliasConfig"),
    ("cacff4ad6d57", "AliasConfig.Add"),
    ("cacff4ad6d57", "AliasConfig.All"),
    ("cacff4ad6d57", "AliasConfig.Delete"),
    ("e7102f9d84da", "DisplayWidth"),
    ("e7102f9d84da", "FuzzyAgo"),
    ("e7102f9d84da", "Pluralize"),
    # An example inside a docstring, not a declaration.
    ("1d8b53f78257", "double"),
    ("1d8b53f78257", "example"),
    ("1d8b53f78257", "index"),
    ("1d8b53f78257", "is_prime"),
    ("1d8b53f78257", "load_user"),
    ("1d8b53f78257", "page_not_found"),
    ("1d8b53f78257", "reverse"),
    ("1d8b53f78257", "special_exception_handler"),
}


def rows(repo, sha):
    out = subprocess.run(
        ["git", "-C", repo, "-c", "color.diff.old=red", "-c", "color.diff.new=green",
         "-c", "color.diff.oldMoved=magenta", "-c", "color.diff.newMoved=cyan", "show", "--first-parent",
         "--no-renames", "--color=always", "--color-moved=plain", "--format=", "-U0", sha, "--", "*.go", "*.py"],
        capture_output=True, check=True).stdout.decode(errors="replace")
    old = new = cur = None
    removed, added = {}, set()
    for line in out.split("\n"):
        codes = [c for x in re.findall(r"\x1b\[([0-9;]*)m", line) for c in x.split(";")]
        plain = re.sub(r"\x1b\[[0-9;]*m", "", line)
        if plain.startswith("diff --git"):
            old, new, cur = plain.split()[2][2:], plain.split()[3][2:], None
            continue
        if plain.startswith(("---", "+++", "@@")) or not plain or plain[0] not in "+-":
            cur = None
            continue
        found = DECL.match(plain[1:])
        if found:
            name = found[2] or found[3] or found[4] or found[5]
            if found[1]:
                name = found[1] + "." + name
            cur = (plain[0], name)
            if plain[0] == "-":
                removed[(old, name)] = [0, 0]
            else:
                added.add((new, name))
        if cur and cur[0] == "-" == plain[0] and (old, cur[1]) in removed:
            removed[(old, cur[1])][0 if "35" in codes else 1] += 1
    for (path, name), (moved, edited) in sorted(removed.items()):
        to = sorted(q for q, n in added if n == name and q != path and (q, n) not in removed)
        if (path, name) not in added and len(to) == 1 and moved > edited:
            yield {"name": name, "from": path, "to": to[0]}


def main():
    clones = sys.argv[1]
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "subjects.json")) as f:
        subjects = json.load(f)
    out = []
    for subject in subjects:
        repo = os.path.join(clones, subject["name"])
        shas = subprocess.run(
            ["git", "-C", repo, "rev-list", "--first-parent", "--min-parents=1", "-n", str(subject["count"]), subject["commit"]],
            capture_output=True, check=True, text=True).stdout.split()
        with ThreadPoolExecutor(3) as pool:
            proposed = list(pool.map(lambda sha: list(rows(repo, sha)), shas))
        for sha, found in zip(shas, proposed):
            moves = [r for r in found if (sha[:12], r["name"]) not in EXCLUDED]
            if moves:
                out.append({"subject": subject["name"], "commit": sha, "moves": moves})
    json.dump(out, sys.stdout, indent=1)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
