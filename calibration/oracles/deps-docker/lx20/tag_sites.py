"""LX-12: check Dockerfile FROM tag positions on the DEP-M3 revisions.

Run tag_sites.py SUBJECTS BASELINE CANDIDATE from this repository's root.
The lexical comparison covers literal one-line FROM tokens only. No build,
expansion, frontend or image lookup. Keep the LX-20 native sample separate.
"""

from collections import Counter
import json
from pathlib import Path
import re
import subprocess
import sys

from compare_exact import selection


def read(binary, root, paths):
    data = json.loads(subprocess.check_output(
        [binary, "extract", "-in-process", "-root", root, "--", *paths], timeout=180))
    if Counter(row["path"] for row in data["files"]) != Counter(paths):
        raise ValueError("file count or paths changed")
    return data


def check(src, before, after):
    counts = Counter(files=1)
    if before["error"] or not before["result"] or before["result"]["skipped"] or before["result"]["dialect"] != "dockerfile":
        if before != after:
            raise ValueError("other dispatch changed")
        counts["outside"] += 1
        return counts
    counts["read"] += 1
    old = before["result"]["references"]
    new = after["result"]["references"]
    if len(old) != len(new):
        raise ValueError("references added or removed")
    lines = src.decode().split("\n")
    authored = {number: match[1] for number, text in enumerate(lines, 1)
                if (match := re.match(r"(?i)^\s*FROM\s+(?:--platform=\S+\s+)?(\S+)", text))}
    captured = set()
    restored = []
    for ref, candidate in zip(old, new):
        if ref["edge"] != "call":
            restored.append(candidate)
            continue
        line = candidate["line"]
        if ref["line"] != 0 or line in captured or not 1 <= line <= len(lines):
            raise ValueError("invalid or duplicate tag position")
        captured.add(line)
        if not re.fullmatch(re.escape(ref["to"]) + r"(?:[:@].*)?", authored.get(line, "")):
            raise ValueError(f"line {line} is not the authored image name")
        restored.append({**candidate, "line": 0})
        counts["located"] += 1
        counts["joined"] += bool(ref["to_key"])
    for number in authored.keys() - captured:
        if authored[number] != "scratch":
            raise ValueError(f"untagged base at line {number}")
        counts["untagged_scratch"] += 1
    if {**after, "result": {**after["result"], "references": restored}} != before:
        raise ValueError("another field changed")
    return counts


def run(subjects, baseline, candidate):
    pins = json.loads(Path(__file__).resolve().parents[1].joinpath("pins.json").read_text())
    total = Counter()
    for pin in pins["subjects"]:
        root = subjects / pin["name"]
        selector = re.compile(pins["selection"])
        files = selection(root, pin, selector)
        a, b = (read(binary, root, list(files)) for binary in (baseline, candidate))
        if {**a, "files": b["files"]} != b:
            raise ValueError("file envelope changed")
        counts = Counter()
        for old, new in zip(a["files"], b["files"]):
            try:
                counts.update(check(files[old["path"]], old, new))
            except ValueError as exc:
                raise ValueError(f"{pin['name']}/{old['path']}: {exc}") from exc
        if files != selection(root, pin, selector):
            raise ValueError("pin changed")
        print(pin["name"], json.dumps(counts, sort_keys=True), flush=True)
        total.update(counts)
    if total != Counter(files=86, read=76, outside=10, located=147, joined=45, untagged_scratch=1):
        raise ValueError(f"unexpected sample: {total}")
    print("total", json.dumps(total, sort_keys=True))


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
