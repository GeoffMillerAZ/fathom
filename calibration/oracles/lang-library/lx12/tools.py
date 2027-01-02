"""LX-12. Compare tool file keys and position rows against an earlier CLI.

Run tools.py SUBJECTS BASELINE CANDIDATE from the repository root. Use
the same subjects as roots.py. No evaluation, rendering or network.
"""
from collections import Counter, defaultdict
import json
from pathlib import Path
import subprocess
import sys

from roots import GROUPS, extract, select

FIELD = "to_key_reason"


def predict(symbols, ref):
    if ref.get("edge") == "docker.base_image":
        return "external-image", None
    if ref["strategy"]:
        return "strategy-target", None
    matches = [i for i, symbol in enumerate(symbols)
               if ref["to"] in (symbol["key"], symbol["name"])]
    if len(matches) == 1:
        return "", matches[0]
    return ("ambiguous-file-match" if matches else "no-file-match"), None


def assess(before, after, rows, updated):
    """Predict both public projections independently of the candidate."""
    score = Counter()
    if before["dialect"] not in GROUPS and before["dialect"] not in ("dockerfile", "cloudformation"):
        if before != after or rows != updated:
            raise ValueError("unrelated result changed")
        return score
    symbols = before["symbols"]
    enriched, projected, sites = [], [], []
    for i, ref in enumerate(before["references"]):
        reason, target = predict(symbols, ref)
        if FIELD in ref or ref["to_key"] != ("" if target is None else symbols[target]["key"]):
            raise ValueError("unexpected baseline or join")
        enriched.append({**ref, FIELD: reason} if reason else ref)
        projected.append(target)
        score["references"] += 1
        for line in ref.get("lines") or [ref["line"]]:
            sites.append((len(sites), i, line or None))
            score[reason or "unique"] += bool(line)
            score["unlocated"] += not line
    if {**before, "references": enriched} != after:
        raise ValueError("incorrect reason or changed file evidence")
    expected = []
    observed = []
    for row in rows:
        if row["row"] == "reference":
            i = row["i"]
            observed.append(i)
            if row["to_i"] != projected[i]:
                raise ValueError("unexpected row target")
            raw = {k: v for k, v in row.items() if k not in ("row", "path", "i", "from_i", "to_i")}
            if raw != before["references"][i]:
                raise ValueError("baseline reference row mismatch")
            row = {**row, **enriched[i]}
        expected.append(row)
    if observed != list(range(len(enriched))) or updated != expected:
        raise ValueError("changed row order, join, position or value")
    if sites != [(r["i"], r["reference_i"], r["line"]) for r in updated if r["row"] == "site"]:
        raise ValueError("missing, extra or relocated site")
    return score


def read(binary, root, files, *, walk=True):
    data, result = extract(binary, root, files, walk=walk)
    flags = ["-walk"] if walk else []
    lines = subprocess.check_output([binary, "extract", "-in-process", *flags, "-rows",
                                     "-root", root, "--", *files], timeout=300)
    header, *rest = map(json.loads, lines.splitlines())
    rows = defaultdict(list)
    for row in rest:
        rows[row["path"]].append(row)
    if header["row"] != "header" or set(rows) != set(files):
        raise ValueError("missing header or unexpected paths")
    return result, header, rows, len(data)


def run(subjects, baseline, candidate):
    selection = list(select(subjects))
    total = Counter()
    for dialect, paths, _, digest in selection:
        counts = Counter()
        for name, files in paths.items():
            root = (subjects / name).resolve()
            old, header, rows, size = read(baseline, root, files)
            new, second, updated, current = read(candidate, root, files)
            if header != second:
                raise ValueError("header changed")
            counts.update(bytes_before=size, bytes_after=current)
            for file in files:
                counts["selected"] += 1
                a, b = old[file], new[file]
                if {**a, "result": b["result"]} != b:
                    raise ValueError(f"file envelope changed: {file}")
                src, dst = a["result"], b["result"]
                if src is None:
                    if a != b or rows[file] != updated[file]:
                        raise ValueError(f"unread file changed: {file}")
                    counts["outside"] += 1
                    continue
                try:
                    score = assess(src, dst, rows[file], updated[file])
                except ValueError as exc:
                    raise ValueError(f"{name}/{file}: {exc}") from exc
                if a["error"] or src["skipped"] or src["dialect"] != dialect:
                    counts["outside"] += 1
                    continue
                counts["with_refs"] += score["references"] > 0
                counts["incomplete" if src["incomplete"] else "complete"] += 1
                counts.update(score)
        print(dialect, digest, json.dumps(counts, sort_keys=True), flush=True)
        total.update(counts)
    if selection != list(select(subjects)):
        raise ValueError("pins or selections changed")
    print("total", json.dumps(total, sort_keys=True))


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
