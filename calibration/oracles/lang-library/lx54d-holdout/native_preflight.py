"""Grade LX-54d eligibility from frozen native-only JSONL without a reader."""
import argparse
from collections import Counter
import gzip
import json
from pathlib import Path

SHAPES = ("function", "method", "class", "assignment")

def preflight(source):
    supply = Counter()
    for line in source:
        row = json.loads(line)
        skips = [(side,row[side].get("skip")) for side in ("before","after") if row[side].get("skip")]
        if skips:
            supply["skip:revisions"] += 1
            for side, reason in skips:
                supply[f"skip:{side}:{reason}"] += 1
            continue
        if row["seeded"]:
            supply["seeded"] += 1
        else:
            supply["history"] += 1
        if row["before"]["refused"] or row["after"]["refused"]:
            supply["refused"] += 1
            continue
        for entry in row["entries"]:
            if not row["seeded"]:
                supply[entry["change"]] += 1
                supply[f'{entry["change"]}:{entry["shape"]}'] += 1
            if entry["regions"] == ["context"]:
                supply["context:seeded" if row["seeded"] else "context:history"] += 1
    return {
        "floors": {
            "changed": supply["changed"] >= 300,
            "added": supply["added"] >= 100,
            "removed": supply["removed"] >= 30,
            **{f"changed:{shape}": supply[f"changed:{shape}"] >= 30 for shape in SHAPES},
            "context": supply["context:history"] + supply["context:seeded"] >= 30,
            "seeded": supply["seeded"] == 80,
            "refused": supply["history"] > 0 and 100 * supply["refused"] <= 2 * supply["history"],
        },
        "counts": dict(sorted(supply.items())),
    }

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("witnesses", type=Path)
    parser.add_argument("--floor-results-only", action="store_true")
    args = parser.parse_args()
    with gzip.open(args.witnesses, "rt") as witnesses:
        report = preflight(witnesses)
    if args.floor_results_only:
        report = {"floors": report["floors"],
                  "skips": {key: value for key,value in report["counts"].items() if key.startswith("skip:")}}
    print(json.dumps(report, indent=2))
    raise SystemExit(0 if all(report["floors"].values()) else 1)

if __name__ == "__main__":
    main()
