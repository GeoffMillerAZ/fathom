#!/usr/bin/env python3
"""Stage T87 P4 absent records using the frozen overlap receipt and replay."""

import argparse
import json
from collections import defaultdict
from pathlib import Path


def read_json(path):
    return json.loads(Path(path).read_text())


def classify(p4, replay):
    rows = {
        (pool["label"], row["path"]): row
        for pool in replay["reports"]
        for row in pool["rows"]
    }
    grouped = defaultdict(list)
    for record in p4["records"]:
        if record["classification"] != "absent":
            continue
        if record["readerOutcome"] != "complete":
            raise ValueError("P4 absent record is not a complete reader outcome")
        replay_row = rows.get((record["pool"], record["path"]))
        if replay_row is None:
            raise ValueError(f"missing replay row: {record['pool']} {record['path']}")
        same_name = [
            symbol for symbol in replay_row.get("readerRootSymbols", [])
            if symbol["name"] == record["name"]
        ]
        grouped[(record["path"], record["name"])].append((record, same_name))

    staged = []
    for (path, name), memberships in sorted(grouped.items()):
        spans = {json.dumps(item[0]["capturedNode"], sort_keys=True) for item in memberships}
        if len(spans) != 1:
            raise ValueError(f"duplicate file/name has conflicting native spans: {path} {name}")
        source_hashes = {rows[(item[0]["pool"], path)]["sourceSHA256"] for item in memberships}
        if len(source_hashes) != 1:
            raise ValueError(f"duplicate file/name has conflicting source receipts: {path} {name}")
        same_name = [symbol for _, symbols in memberships for symbol in symbols]
        same_name = [json.loads(row) for row in sorted({json.dumps(s, sort_keys=True) for s in same_name})]
        native = memberships[0][0]["capturedNode"]
        native_start, native_end = native.get("start"), native.get("end")
        if isinstance(native_start, int) and isinstance(native_end, int) and native_end <= native_start:
            raise ValueError(f"invalid native byte range: {path} {name}")
        emitted_spans = []
        missing_spans = []
        for symbol in same_name:
            node = symbol.get("node") or {}
            start, end = node.get("start_byte"), node.get("end_byte")
            if not isinstance(start, int) or not isinstance(end, int) or end <= start:
                missing_spans.append(symbol)
                continue
            emitted_spans.append({"start_byte": start, "end_byte": end, "name": symbol["name"], "kind": symbol["kind"]})
        if not same_name:
            stage = "other"
            evidence = "no same-name emitted reader symbol; further stage attribution is not established by this join"
        elif missing_spans:
            stage = "other"
            evidence = "same-name emitted symbol has no comparable byte span; public Symbol node range is absent"
        else:
            stage = "other"
            evidence = "S5 is withheld until comparable native and emitted spans are bound to the same source bytes"
        staged.append({
            "path": path,
            "name": name,
            "stage": stage,
            "stage_evidence": evidence,
            "pool_memberships": sorted({item[0]["pool"] for item in memberships}),
            "native_capture": memberships[0][0]["capturedNode"],
            "reader_outcome": "complete",
            "emitted_reader_spans": emitted_spans,
            "missing_reader_span_count": len(missing_spans),
            "reader_source_sha256": next(iter(source_hashes)),
            "same_name_reader_symbols": same_name,
        })
    return staged


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("p4_json")
    parser.add_argument("replay_json")
    parser.add_argument("output_jsonl")
    args = parser.parse_args()
    staged = classify(read_json(args.p4_json), read_json(args.replay_json))
    Path(args.output_jsonl).write_text("".join(json.dumps(row, sort_keys=True) + "\n" for row in staged))
    counts = defaultdict(int)
    for row in staged:
        counts[row["stage"]] += 1
    print(json.dumps({"unique_file_name_records": len(staged), "stages": dict(sorted(counts.items()))}, sort_keys=True))


if __name__ == "__main__":
    main()
