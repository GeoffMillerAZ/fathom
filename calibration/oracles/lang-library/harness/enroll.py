"""Enroll a frozen inventory, keeping verification and execution separate."""

import os
import re
import sys
import time
from pathlib import Path

from capture import check_snapshot
from inventory import check
from journal import Journal, sha
from priority import calibration
from snapshot import canonical, clean_head, digest, leaf, read_input


def assignment(rev, inventory, rows, batch=None):
    check(sha(rev, 40) and sha(inventory), "unbound assignment")
    priorities = {}
    for row in rows:
        check(("rank" in row) == ("priority" in row), "incomplete priority")
        if "rank" not in row:
            continue
        key, rank, item = row["key"], row["rank"], row["priority"]
        check(
            type(rank) is int
            and rank > 0
            and key not in priorities
            and item["key"] == key
            and re.fullmatch(r"fact/[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*", key)
            and row["state"] == item["state"]
            and row["state"] in ("unknown", "partial"),
            "invalid candidate or rank",
        )
        priorities[key] = rank, item
    n = len(priorities)
    check(n > 0 and sorted(r for r, _ in priorities.values()) == list(range(1, n + 1)), "rank gap")
    ranked = [p for _, p in sorted(priorities.values())]
    # When too few classes remain for the fixed trial, ordinary batches
    # still follow the rank order. Never label those a calibration.
    try:
        sample = calibration(ranked)
    except ValueError:
        if batch is None:
            raise
        sample = []
    selected = [r["key"] for r in sample]
    order = selected + [r["key"] for r in ranked if r["key"] not in selected]
    start = 0
    if batch is not None:
        start, size = batch
        check(
            type(start) is type(size) is int and 0 <= start < n and 1 <= size <= 20, "invalid batch"
        )
        selected = order[start : start + size]
    spec = dict(v=1, rev=rev, inventory=inventory, batch=list(batch) if batch is not None else None)
    spec["queue"] = digest(canonical([rev, inventory, order]))
    scope = digest(canonical([spec, selected]))
    context = dict(**spec, scope=scope)
    parts = []
    for i, key in enumerate(selected, start=start + 1):
        parts.append(
            dict(
                id="grade-" + str(i),
                ask="Record the native grade of " + key + ".",
                where=["docs/bench/readings/library-excellence/lx-1-evidence.json"],
                items=[key],
                says=["passed", "missed", "unmeasured"],
                good=["passed"],
                writes=[],
                model="indexbench-cell-grade",
                limit={"minutes": 20},
                tries=2,
            )
        )
    plan = dict(
        v=1,
        id="baseline-" + scope[:16],
        ask="Measure the selected cells before changing them.",
        job="calibrate",
        at_once=1,
        limit={"minutes": 40 * len(parts)},
        parts=parts,
    )
    return context, plan, order


def measured(snapshot, batch=None):
    root = Path.cwd().resolve()
    rev = clean_head()
    manifest = leaf(snapshot, "manifest.json")
    before = digest(manifest.read_bytes())
    check_snapshot(root, snapshot, rev)
    data = leaf(snapshot, "backlog.jsonl").read_bytes()
    check(
        before == digest(manifest.read_bytes())
        and digest(data) == read_input(manifest.read_bytes())["derived"]["backlog.jsonl"],
        "snapshot changed during enrollment",
    )
    return assignment(rev, before, [read_input(r) for r in data.splitlines()], batch)


def documents(bundle):
    context, plan, _ = bundle
    return {"context.json": canonical(context), "plan.json": canonical(plan)}


def strict_plan(run, bundle):
    check(
        run.resolve() == run and run.name == "baseline-" + bundle[0]["scope"][:16],
        "wrong assignment path",
    )
    check(run.parent.name == "queue-" + bundle[0]["queue"][:16], "wrong journal")
    for name, data in documents(bundle).items():
        check(leaf(run, name).read_bytes() == data, "altered assignment " + name)
    return bundle[1]


def freeze(parent, bundle, now):
    context, plan, keys = bundle
    parent = parent / ("queue-" + context["queue"][:16])
    run = parent / plan["id"]
    check(run.resolve() == run, "unsafe assignment path")
    # Creating the directory reserves initialization. Once it exists, a
    # missing journal needs explicit recovery even for a different batch.
    try:
        parent.mkdir(mode=0o700)
        existing = False
    except FileExistsError:
        existing = True
    db = Journal(
        leaf(parent, "state.sqlite"), context["rev"], context["queue"], 2, existing=existing
    )
    try:
        if not existing:
            db.load(keys, now)
        check(
            [r[0] for r in db.db.execute("SELECT key FROM jobs ORDER BY rowid")] == keys,
            "queue order changed",
        )
        if not run.exists():
            import tempfile

            with tempfile.TemporaryDirectory(dir=parent) as tmp:
                draft = Path(tmp) / "assignment"
                draft.mkdir(mode=0o700)
                for name, data in documents(bundle).items():
                    with (draft / name).open("xb") as out:
                        out.write(data)
                draft.rename(run)
        strict_plan(run, bundle)
    finally:
        db.close()
    return run


def private_snapshot(label):
    check(re.fullmatch(r"[a-zA-Z0-9-]+", label), "invalid snapshot label")
    path = Path.cwd() / "workspace/logs/language-harness" / label
    check(path.resolve(strict=True) == path, "invalid snapshot directory")
    return path


if __name__ == "__main__":
    if len(sys.argv) not in (2, 4):
        raise SystemExit("usage: python3 -B enroll.py SNAPSHOT [START SIZE]")
    os.umask(0o077)
    path = private_snapshot(sys.argv[1])
    batch = tuple(map(int, sys.argv[2:])) or None
    print(freeze(path.parent, measured(path, batch), int(time.time())))
