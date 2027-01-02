"""LX-28. Compare the LX-30 template selection with LP2-244's libyaml marks.

Run once per pinned subject. ROOT is the subject or its registered subpath.
FILES is cfn_oracle.py's -files-out. Output contains counts and miss locations.
"""
import collections
import json
from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import oracle


def main(root, files, binary):
    if not oracle.yaml.__with_libyaml__:
        raise SystemExit("requires PyYAML with libyaml")
    paths = Path(files).read_text().splitlines()
    if not paths or len(set(paths)) != len(paths):
        raise SystemExit("empty or duplicate input paths")
    counts = collections.Counter()
    misses = []
    for start in range(0, len(paths), 100):
        batch = paths[start:start + 100]
        result = subprocess.run([binary, "extract", "-root", root, "--", *batch],
                                check=True, capture_output=True)
        rows = json.loads(result.stdout)["files"]
        if sorted(r["path"] for r in rows) != sorted(batch):
            raise SystemExit("extract changed the selection")
        for row in rows:
            rel = row["path"]
            data = row.get("result") or {}
            if data.get("dialect") != "cloudformation" or not data.get("symbols"):
                raise SystemExit("unread template: " + rel)
            with open(Path(root) / rel, encoding="utf-8-sig", newline="") as f:
                places = oracle.yaml_places(f.read(), oracle.KINDS["cloudformation"])
            symbols = [(s["kind"], s["name"], s["line"], s.get("end_line", 0)) for s in data["symbols"]]
            tally, wrong = oracle.grade(places, symbols)
            counts["files"] += 1
            counts.update(tally)
            misses.extend([rel, *m] for m in wrong)
    print(json.dumps(dict(subject=Path(files).stem, counts=counts, misses=misses), sort_keys=True))
    if misses or counts["symbols"] != counts["end_equal"] or counts["symbols"] != counts["start_equal"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main(*sys.argv[1:])
