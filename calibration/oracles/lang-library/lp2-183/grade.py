#!/usr/bin/env python3
"""Grade idl.fieldtype against buf descriptors and a second OpenAPI walk (LP2-183).

usage: grade.py WORK BUF DUMP FATHOM_LANG

The corpus, its pins and the sample rule are those of LP2-41. WORK is a
temporary folder with one result file per case, so a second start goes on from
there. Seeded changes: up to 5 fields of each case, the lowest digest first,
reported by `treedelta -facts`. A file over
the read limit of `treedelta` is counted apart, as missed oversize, and its
changes are not in the share. The report holds counts and digests only.
"""
import importlib.util
import json
import re
import shutil
import subprocess
import sys
from collections import Counter
from pathlib import Path

spec = importlib.util.spec_from_file_location("lp241", Path(__file__).parent.parent / "lp2-41" / "grade.py")
lp241 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lp241)
digest = lp241.digest
PREFIX = "idl.fieldtype."
SCALARS = "double float int64 uint64 int32 fixed64 fixed32 bool string bytes uint32 sfixed32 sfixed64 sint32 sint64"


def call(*args):
    out = subprocess.run(args, capture_output=True, timeout=300, check=False)
    return json.loads(out.stdout) if out.stdout else None


def named(written, resolved):
    return resolved == written if written.startswith(".") else ("." + resolved.lstrip(".")).endswith("." + written)


def same(written, field, entries):
    kind, ref = field["type"][5:].lower(), field.get("typeName", "")
    entry = entries.get(ref)
    if entry:
        m = re.fullmatch(r"map<([^,]+),(.+)>", written)
        key, value = sorted(entry["field"], key=lambda f: f["number"])
        return bool(m) and same(m[1], key, {}) and same(m[2], value, {})
    if (field.get("label") == "LABEL_REPEATED") != written.startswith("repeated "):
        return False
    written = written.removeprefix("repeated ")
    if written == "group":
        return kind == "group"
    if kind in ("message", "enum", "group"):
        return written not in SCALARS.split() and named(written, ref)
    return written == kind


def descriptors(fd):
    out, entries = {}, {}

    def message(m, scope, full):
        name, full = scope + m["name"], full + "." + m["name"]
        for n in m.get("nestedType", []):
            if n.get("options", {}).get("mapEntry"):
                entries[full + "." + n["name"]] = n
            else:
                message(n, name + ".", full)
        for f in m.get("field", []):
            out[(name, f["name"])] = f

    package = "." + fd["package"] if fd.get("package") else ""
    for m in fd.get("messageType", []):
        message(m, "", package)
    return out, entries


def types(facts):
    return {(e, k[len(PREFIX):]): (v, line) for e, k, v, line in facts if k.startswith(PREFIX)}


def compare(ours, native, agree):
    count = Counter(native=len(native))
    for key, (value, _) in ours.items():
        if key not in native:
            count["extra"] += 1
            continue
        count["compared"] += 1
        count["agreed"] += agree(value, native[key])
        count["unknown"] += value == "unknown"
    count["not listed"] = sum(key not in ours for key in native)
    return count


def reported(work, tool, old, new, want):
    """Count the wanted (name, line in new) pairs that treedelta -facts reports as changed,
    and why each other one is not: its file was too large, or its value is masked."""
    delta = call(tool, "treedelta", "-facts", str(old), str(new))["facts"]
    got = {(c["key"], c["new_line"]) for c in delta["changes"] if c["change"] == "changed"}
    missed = [(PREFIX + name, line) for name, line in want if (PREFIX + name, line) not in got]
    why = Counter(reported=len(want) - len(missed))
    if not missed:
        return why
    reasons = {u["reason"] for u in delta["unknown"]}
    masked = set()
    if "value-withheld" in reasons:
        for path in new.iterdir():
            out = call(tool, "extract", "-root", str(new), path.name)
            for f in out["files"][0]["result"]["facts"]:
                if f["value"] == "***":
                    masked.add((f["key"], f["line"]))
    for miss in missed:
        why["missed oversize" if "oversize" in reasons else
            "missed withheld" if miss in masked else "missed silent"] += 1
    return why


def sides(work):
    for side in ("old", "new"):
        shutil.rmtree(work / side, ignore_errors=True)
        (work / side).mkdir()
    return work / "old", work / "new"


