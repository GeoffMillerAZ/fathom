"""LX-12. Replay the registered LX-10 public subjects at their pinned Git revisions.

Give the subjects directory (owner-repo), the f9345e29b CLI and the
candidate. No fixture is built or run. Run test_calls.py for mutations.
"""

import ast
from collections import Counter, defaultdict
from hashlib import sha256
import json
import os
from pathlib import Path
import subprocess
import sys

EXTS = dict(go=".go", java=".java", c=".c .h", cpp=".cc .cpp .cxx .c++ .hpp .hh .hxx .h",
            csharp=".cs", python=".py .pyi", javascript=".js .jsx .mjs .cjs",
            typescript=".ts .tsx .mts .cts", rust=".rs")
ALIASES = {"fastapi": "fastapi/fastapi", "flask": "pallets/flask"}
FIELD = "to_key_reason"


def ground(symbols, ref):
    if ref["strategy"] or ref["edge"] != "call":
        return "", None
    matches = [i for i, s in enumerate(symbols) if ref["to"] in (s["name"], s["key"])]
    if len(matches) == 1:
        return "", matches[0]
    return ("ambiguous-file-match" if matches else "no-file-match"), None


def assess(before, after, rows):
    """Predict the only allowed change from the earlier symbol and call arrays."""
    counts = Counter()
    expected, sites = [], []
    refs = [r for r in rows if r["row"] == "reference"]
    symbols = before["symbols"]
    if len(refs) != len(before["references"]):
        raise ValueError("lost or extra reference row")
    for i, (ref, row) in enumerate(zip(before["references"], refs)):
        reason, target = ground(symbols, ref)
        enriched = {**ref, FIELD: reason} if reason else ref
        expected.append(enriched)
        projected = {k: v for k, v in row.items() if k not in ("row", "path", "i", "from_i", "to_i")}
        if projected != enriched or row["i"] != i:
            raise ValueError(f"reference row {i} changed or omitted evidence")
        if ref["edge"] == "call" and not ref["strategy"]:
            owner = row["from_i"]
            if (row["to_i"] != target or not isinstance(owner, int) or not 0 <= owner < len(symbols)
                    or symbols[owner]["key"] != ref["from"]
                    or ref["to_key"] != (symbols[target]["key"] if target is not None else "")):
                raise ValueError(f"incorrect symbol join at {i}")
            counts["calls"] += 1
            counts[reason or "unique"] += len(ref.get("lines", []))
            counts["without-line"] += not ref.get("lines")
        for line in ref.get("lines") or [ref["line"]]:
            sites.append((len(sites), i, line or None))
    if {**before, "references": expected} != after:
        raise ValueError("changed baseline fields or incorrect nested reasons")
    if sites != [(r["i"], r["reference_i"], r["line"]) for r in rows if r["row"] == "site"]:
        raise ValueError("changed site identity, order, line or count")
    return counts


def native_python(src, refs):
    """Check direct calls to names separately, without claiming language resolution."""
    try:
        tree = ast.parse(src)
    except (SyntaxError, ValueError):
        return Counter({"native-refused": 1})
    native = Counter((n.func.id, n.func.lineno) for n in ast.walk(tree)
                     if isinstance(n, ast.Call) and isinstance(n.func, ast.Name))
    recorded = Counter((r["to"], line) for r in refs if r["edge"] == "call" and r["to"].isidentifier()
                       for line in r.get("lines", []))
    return Counter({"native-bare": native.total(), "recorded-bare": recorded.total(),
                    "same-name-line": (native & recorded).total()})


def sample(root, dialect, pin):
    def git(*args):
        return subprocess.check_output(["git", "-C", root, *args])
    if (git("rev-parse", "HEAD").decode().strip() != pin
            or git("status", "--porcelain", "--ignored")):
        raise ValueError(f"dirty or unpinned subject {root}")
    paths = [entry.split(b"\t", 1)[1] for entry in git("ls-files", "-s", "-z").split(b"\0")
             if entry.startswith((b"100644 ", b"100755 "))]
    eligible = [p for p in paths if Path(os.fsdecode(p)).suffix.lower() in EXTS[dialect].split()]
    chosen = sorted(eligible, key=lambda p: (sha256(p).digest(), p))[:32]
    if not chosen or any(not (root / os.fsdecode(p)).is_file() or (root / os.fsdecode(p)).is_symlink()
                         for p in chosen):
        raise ValueError("empty selection or missing regular files")
    return [os.fsdecode(p) for p in chosen], sha256(b"".join(p + b"\0" for p in chosen)).hexdigest()


def replay(root, dialect, pin, baseline, candidate):
    paths, digest = sample(root, dialect, pin)
    counts = Counter({"selected": len(paths)})

    def read(binary, *mode):
        return subprocess.check_output([binary, "extract", "-in-process", *mode, "-root", root, "--", *paths],
                                       timeout=300)

    def nested(binary, label):
        data = read(binary)
        counts[label] += len(data)
        files = json.loads(data)["files"]
        if Counter(f["path"] for f in files) != Counter(paths):
            raise ValueError("missing or repeated path")
        return files

    old, new = nested(baseline, "bytes-before"), nested(candidate, "bytes-after")
    rows = defaultdict(list)
    for raw in read(candidate, "-rows").splitlines():
        row = json.loads(raw)
        if row["row"] != "header":
            rows[row["path"]].append(row)
    if set(rows) != set(paths):
        raise ValueError("row file set changed")
    for a, b in zip(old, new):
        rel = a["path"]
        base = a["result"]
        if {**b, "result": base} != a:
            raise ValueError(f"{rel}: changed dispatch or errors")
        if a["error"] or not base or base["skipped"] or base["dialect"] != dialect:
            if a != b:
                raise ValueError(f"{rel}: different excluded result")
            counts["outside-dispatch"] += 1
            continue
        try:
            counts.update(assess(base, b["result"], rows[rel]))
        except ValueError as error:
            raise ValueError(f"{root.name}/{rel}: {error}") from error
        if dialect == "python":
            counts.update(native_python((root / rel).read_bytes(), base["references"]))
        counts["incomplete" if base["incomplete"] else "exact-files"] += 1
    if sample(root, dialect, pin) != (paths, digest):
        raise ValueError("subject changed during comparison")
    print(root.name, digest, json.dumps(counts, sort_keys=True), flush=True)
    return counts


def run(subjects, baseline, candidate):
    readings = Path(__file__).resolve().parents[4] / "docs/bench/readings/lang"
    total = Counter()
    for dialect in EXTS:
        counts = Counter()
        for sub in json.loads((readings / (dialect + ".json")).read_text())["subjects"]:
            name = ALIASES.get(sub["name"], sub["name"])
            counts.update(replay(subjects / name.replace("/", "-"), dialect, sub["sha"], baseline, candidate))
        print(dialect, json.dumps(counts, sort_keys=True), flush=True)
        total.update(counts)
    print("pooled", json.dumps(total, sort_keys=True))
    # Keep a truncated checkout or a smaller native intersection from
    # silently satisfying the published reading.
    required = {"selected": 576, "exact-files": 574, "outside-dispatch": 2, "calls": 30831,
                "no-file-match": 41650, "ambiguous-file-match": 472, "unique": 2704,
                "without-line": 2, "native-refused": 0, "native-bare": 798,
                "recorded-bare": 798, "same-name-line": 798}
    if any(total[key] != value for key, value in required.items()):
        raise ValueError("replay differs from the published LX-12 call census")


if __name__ == "__main__":
    os.environ["GIT_NO_LAZY_FETCH"] = "1"
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
