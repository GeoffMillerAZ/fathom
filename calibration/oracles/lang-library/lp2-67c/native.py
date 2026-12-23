"""Record griffe's parameter breakages between pinned releases.

Usage: python -I native.py releases.tsv CORPUS_DIR

CORPUS_DIR must be a temporary folder outside the repository. Wheels are
fetched from PyPI, checked against their pinned SHA-256 and unpacked, one
release per new folder. Nothing from a release is imported or run.

Each output line is one release pair. "pairs" holds every function griffe
compared, as [old file, new file, qualified name]. "breakages" holds its
parameter breakages, as [old file, new file, qualified name, new qualified
name, kind, parameter].
"""

import csv
import hashlib
import importlib.metadata
import io
import json
import logging
import pathlib
import sys
import urllib.request
import zipfile

import griffe
from griffe._internal import diff

KINDS = {
    "PARAMETER_MOVED": "moved",
    "PARAMETER_REMOVED": "removed",
    "PARAMETER_CHANGED_KIND": "kind_changed",
    "PARAMETER_CHANGED_DEFAULT": "default_changed",
    "PARAMETER_CHANGED_REQUIRED": "made_required",
    "PARAMETER_ADDED_REQUIRED": "added_required",
}


def fetch(corpus, project, version, digest):
    root = corpus / f"{project}-{version}"
    if root.is_dir():
        return root
    with urllib.request.urlopen(f"https://pypi.org/pypi/{project}/{version}/json") as reply:
        urls = json.load(reply)["urls"]
    url = next(u["url"] for u in urls if u["digests"]["sha256"] == digest)
    with urllib.request.urlopen(url) as reply:
        data = reply.read()
    if hashlib.sha256(data).hexdigest() != digest:
        raise SystemExit(f"digest mismatch: {project} {version}")
    root.mkdir()
    zipfile.ZipFile(io.BytesIO(data)).extractall(root)
    return root


def key(function):
    name = function.path[len(function.module.path) + 1 :]
    return function.relative_package_filepath.as_posix(), name


def compare(module, old_root, new_root):
    pairs, breakages = set(), set()
    original = diff._function_incompatibilities

    def record(old, new):
        found = list(original(old, new))
        try:
            (old_file, old_name), (new_file, new_name) = key(old), key(new)
        except ValueError:
            return found
        if old_name == new_name:
            pairs.add((old_file, new_file, old_name))
        for breakage in found:
            kind = KINDS.get(breakage.kind.name)
            if kind:
                value = breakage.old_value if breakage.old_value is not None else breakage.new_value
                breakages.add((old_file, new_file, old_name, new_name, kind, value.name))
        return found

    diff._function_incompatibilities = record
    try:
        old, new = (
            griffe.load(module, search_paths=[root], allow_inspection=False, resolve_aliases=True, resolve_external=False)
            for root in (old_root, new_root)
        )
        list(griffe.find_breaking_changes(old, new))
    finally:
        diff._function_incompatibilities = original
    return sorted(pairs), sorted(breakages)


def main():
    logging.disable(logging.CRITICAL)
    table, corpus = sys.argv[1], pathlib.Path(sys.argv[2]).resolve()
    with open(table, newline="") as handle:
        for project, module, old, old_digest, new, new_digest in csv.reader(handle, delimiter="\t"):
            old_root = fetch(corpus, project, old, old_digest)
            new_root = fetch(corpus, project, new, new_digest)
            pairs, breakages = compare(module, old_root, new_root)
            row = {
                "project": project,
                "module": module,
                "old": old_root.name,
                "new": new_root.name,
                "griffe": importlib.metadata.version("griffe"),
                "pairs": pairs,
                "breakages": breakages,
            }
            print(json.dumps(row, sort_keys=True))


if __name__ == "__main__":
    main()
