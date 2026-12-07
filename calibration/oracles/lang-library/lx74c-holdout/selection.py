"""Read the named Markdown history from verified Git objects."""
import argparse
import json
from pathlib import Path
import subprocess

REGULAR = {b"100644", b"100755"}

def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args])

def changed(repo, commit):
    parent = git(repo, "rev-parse", f"{commit}^1").decode().strip()
    records = git(repo, "diff", "--no-renames", "--diff-filter=M", "--raw",
                  "--no-abbrev", "-z", parent, commit, "--", "*.md").split(b"\0")
    if records[-1] != b"" or len(records) % 2 != 1:
        raise ValueError("malformed raw git diff")
    rows = []
    for header, path in zip(records[:-1:2], records[1:-1:2]):
        old_mode, new_mode, before, after, status = header.split()
        if status != b"M" or not path.endswith(b".md"):
            raise ValueError("Git returned an unexpected change kind or extension")
        if old_mode[1:] in REGULAR and new_mode in REGULAR:
            rows.append({"parent": parent, "commit": commit, "path": path.decode("utf8"),
                         "before": before.decode("ascii"), "after": after.decode("ascii")})
    return rows
