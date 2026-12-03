#!/usr/bin/env python3
"""Stream the pinned 200-commit LX-5 Go history as JSON Lines."""

import argparse
import base64
import json
from pathlib import Path
import re
import subprocess

COMMIT = re.compile(r"[0-9a-f]{40}")


def git(repo, *args):
    return subprocess.check_output(["git", "-C", repo, *args], timeout=60)


def changed_go_files(repo, base, commit):
    raw = git(repo, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-status",
              "-z", "--diff-filter=AMDT", base, commit, "--", "*.go").split(b"\0")
    if raw[-1] or (len(raw) - 1) % 2:
        raise ValueError("malformed Git name-status record")
    for status, name in zip(raw[:-1:2], raw[1:-1:2], strict=True):
        old_exists, new_exists = status != b"A", status != b"D"
        path = name.decode()
        yield {
            "commit": commit,
            "parent": base,
            "path": path,
            "before": base64.b64encode(git(repo, "show", f"{base}:{path}")).decode() if old_exists else None,
            "after": base64.b64encode(git(repo, "show", f"{commit}:{path}")).decode() if new_exists else None,
        }


def history(repo, pin):
    if not COMMIT.fullmatch(pin):
        raise ValueError("pass the exact 40-character history pin")
    commits = git(repo, "log", "--no-color", "--format=%H", "-n", "200", pin, "--", "*.go").decode().splitlines()
    if len(commits) != 200:
        raise ValueError("history pin does not contain 200 Go-touching commits")
    for commit in commits:
        # Use the actual parent, not the simplified parent of the path-limited log.
        parent = git(repo, "rev-parse", commit + "^1").decode().strip()
        yield from changed_go_files(repo, parent, commit)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, required=True)
    parser.add_argument("--pin", required=True)
    args = parser.parse_args()
    for record in history(args.repo, args.pin):
        print(json.dumps(record, separators=(",", ":")))


if __name__ == "__main__":
    main()
