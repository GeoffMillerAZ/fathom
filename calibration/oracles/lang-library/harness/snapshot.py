"""Freeze Fathom's public projections and plan frontier from one clean revision.

This is an offline measurement. A matching digest identifies the bytes replayed.
It does not authenticate a producer or certify support.
"""

import hashlib
import json
import re
import sqlite3
import subprocess
from pathlib import Path

from inventory import check, project


def read_input(data):
    def unique(pairs):
        fields = dict(pairs)
        check(len(fields) == len(pairs), "duplicate JSON field")
        return fields

    def nonfinite(token):
        raise ValueError("nonfinite value " + token)

    return json.loads(data, object_pairs_hook=unique, parse_constant=nonfinite)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def binary_revision(info, name, rev):
    lines = [line.strip().split("\t", 1) for line in info.splitlines()]
    check(
        [record[1] for record in lines if record[0] == "path"]
        == ["github.com/geoffmilleraz/fathom/cmd/" + name],
        "unexpected binary " + name,
    )
    flags = [record[1] for record in lines if record[0] == "build"]
    for key, value in (("vcs.revision", rev), ("vcs.modified", "false")):
        check(
            [f for f in flags if f.startswith(key + "=")] == [key + "=" + value],
            name + " has no unique clean version for " + key,
        )


def store_revision(db, root, rev):
    # Read the same direct-mode scratch store that plans status and next use.
    conn = sqlite3.connect(db.resolve().as_uri() + "?mode=ro", uri=True)
    try:
        conn.execute("BEGIN")
        rows = conn.execute(
            "SELECT path, indexed_commit, indexed_at FROM service_meta WHERE service_id='fathom'"
        ).fetchall()
        check(len(rows) == 1, "missing or ambiguous index")
        path, commit, stamp = rows[0]
        check(
            path and Path(path).resolve() == root and commit == rev and stamp > 0,
            "wrong worktree or revision in the scratch index",
        )
        states = conn.execute("SELECT state FROM ingest_state WHERE service_id='fathom'").fetchall()
        check(states in ([], [("complete",)]), "ingest still active")
        return stamp
    finally:
        conn.close()


def tracked_evidence(root, rows, tracked):
    paths = set()
    for row in rows:
        evidence = row["evidence"]
        if evidence.get("reading"):
            paths.add(evidence["reading"])
        nested = evidence.get("evidence", [])
        if isinstance(nested, dict):
            if nested.get("reading"):
                paths.add(nested["reading"])
        else:
            paths.update(e["path"] for e in nested if "path" in e)
    results = {}
    for name in sorted(paths):
        file = root / name
        check(
            name in tracked
            and file.resolve() == file
            and file.is_relative_to(root)
            and file.is_file(),
            "missing or untracked evidence " + name,
        )
        results[name] = digest(file.read_bytes())
    return results


def leaf(out, name):
    path = out / name
    check(
        name == path.name and name not in (".", "..") and not path.is_symlink(),
        "bad source " + name,
    )
    return path


def receipt(rev, out, names):
    check(re.fullmatch("[0-9a-f]{40}", rev), "invalid commit")
    return {
        "schema": 1,
        "commit": rev,
        "sources": {name: digest(leaf(out, name).read_bytes()) for name in sorted(names)},
    }


def load_bound(out, rev, manifest, expected):
    check(manifest["schema"] == 1 and manifest["commit"] == rev, "wrong measurement revision")
    check(set(expected) == set(manifest["sources"]), "incomplete measurement")
    result = {}
    for name, sha in manifest["sources"].items():
        data = leaf(out, name).read_bytes()
        check(digest(data) == sha, "changed source " + name)
        result[name] = read_input(data)
    check(result["support.json"]["commit"] == rev, "mixed support revision")
    return result


def plan_rows(paths, rollups, tasks):
    """Preserve the plan's own eligibility and leases. A plan row is not a capability."""
    status = {r["plan"]: r for r in rollups}
    check(len(status) == len(rollups) and status.keys() == set(paths), "missing or duplicate plan")
    work = {}
    for task in tasks or []:
        path = task["plan"]
        check(path in status and task["id"] and "/" not in task["id"], "invalid plan identity")
        key = f"plan/{Path(path).stem}/{task['id']}"
        state = task["state"]
        check(
            key not in work
            and state in ("open", "in-progress", "claimed-failing", "claimed-unknown"),
            "invalid or duplicate plan item " + key,
        )
        held = (
            task.get("eligible") is not True
            or task.get("leased")
            or task.get("replan")
            or task.get("blocked_on")
            or state != "open"
        )
        work[key] = dict(
            key=key, reported=state, state="blocked" if held else "unknown", evidence=task
        )
    for path, row in status.items():
        check(
            not row.get("not_measured") and not row.get("measured_stale"), "unmeasured plan " + path
        )
        check(
            sum(
                row[k]
                for k in (
                    "proven",
                    "open",
                    "claimed_unproven",
                    "deferred_with_trigger",
                    "skipped_other",
                )
            )
            == row["total"],
            "unbalanced plan " + path,
        )
        states = [entry["reported"] for entry in work.values() if entry["evidence"]["plan"] == path]
        opened = sum(s in ("open", "in-progress") for s in states)
        check(
            opened == row["open"] and len(states) - opened == row["claimed_unproven"],
            "inconsistent frontier " + path,
        )
    return [work[k] for k in sorted(work)]


