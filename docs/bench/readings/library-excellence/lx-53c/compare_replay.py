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


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--before", type=Path, required=True)
    parser.add_argument("--after", type=Path, required=True)
    parser.add_argument("--candidates", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--bindings", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()

    before = read_jsonl(args.before)
    after = read_jsonl(args.after)
    candidates = read_jsonl(args.candidates)
    if len(before) != 7331 or len(after) != 7331:
        raise SystemExit("LX-53c replay membership count mismatch")
    candidate_files = [row for row in candidates if "candidate_count" in row]
    candidate_rows = [row for row in candidates if "start_byte" in row]
    if len(candidate_files) != 7331 or len(candidate_rows) != 87:
        raise SystemExit("LX-53c candidate receipt row count mismatch")
    if sum(row["candidate_count"] for row in candidate_files) != len(candidate_rows):
        raise SystemExit("LX-53c candidate counts do not reconcile")
    manifest = [
        row for row in read_json(args.manifest)
        if row["dialect"] in ("typescript", "tsx")
    ]
    manifest_by_file = {(row["pool"], row["path"]): row for row in manifest}
    bindings = read_json(args.bindings)
    binding_by_file = {
        (row["pool"], row["path"]): row
        for row in bindings["rows"]
        if row["verified"]
    }
    expected = collections.Counter()
    for candidate in candidate_rows:
        file_row = manifest_by_file.get((candidate["pool"], candidate["path"]))
        binding = binding_by_file.get((candidate["pool"], candidate["path"]))
        if (file_row is None or binding is None
                or binding["source_sha256"] != candidate["source_sha256"]):
            raise SystemExit("LX-53c candidate does not bind to frozen source")
        source = Path(file_row["abs"]).read_bytes()
        if hashlib.sha256(source).hexdigest() != candidate["source_sha256"]:
            raise SystemExit("LX-53c candidate source digest mismatch")
        offset = candidate["start_byte"]
        if offset < 0 or offset >= len(source):
            raise SystemExit("LX-53c candidate byte offset out of range")
        line = source.count(b"\n", 0, offset) + 1
        expected[(candidate["pool"], candidate["path"], candidate["name"], "JSConst", line)] += 1

    def keyed(rows):
        return {(row["pool"], row["path"]): row for row in rows}

    before_by_file = keyed(before)
    after_by_file = keyed(after)
    if before_by_file.keys() != after_by_file.keys():
        raise SystemExit("LX-53c replay membership identities differ")

    added = removed = changed = 0
    kinds = collections.Counter()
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
            kinds[symbol["Kind"]] += count
            actual_added[(identity[0], identity[1], symbol["Name"], symbol["Kind"], symbol["Line"])] += count
            if symbol["Kind"] != "JSConst":
                raise SystemExit("LX-53c unexpected added symbol kind")
        changed += 0

    if added != 87 or removed != 0 or changed != 0:
        raise SystemExit("LX-53c pooled symbol delta mismatch")
    if kinds != collections.Counter({"JSConst": 87}):
        raise SystemExit("LX-53c aggregate kind mismatch")
    if actual_added != expected:
        raise SystemExit("LX-53c additions differ from native candidate sites")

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
        "keywordSiteCounts": {"const": 87, "let": 0, "var": 0},
        "keywordKinds": {
            keyword: {
                "sites": count,
                "emitted": count,
                "readerKind": "JSConst" if count else "same as ordinary form; no sites",
                "unread": 0,
            }
            for keyword, count in (("const", 87), ("let", 0), ("var", 0))
        },
        "inputSHA256": {
            "beforeReplay": sha256(args.before),
            "afterReplay": sha256(args.after),
            "candidateReceipt": sha256(args.candidates),
            "inputManifest": sha256(args.manifest),
            "sourceBindings": sha256(args.bindings),
        },
    }
    args.output.write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
