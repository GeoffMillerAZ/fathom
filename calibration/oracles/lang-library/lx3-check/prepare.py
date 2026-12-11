#!/usr/bin/env python3
"""Fetch the immutable corpus trees for the LX-3 native replay."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess

import yaml

from replay import DIALECTS

# The three dialects lacking pinned syntax diagnostics retain their small
# behavioral controls. For native grades all declared corpora are eligible.
WITHOUT_NATIVE = {"c", "cpp", "rust"}


def git(root, *args):
    return subprocess.check_output(["git", "-C", root, *args], timeout=180)


def subject(root, item):
    directory = root / item["directory"]
    if not directory.exists():
        directory.mkdir()
        git(directory, "init", "-q")
        git(directory, "remote", "add", "origin", item["url"])
        git(directory, "config", "remote.origin.promisor", "true")
        git(directory, "config", "remote.origin.partialclonefilter", "blob:none")
    if subprocess.run(["git", "-C", directory, "rev-parse", "--verify", "--quiet", "refs/heads/corpus"],
                      capture_output=True).stdout.decode().strip() != item["sha"]:
        git(directory, "fetch", "-q", "--no-tags", "--depth=1", "--filter=blob:none", "origin", item["sha"])
        git(directory, "update-ref", "refs/heads/corpus", "FETCH_HEAD")
    if git(directory, "rev-parse", "refs/heads/corpus").decode().strip() != item["sha"]:
        raise ValueError("wrong pinned tree for " + str(directory.name))
    return item


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--repo", type=Path, required=True)
    p.add_argument("--pins", type=Path, required=True)
    args = p.parse_args()
    args.pins.mkdir(parents=True, exist_ok=True)
    items = []
    for dialect in DIALECTS:
        manifest = yaml.safe_load((args.repo / "calibration/corpus.d" / (dialect + ".yaml")).read_text())
        repos = manifest["repos"][:1] if dialect in WITHOUT_NATIVE else manifest["repos"]
        for i, pin in enumerate(repos, 1):
            items.append(dict(pin, dialect=dialect, directory=dialect if i == 1 else f"{dialect}-{i}"))
    with ThreadPoolExecutor(max_workers=4) as pool:
        fetched = list(pool.map(lambda item: subject(args.pins, item), items))
    (args.pins / "subjects.json").write_text(json.dumps(fetched, indent=2) + "\n")


if __name__ == "__main__":
    main()
