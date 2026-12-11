#!/usr/bin/env python3
"""Bind syntax grades to an exact door and check the withheld CLI wire output."""

import argparse
import base64
from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path, PurePosixPath
import subprocess

from replay import DIALECTS, invoke, tally
from receipt_counts import check_state, published_digest as receipt_digest, verify_compact_receipt, verify_native_disclosure, verify_reading_counts


reading_path = Path(__file__).resolve().parents[4] / "docs/bench/readings/library-excellence/lx-3-check.md"


def load_reading(path):
    """The reading's exact bytes as text: no newline translation, so a CRLF row stays a CRLF row."""
    return path.read_bytes().decode("utf-8")


def published_digest():
    return receipt_digest(load_reading(reading_path), "Per-case receipt")


def load_receipts(replay, expected):
    data = (replay / "cases.json").read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError("aggregate does not match the published receipt digest")
    groups = defaultdict(list)
    for case in json.loads(data):
        groups[case["dialect"]].append(case)
    for dialect, cases in groups.items():
        shard = replay / f"{dialect}-cases.json"
        if shard.is_file() and json.loads(shard.read_text()) != cases:
            raise ValueError(f"{dialect} receipt shard differs from the published aggregate")
    return dict(groups)


def validate_positions(positions, count):
    if not isinstance(positions, list) or len(positions) != min(count, 50):
        raise ValueError("invalid syntax diagnostic count")
    for site in positions:
        if not isinstance(site, dict):
            raise ValueError("invalid syntax diagnostic object")
        if (site.keys() - {"line", "column", "end_line", "kind", "expected"}
                or site.get("kind") not in ("error", "missing")
                or ("expected" in site and not isinstance(site["expected"], str))
                or any(type(site.get(k)) is not int or site[k] < 0 for k in ("line", "column", "end_line"))):
            raise ValueError("invalid syntax diagnostic shape")


def frozen_inputs(dialect, cases, scratch):
    i = 0
    for case in cases:
        if "sha256" not in case:
            continue
        path = PurePosixPath(case["path"])
        file = scratch / f"{dialect}-{i:04d}-{path.name}"
        i += 1
        raw = file.read_bytes()
        if hashlib.sha256(raw).hexdigest() != case["sha256"]:
            raise ValueError(f"replay input mismatch: {dialect}/{path}")
        siblings = []
        if dialect == "helm" and "templates" in path.parts:
            siblings = [(path.parents[1] / "Chart.yaml").as_posix()]
        yield case, raw, siblings


def verify_raw(door, inputs):
    requests = [
        dict(Path=case["path"], Source=base64.b64encode(raw).decode(),
             Siblings=siblings, Oracle="go" if case["dialect"] == "go" else "", Tree=True)
        for case, raw, siblings in inputs
    ]
    actual = json.loads(invoke([door], json.dumps(requests).encode(), timeout=2400))
    observed_keys = ("dialect", "observed", "count", "incomplete", "skipped")
    for (case, _, _), observed in zip(inputs, actual, strict=True):
        keys = (*observed_keys, "native") if case["dialect"] == "go" else observed_keys
        if any(case["door"][k] != observed[k] for k in keys):
            raise ValueError(f"exact grammar projection differs: {case['dialect']}/{case['path']} {case['mutation']}")
        validate_positions(observed.get("positions"), observed["count"])
        if type(observed.get("tree_dependent")) is not bool or type(observed.get("alone_dialect")) is not str:
            raise ValueError(f"raw door gave no tree verdict: {case['dialect']}/{case['path']}")
    return actual


def wire(cli, verb, root, paths, rows=False, strict=False):
    args = [cli, verb, "-root", str(root)]
    if rows:
        args += ["-rows"]
    if strict:
        args += ["-strict"]
    result = subprocess.run([*args, *paths], capture_output=True, timeout=2400)
    if result.returncode or result.stderr:
        raise ValueError(f"unexpected {verb} exit {result.returncode}")
    return result.stdout


def verify_wire(base, candidate, tree, inputs, withheld):
    selected = defaultdict(list)
    for case, raw, siblings in inputs:
        if case["mutation"] != "original" or case["door"]["native"] is not True:
            continue
        if not withheld and (
            not case["door"]["observed"] or case["door"]["count"] or siblings
            or case["door"]["dialect"] != case["dialect"]
        ):
            continue
        selected[case["origin"]].append((case["path"], raw))
    report = Counter()
    for identity, paths in sorted(selected.items()):
        root = tree / identity
        for path, raw in paths:
            f = root / path
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_bytes(raw)
        for i in range(0, len(paths), 96):
            names = [p for p, _ in paths[i:i+96]]
            for rows in (False, True):
                before = wire(base, "extract", root, names, rows=rows)
                after = wire(candidate, "extract", root, names, rows=rows)
                if before != after:
                    raise ValueError(f"wire projection changed: {root.name}/{names[0]}, rows={rows}")
            if withheld:
                result = json.loads(wire(candidate, "check", root, names, strict=True))
                for row, path in zip(result["files"], names, strict=True):
                    check = (row["path"], row["checked"], row["check_state"], row["reason"],
                             row["syntax_error_count"], row["syntax_errors"])
                    if check != (path, False, "ceiling", "grammar-false-alarms", 0, []):
                        raise ValueError(f"withholding failed: {root.name}/{path}")
                    report["withheld"] += 1
            report["byte_identical"] += len(names)
    return dict(report)