def plans(root):
    # An explicit scope, including tool plans outside the breadth queue. Keep
    # disallowed, deferred and operational work separate from the fact count.
    names = {
        "dependency-edges",
        "dependency-licenses",
        "game-development-support",
        "lang-library",
        "provider-matrix",
        "reader-coverage",
        "repository-facts",
        "rule-selection",
        "support-matrix",
        "test-intelligence",
    }
    paths = {f"docs/plans/{name}.md" for name in names}
    for prefix in ("language-", "library-", "iac-"):
        paths.update(str(p.relative_to(root)) for p in (root / "docs/plans").glob(prefix + "*.md"))
    check(all((root / p).is_file() for p in paths), "missing scoped plan")
    return sorted(paths)


def command(*args, timeout=600):
    return subprocess.check_output(args, timeout=timeout)


def clean_head():
    rev = command("git", "rev-parse", "HEAD").decode().strip()
    check(not command("git", "status", "--porcelain"), "clean checkout required")
    return rev


def collect(out, binaries, root, db):
    # Source JSON is kept separately for exact replay. A partial collection has
    # no manifest and cannot be resumed as a qualified snapshot.
    rev = clean_head()
    stamp = store_revision(db, root, rev)
    for name, binary in binaries.items():
        binary_revision(command("go", "version", "-m", binary).decode(), name, rev)
    selected = plans(root)
    cli = binaries["fathom"]
    lang = binaries["fathom-lang"]
    flags = ["--store", db, "--service", "fathom", "--json"]
    for path in selected:
        flags.extend(["--plan", path])
    calls = {
        "support.json": [cli, "support", "--root", root, "--json"],
        "dialects.json": [lang, "dialects", "-json"],
        "capabilities.json": [lang, "capabilities"],
        "status.json": [cli, "plans", "status", *flags],
        "next.json": [cli, "plans", "next", *flags],
    }
    for name, args in calls.items():
        data = command(*args)
        read_input(data)
        (out / name).write_bytes(data)
    for name, path in FILES.items():
        (out / name).write_bytes((root / path).read_bytes())
    manifest = receipt(rev, out, SOURCES)
    manifest["store_indexed_at"] = stamp
    manifest["plans"] = {p: digest((root / p).read_bytes()) for p in selected}
    rows, audit = replay(root, out, rev, manifest)
    from cells import measure

    jobs, holes = measure(
        binaries["indexbench"],
        binaries["indexbench"].parent,
        read_input((out / "capabilities.json").read_bytes()),
        read_input((out / "bands.json").read_bytes()),
    )
    check(
        clean_head() == rev and stamp == store_revision(db, root, rev),
        "inputs changed during collection",
    )
    for name, data in artifacts(rows, audit, {"candidates": jobs, "gaps": holes}).items():
        (out / name).write_bytes(data)
        manifest.setdefault("derived", {})[name] = digest(data)
    (out / "manifest.new").write_bytes(canonical(manifest))
    return len(rows), len(jobs), len(holes)


def artifacts(rows, audit, cells):
    """Bind every projected row to a disposition, with no assumed prior timings."""
    from backlog import account

    work = account(rows, cells["candidates"], {})
    return {
        "matrix.jsonl": b"".join(canonical(r) for r in rows),
        "backlog.jsonl": b"".join(canonical(r) for r in work),
        "cells.json": canonical(cells),
        "audit.json": canonical(audit),
    }


def canonical(obj):
    return (json.dumps(obj, sort_keys=True, allow_nan=False) + "\n").encode()


FILES = {
    "raw.json": "pkg/lang/capabilities.json",
    "bands.json": "docs/plans/language-bringup.bands.json",
    "breadth.json": "docs/plans/language-breadth.queue.json",
}
SOURCES = sorted(
    [*FILES, "support.json", "dialects.json", "capabilities.json", "status.json", "next.json"]
)


def replay(root, out, rev, manifest):
    from cells import audit_raw

    inputs = load_bound(out, rev, manifest, SOURCES)
    for name, path in FILES.items():
        check(
            manifest["sources"][name] == digest((root / path).read_bytes()), "source drift " + name
        )
    check(
        manifest["plans"] == {p: digest((root / p).read_bytes()) for p in plans(root)}, "plan drift"
    )
    matrix = inputs["capabilities.json"]
    rows = project(
        queue=inputs["breadth.json"],
        bands=inputs["bands.json"],
        support=inputs["support.json"],
        dialects=inputs["dialects.json"],
        capabilities=matrix,
    )
    audit = audit_raw(inputs["raw.json"], matrix)
    files = set(command("git", "ls-files", "-z").decode().split("\0"))
    audit["readings"] = tracked_evidence(root, rows, files)
    rows.extend(plan_rows(manifest["plans"], inputs["status.json"], inputs["next.json"]))
    return sorted(rows, key=lambda row: row["key"]), audit
