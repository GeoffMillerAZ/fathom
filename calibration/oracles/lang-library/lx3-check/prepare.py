#!/usr/bin/env python3
"""Fetch the immutable corpus trees for the LX-3 native replay."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess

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
    p.add_argument("--repo", type=Path)
    p.add_argument("--pins", type=Path, required=True)
    args = p.parse_args()
    if args.repo is None:
        p.error("--repo is required for the original replay")
    import yaml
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


def later(argv):
    from later_population import admitted_projects, census_clone, load_prereg, project_prefix

    parser = argparse.ArgumentParser(description="Prepare only the authorized Python project prefix")
    for name in ("prereg", "pins", "reserve", "repos", "run"):
        parser.add_argument("--" + name, required=True, type=Path)
    parser.add_argument("--prereg-sha", required=True)
    parser.add_argument("--diagnostics", type=Path)
    parser.add_argument("--withheld", type=Path)
    parser.add_argument("--projects", type=int, choices=range(1, 6), required=True)
    parser.add_argument("--previous-stock-sha")
    parser.add_argument("--previous-exercise-sha")
    args = parser.parse_args(argv)
    prereg = load_prereg(args.prereg, args.prereg_sha, args.diagnostics, withheld_path=args.withheld)
    initial, tail = admitted_projects(prereg, args.pins, args.reserve)
    projects = project_prefix(args.run, prereg, args.prereg_sha, initial, tail, args.projects,
                              args.previous_stock_sha, args.previous_exercise_sha)
    if prereg["originals"] == "all":
        for project in projects:
            census_clone(args.repos, project)
        return
    args.repos.mkdir(parents=True, exist_ok=True)
    for project in projects:
        directory = args.repos / project["directory"]
        if directory.is_symlink():
            raise ValueError("project pin directory is a symlink")
        if directory.exists() and git(directory, "remote", "get-url", "origin").decode().strip() != project["url"]:
            raise ValueError("wrong origin for " + directory.name)
        subject(args.repos, project)


if __name__ == "__main__":
    import sys

    if sys.argv[1:2] == ["later"]:
        later(sys.argv[2:])
    else:
        main()
