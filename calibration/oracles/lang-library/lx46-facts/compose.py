#!/usr/bin/env python3
"""Compare the facts projection to the public source views on pinned snapshots."""

import argparse
from hashlib import sha1, sha256
import json
import os
from pathlib import Path
import re
import subprocess

IMAGE = {
    "image.registry", "image.repository", "image.tag", "image.digest",
    "image.pin_class", "image.value_class",
}
ACTIONS = {
    "gha.uses.reference", "gha.uses.pin_class",
    "gha.workflow.permissions", "gha.job.permissions",
}
GRANT = re.compile(r"gha\.(?:workflow|job)\.permissions\..+\.grant")


def run(cli, verb, *args, workers="2"):
    env = {**os.environ, "GOMAXPROCS": workers}
    result = subprocess.run([cli, verb, *args], capture_output=True, env=env, timeout=90)
    if result.returncode:
        partial_tree = verb in {"facts", "inventory", "links"} and b"tree read incomplete; see skipped paths" in result.stderr
        partial_files = verb in {"extract", "resources", "deps"}
        if result.returncode != 1 or not (partial_tree or partial_files):
            raise RuntimeError(f"{verb} exited {result.returncode}: {result.stderr.decode()}")
    if not result.stdout:
        raise RuntimeError(f"{verb} produced no JSON: {result.stderr.decode()}")
    return json.loads(result.stdout), result.stdout


def admitted(dialect, key):
    return key in IMAGE or (dialect == "github-actions" and (key in ACTIONS or GRANT.fullmatch(key)))


def compare_subject(cli, name, root, paths, capabilities):
    header = ["-root", root]
    got, wire = run(cli, "facts", *header, workers="1")
    assert run(cli, "facts", *header, workers="4")[1] == wire, (name, "worker output")
    assert "checks" not in got and got["unavailable_sections"] == [
        {"name": "checks", "state": "unmeasured", "reason": "syntax-check-view-not-published"}], name
    inventory = run(cli, "inventory", *header)[0]
    assert got["inventory"] == inventory["inputs"], (name, "inventory")
    assert got["files_read"] == inventory["files_read"], (name, "files read")
    assert all(skip in got["skipped"] for skip in inventory["skipped"]), (name, "skipped disclosures")
    links = run(cli, "links", *header)[0]["links"]
    unresolved = [row for row in links if row["status"] == "unknown"]
    assert got["links"] == unresolved and got["deferred_link_sites"] == len(links) - len(unresolved), (name, "links")

    actual_files = {row["path"]: row for row in got["files"]}
    assert sorted(actual_files) == sorted(paths), (name, "files")
    source, _ = run(cli, "extract", "-in-process", "-walk", *header, *paths)
    for row in source["files"]:
        actual = actual_files[row["path"]]
        original = row.get("result") or {}
        dialect = original.get("dialect", "")
        assert actual["dialect"] == dialect, (name, row["path"], "dialect")
        assert actual["capabilities"] == capabilities.get(dialect, []), (name, row["path"], "capabilities")
        facts = [fact for fact in original.get("facts", []) if admitted(dialect, fact["key"])]
        assert actual.get("facts", []) == facts, (name, row["path"], "facts")
        gaps = [
            {key: gap.get(key, "") for key in ("from", "edge", "reason", "line")}
            for gap in original.get("unresolved", [])
            if admitted(dialect, gap["edge"]) or (dialect == "dockerfile" and gap["edge"] == "docker.from")
        ]
        assert actual.get("unresolved", []) == gaps, (name, row["path"], "unresolved")

    independent_deps = run(cli, "deps", *header, *paths)[0]["files"]
    expected_deps = [row for row in independent_deps if row["dialect"]]
    assert got["dependencies"] == expected_deps, (name, "complete dependency path set")
    assert not any(row["trusted"] or (row["complete"] and not row["measured"]) for row in got["dependencies"]), (name, "dependency trust")
    resource_paths = [p for p in paths if Path(p).suffix.lower() in {".tf", ".tofu", ".json", ".yaml", ".yml", ".template"}
                      and not actual_files[p].get("error") and actual_files[p].get("skipped") not in {"binary", "generated"}]
    if resource_paths:
        rows = run(cli, "resources", *header, *resource_paths)[0]["files"]
        supported = [row for row in rows if not row.get("error", "").startswith("iac: no reader for ")]
        assert got["resources"] == supported, (name, "resources")
    else:
        assert not got["resources"], (name, "unselected resources")
    return sha256(wire).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--facts-cli", type=Path, required=True)
    parser.add_argument("--inputs", type=Path, required=True)
    parser.add_argument("--trees", type=Path, required=True)
    args = parser.parse_args()
    matrix, _ = run(args.facts_cli, "capabilities")
    capabilities = {dialect["id"]: [{key: value for key, value in cap.items() if key in {"name", "state", "reason"}}
                                   for cap in dialect["capabilities"]]
                    for dialect in matrix["dialects"]}

    expected = json.loads(args.inputs.read_bytes())
    assert len(expected) >= 20 and sum(row["files"] for row in expected) >= 200
    for entry in expected:
        name = entry["subject"]
        root = args.trees / name
        paths = [path for path, _ in entry["path_blobs"]]
        assert sorted(paths) == sorted(path.relative_to(root).as_posix() for path in root.rglob("*") if path.is_file())
        for path, oid in entry["path_blobs"]:
            data = (root / path).read_bytes()
            assert sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest() == oid, (name, path)
        digest = compare_subject(args.facts_cli, name, root, paths, capabilities)
        print(name, entry["revision"], len(paths), digest, flush=True)
    print(f"{len(expected)} trees and {sum(row['files'] for row in expected)} files agree.")


if __name__ == "__main__":
    main()
