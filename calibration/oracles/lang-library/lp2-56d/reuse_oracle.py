#!/usr/bin/env python3
"""Record what `reuse lint --json` lists per file, from file headers only.

Usage: reuse_oracle.py REUSE_BINARY OUT.json NAME=DIR...
Each DIR is a clean checkout at a pinned commit in a temporary folder. REUSE.toml, .reuse/dep5 and
*.license files are removed from it first, because they can replace what a header states.
The output holds written values, which may be comment text, so it stays out of the repository.
"""
import json
import os
import subprocess
import sys


def git(root, *args):
    return subprocess.run(["git", "-C", root, *args], check=True, capture_output=True).stdout


def record(reuse, name, root):
    commit = git(root, "rev-parse", "HEAD").decode().strip()
    for folder, _, files in os.walk(root):
        for file in files:
            path = os.path.join(folder, file)
            if file == "REUSE.toml" or file.endswith(".license") or path.endswith(".reuse/dep5"):
                os.remove(path)
    # git's own text and binary classification.
    # git grep -I lists the checked-out files that git does not call binary. It reads only those,
    # so a sparse checkout of a partial clone fetches nothing more.
    listed = git(root, "grep", "-I", "-l", "-z", "-e", "")
    text = {path.decode("utf-8", "surrogateescape") for path in listed.split(b"\0") if path}
    run = subprocess.run([reuse, "--root", root, "lint", "--json"], capture_output=True)
    files = {}
    for entry in json.loads(run.stdout)["files"]:
        path = entry["path"]
        values = [e["value"] for e in entry["spdx_expressions"] if e["source"] == path]
        files[path] = {"values": values, "text": path in text}
    return {"name": name, "commit": commit, "root": os.path.abspath(root), "files": files}


subjects = [record(sys.argv[1], *arg.split("=", 1)) for arg in sys.argv[3:]]
with open(sys.argv[2], "w", encoding="utf-8") as out:
    json.dump(subjects, out, sort_keys=True)