def check_projection(case, row, states, positions, tree=False, alone=""):
    """Compare one dispatched check row with what the raw door read.

    F160-R3(T): a file the tree decides (tree=True, from the raw door's own
    two-read test) reads unobserved with the dialect the file alone has (the
    raw door read it with the case's siblings, which the check never sees)."""
    raw = case["door"]
    dialect = alone if tree else raw["dialect"]
    state = states.get(dialect, "unmeasured")
    withheld = state == "ceiling"
    if tree:
        withheld, state = False, "unobserved"
        checked, count, incomplete, clean = False, 0, True, False
        reason, advisory = "needs-tree-context", True
        positions = []
    else:
        checked = raw["observed"] and not raw["skipped"] and not withheld
        count = 0 if withheld else raw["count"]
        incomplete = raw["incomplete"] or not checked
        clean = not incomplete and count == 0
        reason = "grammar-false-alarms" if withheld else ""
        advisory = not clean and state != "proven"
    expected = (case["path"], dialect, checked, state, clean, incomplete, advisory, reason, count)
    observed = tuple(row[k] for k in ("path","dialect","checked","check_state","clean","incomplete")) + (
        row.get("advisory",False), row.get("reason",""), row["syntax_error_count"])
    flags = (row["checked"], row["clean"], row["incomplete"], row.get("advisory", False))
    if (observed != expected or row.get("error") != "" or type(row["syntax_error_count"]) is not int
            or any(type(flag) is not bool for flag in flags)):
        raise ValueError(f"dispatched syntax projection differs: {case['dialect']}/{case['path']} {case['mutation']}")
    validate_positions(row.get("syntax_errors"), count)
    if row["syntax_errors"] != ([] if withheld or tree else positions):
        raise ValueError(f"dispatched syntax diagnostic differs: {case['dialect']}/{case['path']} {case['mutation']}")


def verify_candidate(cli, tree, inputs, states, observations):
    """Run the candidate's check on every input, alone in a directory.

    The check reads the file named and nothing around it, so no marker file is
    written. The raw door reports which files the tree decides."""
    groups = defaultdict(list)
    for (case, raw, siblings), observed in zip(inputs, observations, strict=True):
        groups[case["origin"],case["mutation"]].append((case,raw,siblings,observed["positions"],observed["tree_dependent"],observed["alone_dialect"]))
    total = unobserved = 0
    for (origin,mutation), items in sorted(groups.items()):
        root = tree / origin / mutation
        for case, raw, *_ in items:
            target = root / case["path"]
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(raw)
        for i in range(0,len(items),96):
            batch = items[i:i+96]
            result = json.loads(wire(cli, "check", root, [case["path"] for case, *_ in batch]))
            for (case, _, _, positions, tree_dependent, alone), row in zip(batch, result["files"], strict=True):
                check_projection(case, row, states, positions, tree=tree_dependent, alone=alone)
                total += 1
                unobserved += tree_dependent
    return {"dispatched_check_cases": total, "tree_context_unobserved": unobserved}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--replay", type=Path, required=True)
    p.add_argument("--raw-door", required=True)
    p.add_argument("--base-cli")
    p.add_argument("--candidate-cli")
    p.add_argument("--wire-tree", type=Path)
    p.add_argument("--check-tree", type=Path)
    p.add_argument("--dialect", action="append", choices=DIALECTS)
    a = p.parse_args()
    if a.wire_tree and not (a.base_cli and a.candidate_cli):
        p.error("wire proof needs both CLIs and a scratch tree")
    if a.check_tree and not a.candidate_cli:
        p.error("the dispatched proof needs a candidate CLI")
    if a.wire_tree and not a.check_tree:
        a.check_tree = a.wire_tree / "dispatched"
    dialects = a.dialect or DIALECTS
    aggregate_digest = published_digest()
    receipts = load_receipts(a.replay, aggregate_digest)
    stats = dict(tally([case for group in receipts.values() for case in group], receipts))
    states = {dialect: check_state(row) for dialect, row in stats.items()}
    reading = load_reading(reading_path)
    compact = reading_path.with_name(reading_path.stem + "-cases.json").read_bytes()
    verify_compact_receipt(reading, compact, receipts, aggregate_digest)
    verify_reading_counts(reading, stats)
    verify_native_disclosure(reading, receipts)
    output = {}
    for dialect in dialects:
        cases = receipts[dialect]
        inputs = list(frozen_inputs(dialect, cases, a.replay))
        observations = verify_raw(a.raw_door, inputs)
        position_bytes = json.dumps([o["positions"] for o in observations], sort_keys=True,
                                    separators=(",", ":")).encode()
        report = {"exact_grammar_cases": len(inputs),
                  "raw_position_digest": hashlib.sha256(position_bytes).hexdigest()}
        ceiling = states[dialect] == "ceiling"
        if a.check_tree:
            report.update(verify_candidate(a.candidate_cli, a.check_tree / dialect, inputs, states, observations))
        if a.wire_tree:
            report.update(verify_wire(a.base_cli, a.candidate_cli, a.wire_tree / dialect, inputs, ceiling))
        output[dialect] = report
        print(dialect, report, flush=True)
    print(json.dumps(output, sort_keys=True))


if __name__ == "__main__":
    main()
