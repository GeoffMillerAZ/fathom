#!/usr/bin/env python3
"""Compare frozen LX-53c replay files and emit aggregate-only evidence."""

import argparse
import collections
import hashlib
import json
from pathlib import Path


def sha256(path):
    h = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def read_jsonl(path):
    rows = []
    with path.open(encoding="utf-8") as source:
        for line in source:
            rows.append(json.loads(line))
    return rows


def read_json(path):
    with path.open(encoding="utf-8") as source:
        return json.load(source)


def symbol_key(symbol):
    return json.dumps(symbol, sort_keys=True, separators=(",", ":"))


def membership_index(rows, frozen):
    indexed = {}
    for row in rows:
        identity = (row["pool"], row["path"])
        if identity in indexed:
            raise ValueError("duplicate frozen membership")
        indexed[identity] = row
    if indexed.keys() != frozen.keys():
        raise ValueError("membership set differs from frozen input")
    for identity, row in indexed.items():
        if row["source_sha256"] != frozen[identity]:
            raise ValueError("membership source digest differs from frozen input")
    return indexed


def membership_pair(before, after, frozen):
    return membership_index(before, frozen), membership_index(after, frozen)


def candidate_expectation(candidate, source, ordinary_kinds):
    offset = candidate["start_byte"]
    name_bytes = candidate["name"].encode("utf-8")
    if offset < 0 or offset + len(name_bytes) > len(source):
        raise ValueError("candidate byte offset out of range")
    if source[offset:offset + len(name_bytes)] != name_bytes:
        raise ValueError("candidate name does not match source bytes")
    keyword = candidate["keyword"]
    if keyword not in {"const", "let", "var"} or keyword not in ordinary_kinds:
        raise ValueError("native keyword or ordinary kind is missing")
    keyword_start = candidate["keyword_start_byte"]
    keyword_end = candidate["keyword_end_byte"]
    if (keyword_start < 0 or keyword_end != keyword_start + len(keyword)
            or keyword_end > len(source) or source[keyword_start:keyword_end] != keyword.encode("ascii")
            or keyword_end > offset):
        raise ValueError("native keyword does not match source bytes")
    line = source.count(b"\n", 0, offset) + 1
    return keyword, ordinary_kinds[keyword], line


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--before", type=Path, required=True)
    parser.add_argument("--after", type=Path, required=True)
    parser.add_argument("--candidates", type=Path, required=True)
    parser.add_argument("--keyword-receipt", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--bindings", type=Path, required=True)
    parser.add_argument("--ordinary-kinds", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()

    before = read_jsonl(args.before)
    after = read_jsonl(args.after)
    candidates = read_jsonl(args.candidates)
    keyword_rows = read_jsonl(args.keyword_receipt)
    candidate_files = [row for row in candidates if "candidate_count" in row]
    candidate_rows = [row for row in candidates if "start_byte" in row]
    if len(candidate_files) != 7331 or len(candidate_rows) != 87:
        raise SystemExit("LX-53c candidate receipt row count mismatch")
    if sum(row["candidate_count"] for row in candidate_files) != len(candidate_rows):
        raise SystemExit("LX-53c candidate counts do not reconcile")
    def candidate_id(row):
        return (row["pool"], row["path"], row["name"], row["start_byte"], row["source_sha256"])

    candidate_ids = [candidate_id(row) for row in candidate_rows]
    keyword_ids = [candidate_id(row) for row in keyword_rows]
    if (len(set(candidate_ids)) != len(candidate_ids)
            or len(set(keyword_ids)) != len(keyword_ids)
            or collections.Counter(candidate_ids) != collections.Counter(keyword_ids)):
        raise SystemExit("LX-53c native keyword receipt does not exactly cover candidates")
    keyword_by_id = {candidate_id(row): row for row in keyword_rows}
    manifest = [
        row for row in read_json(args.manifest)
        if row["dialect"] in ("typescript", "tsx")
    ]
    bindings = read_json(args.bindings)
    manifest_keys = [(row["pool"], row["path"]) for row in manifest]
    if len(manifest) != 7331 or len(set(manifest_keys)) != 7331:
        raise SystemExit("LX-53c frozen manifest is incomplete or duplicated")
    binding_rows = bindings["rows"]
    if (bindings["memberships"] != 7331 or len(binding_rows) != 7331
            or bindings["verified"] != 7331 or bindings["mismatches"] != 0):
        raise SystemExit("LX-53c source bindings are not complete and verified")
    if any(not row["verified"] for row in binding_rows):
        raise SystemExit("LX-53c source binding is unverified")
    frozen = {(row["pool"], row["path"]): row["source_sha256"] for row in binding_rows}
    if len(frozen) != 7331 or set(frozen) != set(manifest_keys):
        raise SystemExit("LX-53c bindings do not match frozen manifest")
    before_by_file, after_by_file = membership_pair(before, after, frozen)

    ordinary_kinds = read_json(args.ordinary_kinds)
    if set(ordinary_kinds) != {"const", "let", "var"}:
        raise SystemExit("LX-53c ordinary keyword-kind receipt is incomplete")
    manifest_by_file = {(row["pool"], row["path"]): row for row in manifest}
    expected = collections.Counter()
    site_counts = collections.Counter()
    emitted_counts = collections.Counter()
    unread_counts = collections.Counter()
    for raw_candidate in candidate_rows:
        candidate = dict(raw_candidate)
        keyword_row = keyword_by_id[candidate_id(candidate)]
        candidate["keyword"] = keyword_row["keyword"]
        candidate["keyword_start_byte"] = keyword_row["keyword_start_byte"]
        candidate["keyword_end_byte"] = keyword_row["keyword_end_byte"]
        identity = (candidate["pool"], candidate["path"])
        file_row = manifest_by_file.get(identity)
        source_hash = frozen.get(identity)
        if file_row is None or source_hash != candidate["source_sha256"]:
            raise SystemExit("LX-53c candidate does not bind to frozen source")
        source = Path(file_row["abs"]).read_bytes()
        if hashlib.sha256(source).hexdigest() != source_hash:
            raise SystemExit("LX-53c candidate source digest mismatch")
        try:
            keyword, kind, line = candidate_expectation(candidate, source, ordinary_kinds)
        except ValueError as error:
            raise SystemExit(f"LX-53c {error}") from error
        site_counts[keyword] += 1
        if kind is None:
            unread_counts[keyword] += 1
        else:
            emitted_counts[keyword] += 1
            expected[(candidate["pool"], candidate["path"], candidate["name"], kind, line)] += 1

    added = removed = changed = 0
    actual_added = collections.Counter()
    for identity, old in before_by_file.items():
        new = after_by_file[identity]
        if old["source_sha256"] != new["source_sha256"]:
            raise SystemExit("LX-53c replay source digest mismatch")
        old_symbols = collections.Counter(symbol_key(s) for s in old["symbols"])
        new_symbols = collections.Counter(symbol_key(s) for s in new["symbols"])
        delta_added = new_symbols - old_symbols
        delta_removed = old_symbols - new_symbols
        added += sum(delta_added.values())
        removed += sum(delta_removed.values())
        # Any removed entry or a same-name edit violates B3. B3's approved
        # change set consists only of the newly admitted ambient constants.
        if delta_removed:
            raise SystemExit("LX-53c found removed or changed symbols")
        for encoded, count in delta_added.items():
            symbol = json.loads(encoded)
            actual_added[(identity[0], identity[1], symbol["Name"], symbol["Kind"], symbol["Line"])] += count
    if sum(site_counts.values()) != 87:
        raise SystemExit("LX-53c counted candidate total changed")

    expected_emitted = sum(emitted_counts.values())
    if added != expected_emitted or removed != 0 or changed != 0:
        raise SystemExit("LX-53c pooled symbol delta mismatch")
    if actual_added != expected:
        raise SystemExit("LX-53c additions differ from native candidate sites")
    for keyword in ("const", "let", "var"):
        if site_counts[keyword] != emitted_counts[keyword] + unread_counts[keyword]:
            raise SystemExit("LX-53c keyword totals do not reconcile")

    result = {
        "row": "LX-53c development replay",
        "memberships": len(before),
        "pools": len({row["pool"] for row in before}),
        "beforeSymbols": sum(len(row["symbols"]) for row in before),
        "afterSymbols": sum(len(row["symbols"]) for row in after),
        "addedAmbientSymbols": added,
        "removedSymbols": removed,
        "changedSymbols": changed,
        "unexpectedAdditions": 0,
        "keywordSiteCounts": {keyword: site_counts[keyword] for keyword in ("const", "let", "var")},
        "keywordKinds": {
            keyword: {
                "sites": site_counts[keyword],
                "emitted": emitted_counts[keyword],
                "readerKind": ordinary_kinds[keyword],
                "unread": unread_counts[keyword],
            }
            for keyword in ("const", "let", "var")
        },
        "inputSHA256": {
            "beforeReplay": sha256(args.before),
            "afterReplay": sha256(args.after),
            "candidateReceipt": sha256(args.candidates),
            "keywordReceipt": sha256(args.keyword_receipt),
            "inputManifest": sha256(args.manifest),
            "sourceBindings": sha256(args.bindings),
            "ordinaryKinds": sha256(args.ordinary_kinds),
        },
    }
    args.output.write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