def seed_proto(work, dump, tool, source, ours):
    lines = source.read_text(errors="replace").split("\n")
    want = []
    for (entity, name), (kind, line) in sorted(ours.items(), key=lambda i: digest("\0".join(i[0]))):
        written = kind.removeprefix("repeated ")
        if len(want) == 5 or written == "group" or any(line == w[1] for w in want):
            continue
        if written.startswith("map<"):
            value = written[:-1].split(",", 1)[1]
            pattern = r"(\bmap\s*<\s*\w+\s*,\s*)" + re.escape(value) + r"(\s*>\s*" + re.escape(name) + r"\s*=)"
        else:
            value = written
            pattern = r"((?:^|[\s;{])(?:(?:repeated|optional|required)\s+)?)(?<![\w.])" + re.escape(value) + \
                r"(\s+" + re.escape(name) + r"\s*=)"
        other = "bool" if value != "bool" else "int64"
        changed, n = re.subn(pattern, lambda m: m[1] + other + m[2], lines[line - 1], count=1)
        if n:
            lines[line - 1] = changed
            want.append((name, line))
    old, new = sides(work)
    shutil.copy(source, old / "a.proto")
    (new / "a.proto").write_text("\n".join(lines))
    return Counter(seeded=len(want)) + reported(work, tool, old, new, want)


def proto_case(work, buf, dump, tool, rel, files):
    stage = work / "stage"
    shutil.rmtree(stage, ignore_errors=True)
    for name, source in files.items():
        (stage / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(source, stage / name)
    out = call(buf, "build", str(stage), "-o", "-#format=json", "--path", str(stage / rel))
    if out is None:
        return {"skip": "buf refused"}
    native, entries = descriptors(next(f for f in out["file"] if f["name"] == rel))
    ours = types(call(dump, str(stage / rel))["facts"])
    count = compare(ours, native, lambda v, f: same(v, f, entries))
    count.update(seed_proto(work, dump, tool, files[rel], ours))
    return {"count": count}


def openapi_case(work, dump, tool, spec_file):
    got = call(dump, str(spec_file))
    if got is None:
        return {"skip": "dump refused"}
    count = compare(types(got["facts"]), {(s, f): t for s, f, t in got["native"]}, lambda a, b: a == b)
    old, new = sides(work)
    seeded = call(dump, str(spec_file), str(old / "a.json"), str(new / "a.json"))
    ours = types(call(dump, str(new / "a.json"))["facts"])
    want = [(f, ours[(s, f)][1]) for s, f in seeded if (s, f) in ours]
    count.update(Counter(seeded=len(seeded)) + reported(work, tool, old, new, want))
    return {"count": count}


def cases(work, buf, dump, tool):
    roots = {}
    for name, (repo, commit, include) in lp241.PROTO.items():
        roots[name] = lp241.fetch(work, name, repo, commit, include if include != "." else "") / include
    for name, root in roots.items():
        taken = 0
        for rel in sorted((p.relative_to(root).as_posix() for p in root.rglob("*.proto")), key=digest):
            if taken == lp241.SAMPLE:
                break
            files = lp241.closure(rel, [root, roots["googleapis"]])
            if files is None:
                continue
            taken += 1
            yield "protobuf", name, rel, lambda r=rel, f=files: proto_case(work, buf, dump, tool, r, f)
    for name, (repo, commit, sparse, pattern) in lp241.OPENAPI.items():
        root = lp241.fetch(work, name, repo, commit, sparse)
        for rel in sorted(p.relative_to(root).as_posix() for p in root.rglob("*")):
            if re.fullmatch(pattern, rel):
                yield "openapi", name, rel, lambda s=root / rel: openapi_case(work, dump, tool, s)


def main():
    work = Path(sys.argv[1]).resolve()
    buf, dump, tool = sys.argv[2:5]
    limit = int(sys.argv[5]) if len(sys.argv) > 5 else 0
    saved = work / "cases"
    saved.mkdir(parents=True, exist_ok=True)
    totals, graded, skipped, ran = {}, Counter(), Counter(), 0
    for fmt, name, rel, grade in cases(work, buf, dump, tool):
        out = saved / (digest(name + "/" + rel) + ".json")
        if not out.exists():
            out.write_text(json.dumps(grade()))
            ran += 1
        result = json.loads(out.read_text())
        if "skip" in result:
            skipped[(name, result["skip"])] += 1
        else:
            graded[(fmt, name)] += 1
            totals.setdefault(fmt, Counter()).update(result["count"])
            c = result["count"]
            if c.get("agreed", 0) != c.get("compared", 0) or c.get("reported", 0) != c.get("seeded", 0) or c.get("extra"):
                print("disagreed", name, out.stem, c)
        if limit and ran >= limit:
            break
    for (fmt, name), n in sorted(graded.items()):
        print(f"graded {fmt} {name}: {n} files")
    for (name, why), n in sorted(skipped.items()):
        print(f"skipped {name}: {n} {why}")
    for fmt, count in sorted(totals.items()):
        print(fmt, " ".join(f"{k.replace(' ', '_')}={count[k]}" for k in
                            ("native", "compared", "agreed", "unknown", "not listed", "extra", "seeded", "reported",
                             "missed withheld", "missed oversize", "missed silent")),
              f"in_share={count['seeded'] - count['missed oversize']}")


if __name__ == "__main__":
    main()
