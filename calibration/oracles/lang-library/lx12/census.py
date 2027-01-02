"""Run the LX-12 hand-listed unbound controls on a standalone binary.

Report each surface separately. An empty ToKey is not evidence of a missing
declaration. A tree outcome is not a file-level disclosure. The two calls
on one line are separate sites. Do not run any of the fixture sources.
"""

from collections import Counter
import json
from pathlib import Path
import subprocess
import sys
import tempfile


CODE = {"java", "csharp", "c", "cpp", "go", "python", "javascript", "typescript", "rust"}


def observe(binary):
    cases = json.loads(Path(__file__).with_name("cases.json").read_text())
    rings = json.loads(subprocess.check_output([binary, "capabilities"]))["rings"]
    if set(cases) != set(next(r["dialects"] for r in rings if r["number"] == 1)):
        raise ValueError("fixture set differs from ring one")
    with tempfile.TemporaryDirectory(prefix="lx12-") as temp:
        root, paths = Path(temp), []
        for path, src, _ in cases.values():
            file = root / path
            file.parent.mkdir(exist_ok=True, parents=True)
            file.write_text(src)
            paths.append(path)
        # The chart is classification evidence, not another test case.
        (root / "chart/Chart.yaml").write_text("apiVersion: v2\nname: probe\nversion: 1.0.0\n")
        extract = json.loads(subprocess.check_output([binary, "extract", "-walk", "-root", root, *paths]))
        tree = json.loads(subprocess.check_output([binary, "links", "-root", root]))
    if tree["skipped"] or tree["files_read"] != len(paths) + 1:
        raise ValueError("tree incomplete")
    if Counter(row["path"] for row in extract["files"]) != Counter(paths):
        raise ValueError("missing or duplicate extract file")
    for row in extract["files"]:
        result = row["result"]
        dialect = result["dialect"]
        path, _, expected = cases[dialect]
        if row["error"] or result["skipped"] or result["incomplete"] or row["path"] != path:
            raise ValueError(f"wrong dispatch or incomplete read for {row['path']}")
        yield dialect, expected, result, [e for e in tree["links"] if e["from"]["path"] == path]


def census(binary):
    for dialect, expected, result, links in observe(binary):
        references = result["references"]
        unbound = result["unresolved"]
        record = {
            "dialect": dialect,
            "expected_lines": expected,
            "unresolved": [[u["edge"], u["line"], u["reason"]] for u in unbound],
            "tree": [[e["edge"], e["line"], e["status"], e["reason"]]
                     for e in links],
        }
        if dialect in CODE:
            known, = [r for r in references if r["to"].lower() in ("known", "u.known")]
            record["known_has_key"] = bool(known["to_key"])
            calls = [r for r in references if r["to"].lower() == "missing" and r["edge"] == "call"]
            record["missing_calls"] = [line for r in calls for line in r.get("lines", [])]
            record["call_reasons"] = [r.get("to_key_reason") for r in calls for _ in r.get("lines", [])]
            record["known_reason"] = known.get("to_key_reason")
        else:
            record["reference_edges"] = [[r["edge"], r["line"]] for r in references]
        print(json.dumps(record, sort_keys=True))


if __name__ == "__main__":
    census(Path(sys.argv[1]).resolve())
