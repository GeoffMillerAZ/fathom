#!/usr/bin/env python3
"""Check every missing link against git for row LP2-128.

  fathom-lang links -root TREE > links.json
  python3 -I check.py TREE links.json

TREE is a git checkout. A missing answer is false when `git ls-tree` holds its path, when
`git check-ignore` matches it, or when it is at or under a submodule. Prints the counts, then one
line per answer to read by hand: family, file, line, path looked for. Exits 1 on a false answer.
"""
import json
import subprocess
import sys


def git(tree, *args):
    return subprocess.run(["git", "-C", tree, *args], capture_output=True, text=True, timeout=600)


def main(tree, report):
    held, modules = set(), []
    for entry in git(tree, "ls-tree", "-r", "-t", "-z", "HEAD").stdout.split("\0"):
        if entry:
            meta, name = entry.split("\t", 1)
            held.add(name)
            if meta.split()[1] == "commit":
                modules.append(name)
    with open(report) as handle:
        rows = [link for link in json.load(handle)["links"] if link["status"] == "missing"]
    false = []
    for link in rows:
        path = link["target"]["path"]
        # Exit 1 is "not ignored". A directory pattern needs the trailing slash.
        ignored = any(git(tree, "check-ignore", "--no-index", "-q", "--", p).returncode != 1
                      for p in (path, path + "/"))
        if path in held or ignored or any(path == m or path.startswith(m + "/") for m in modules):
            false.append(path)
    print("missing %d, in ls-tree, ignored or submodule %d" % (len(rows), len(false)))
    for link in rows:
        print(link["family"], link["from"]["path"], link["line"], link["target"]["path"])
    sys.exit(1 if false else 0)


if __name__ == "__main__":
    main(*sys.argv[1:])
