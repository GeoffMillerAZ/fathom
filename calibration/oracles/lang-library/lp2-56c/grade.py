#!/usr/bin/env python3
"""Grade `fathom-lang treedelta -locks` against the native lists record.py wrote. Run with python3 -I.

grade.py CORPUS BINARY [RECORD]     offline. RECORD is written with the commits and their counts.

The difference of two native lists is taken here and nowhere else.
"""
import collections, json, os, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
PINS = json.load(open(os.path.join(HERE, "pins.json")))


def source_class(ecosystem, location, source):
    if ecosystem == "cargo":
        if not source:
            return "in-tree"
        return {"registry": "registry", "sparse": "registry", "git": "git"}.get(source.split("+")[0], "unknown")
    if not source:
        return "unknown" if "node_modules" in location else "local"
    if source.startswith(("git", "ssh:", "bitbucket:")):
        return "git"
    if source.startswith(("https://", "http://")):
        return "registry" if "/-/" in source and source.endswith(".tgz") else "archive"
    return "local"


def packages(ecosystem, listing):
    """name -> version -> [(location, source class, integrity)]"""
    out = collections.defaultdict(lambda: collections.defaultdict(list))
    for location, name, version, source, integrity in listing:
        out[name][version].append((location, source_class(ecosystem, location, source), integrity))
    return out


def entry_pairs(ecosystem, before, after, lost, gained):
    """Pair stable install paths first, then the remaining multiset of source and integrity classes."""
    def locations(side):
        return {path: (version, source, signed) for version, copies in side.items()
                for path, source, signed in copies}

    kept = set()
    if ecosystem == "npm":
        old, new = locations(before), locations(after)
        kept = old.keys() & new.keys()
        for path in kept:
            yield new[path][0], old[path][1:], new[path][1:]

    def unmatched(side, version):
        return collections.Counter((source, signed) for path, source, signed in side.get(version, [])
                                   if path not in kept)

    def pair(version, a, b):
        # Equal classes and marks cancel. Pair remaining copies in class order.
        left, right = sorted((a - b).elements()), sorted((b - a).elements())
        for first, second in zip(left, right):
            yield version, first, second
        return collections.Counter(left[len(right):]), collections.Counter(right[len(left):])

    left, right = {}, {}
    for v in before.keys() | after.keys():
        left[v], right[v] = yield from pair(v, unmatched(before, v), unmatched(after, v))
    if len(lost) == len(gained) == 1:
        start, end = next(iter(lost)), next(iter(gained))
        yield from pair(end, left[start], right[end])


def cargo_commit_changes(old, new):
    """Same package version, different Git revision. Match unchanged copies first."""
    def revisions(entries):
        grouped = collections.defaultdict(collections.Counter)
        for _, name, version, source, _ in entries:
            if source and source.startswith("git+"):
                grouped[name, version][source.partition("#")[2]] += 1
        return grouped

    before, after = revisions(old), revisions(new)
    for name, version in sorted(before.keys() & after.keys()):
        a, b = before[name, version], after[name, version]
        count = min(sum(a.values()), sum(b.values())) - sum((a & b).values())
        if count:
            yield name, version, count


def difference(ecosystem, old, new):
    """Return native package rows, moves, distinct source transitions and counts of lost marks."""
    a, b = packages(ecosystem, old), packages(ecosystem, new)
    added, removed, changed, reclassed, unsigned, moved = [], [], [], set(), collections.Counter(), 0
    for name in sorted(set(a) | set(b)):
        was = collections.Counter({v: len(c) for v, c in a.get(name, {}).items()})
        now = collections.Counter({v: len(c) for v, c in b.get(name, {}).items()})
        lost, gained = was - now, now - was
        if len(lost) == 1 and len(gained) == 1:
            changed.append([name, next(iter(lost)), next(iter(gained)), sum(lost.values()), sum(gained.values())])
        else:
            removed += [[name, v, n] for v, n in sorted(lost.items())]
            added += [[name, v, n] for v, n in sorted(gained.items())]
        if ecosystem == "npm":
            for v in set(was) & set(now):
                moved += min(was[v], now[v]) - len({c[0] for c in a[name][v]} & {c[0] for c in b[name][v]})
        for version, first, second in entry_pairs(ecosystem, a.get(name, {}), b.get(name, {}), lost, gained):
            if first[0] != second[0]:
                reclassed.add((name, version, first[0], second[0]))
            if first[1] and not second[1]:
                unsigned[name, version] += 1
    return {"added": added, "removed": removed, "changed": changed, "moved": moved,
            "commits": list(cargo_commit_changes(old, new)) if ecosystem == "cargo" else [],
            "reclassed": sorted(reclassed), "unsigned": sorted((n, v, k) for (n, v), k in unsigned.items())}


def rows(file):
    copies = lambda r, k="copies": r.get(k, 1)
    return {
        "added": [[r.get("name", ""), r.get("version", ""), copies(r)] for r in file["added"]],
        "removed": [[r.get("name", ""), r.get("version", ""), copies(r)] for r in file["removed"]],
        "changed": [[r.get("name", ""), r.get("from", ""), r.get("to", ""), copies(r, "from_copies"), copies(r, "to_copies")]
                    for r in file["changed"]],
    }


def corpus_shortfalls(ledger):
    """A selected commit without native truth cannot earn a commit or package toward the bar."""
    expected = {p["name"]: p["ecosystem"] for p in PINS["projects"]}
    selected = collections.defaultdict(set)
    graded = collections.Counter()
    projects = collections.defaultdict(set)
    changes = collections.Counter()
    short = set()
    for name, commit, added, removed, changed, _, ok in ledger:
        eco = expected[name]
        if commit in selected[name]:
            short.add(eco)
        selected[name].add(commit)
        if ok:
            projects[eco].add(name)
            graded[eco] += 1
            changes[eco] += added + removed + changed
    for name, eco in expected.items():
        if len(selected[name]) != PINS["commits"]:
            short.add(eco)
    for eco, minimum in (("npm", 500), ("cargo", 300)):
        if graded[eco] < 100 or changes[eco] < minimum or len(projects[eco]) < 3:
            short.add(eco)
    return sorted(short)


def grade(corpus, binary, record=None):
    totals = collections.defaultdict(collections.Counter)
    failures, ledger = [], []
    for p in PINS["projects"]:
        slug, eco = p["name"].replace("/", "-"), p["ecosystem"]
        commits = json.load(open(os.path.join(corpus, "native", slug + ".json")))
        for c in commits:
            where = "%s %s" % (p["name"], c["commit"][:12])
            roots = [os.path.join(corpus, "sides", slug, c[k]) for k in ("parent", "commit")]
            args = [binary, "treedelta", "-locks"] + roots
            first = subprocess.run(args, capture_output=True, check=True).stdout
            if subprocess.run(args, capture_output=True, check=True).stdout != first:
                failures.append(where + ": not byte-stable")
            locks = json.loads(first)["locks"]
            if locks["unread"]:
                failures.append(where + ": unread " + json.dumps(locks["unread"][:3]))
            files = {f["path"]: f for f in locks["files"]}
            if len(files) != len(locks["files"]):
                failures.append(where + ": repeated lockfile")
            totals[eco]["commits"] += 1
            count = collections.Counter()
            differs, graded, any_row, native_detail = False, True, False, False
            for path in sorted(set(c["old"]) | set(c["new"])):
                sides = [os.path.join(r, path) for r in roots]
                data = [open(s, "rb").read() if os.path.exists(s) else None for s in sides]
                if any((data[i] is not None) != (path in c[k]) for i, k in enumerate(("old", "new"))):
                    failures.append("%s: %s: native listing and lockfile sides disagree" % (where, path))
                    continue
                if data[0] == data[1]:
                    if path in files:
                        failures.append("%s: %s: equal bytes are listed" % (where, path))
                    continue
                differs = True
                mine = files.pop(path, None)
                native = [c[k].get(path, {"packages": []}) for k in ("old", "new")]
                if mine is None:
                    failures.append("%s: %s: not listed" % (where, path))
                    continue
                if "unknown" in mine:
                    # A refused lockfile is unknown by the row, so it is counted and not graded.
                    graded = False
                    if "moved" in mine or any(mine.get(k) for k in (
                            "added", "removed", "changed", "source_changed", "integrity_removed",
                            "commit_changed", "host_changed", "location_changed", "integrity_changed", "uncompared")):
                        failures.append("%s: %s: refused and has rows" % (where, path))
                    totals[eco]["refused " + mine["unknown"]] += 1
                    continue
                if "failed" in native[0] or "failed" in native[1]:
                    graded = False
                    totals[eco]["no native list"] += 1
                    print("no native list:", where, path, [n.get("failed") for n in native])
                    continue
                # An entry left out is said, and a native change in one would read as missing below.
                totals[eco]["uncompared entries"] += len(mine.get("uncompared", []))
                want = difference(eco, native[0]["packages"], native[1]["packages"])
                # Same versions can change source class, integrity or Git revision.
                if want["reclassed"] or want["unsigned"] or want["commits"]:
                    native_detail = True
                got = rows(mine)
                for kind in ("added", "removed", "changed"):
                    extra = [r for r in got[kind] if r not in want[kind]]
                    short = [r for r in want[kind] if r not in got[kind]]
                    if extra or short or len(got[kind]) != len(want[kind]):
                        failures.append("%s: %s: %s not native %s missing %s" % (where, path, kind, extra[:4], short[:4]))
                    count[kind] += len(want[kind])
                if mine["moved"] != want["moved"]:
                    failures.append("%s: %s: moved %d native %d" % (where, path, mine["moved"], want["moved"]))
                sources = sorted((r.get("name", ""), r.get("version", ""), r["from"], r["to"])
                                 for r in mine["source_changed"])
                if sources != want["reclassed"]:
                    failures.append("%s: %s: source transitions differ from native entries" % (where, path))
                if eco == "npm":
                    unsigned = sorted((r.get("name", ""), r.get("version", ""), r.get("copies", 1))
                                      for r in mine["integrity_removed"])
                    if unsigned != want["unsigned"]:
                        failures.append("%s: %s: integrity losses differ from native entries" % (where, path))
                else:
                    revisions = sorted((r["name"], r["version"], r.get("copies", 1))
                                       for r in mine.get("commit_changed", []))
                    if revisions != want["commits"]:
                        failures.append("%s: %s: Git revision changes differ from cargo metadata" % (where, path))
                    count["revision rows"] += len(revisions)
                    count["integrity rows, no native"] += len(mine["integrity_removed"])
                count["moved"] += want["moved"]
                count["source rows"] += len(mine["source_changed"])
                if eco == "npm":
                    count["integrity rows"] += len(mine["integrity_removed"])
                if any(mine.get(k) for k in ("added", "removed", "changed", "source_changed", "integrity_removed",
                                              "commit_changed", "host_changed", "location_changed", "integrity_changed")):
                    any_row = True
            for path in files:
                failures.append("%s: %s: listed and not a lockfile of either side" % (where, path))
            packages_changed = count["added"] + count["removed"] + count["changed"]
            if not differs:
                failures.append(where + ": no changed lockfile bytes")
            if differs and graded and packages_changed == 0 and not native_detail:
                totals[eco]["bytes and no package"] += 1
                if any_row:
                    failures.append(where + ": rows on a commit with no package change")
                else:
                    totals[eco]["of those no row"] += 1
            if graded:
                totals[eco]["graded commits"] += 1
                totals[eco]["graded changed packages"] += packages_changed
            totals[eco]["changed packages"] += packages_changed
            totals[eco].update(count)
            # project, commit, added, removed, changed, moved, graded. pins.json gives the parent of each.
            ledger.append([p["name"], c["commit"][:12], count["added"], count["removed"], count["changed"],
                           count["moved"], int(graded)])
    for eco in sorted(totals):
        print(eco, json.dumps(dict(sorted(totals[eco].items()))))
    short = corpus_shortfalls(ledger)
    equal = sum(t["bytes and no package"] for t in totals.values())
    print("failures", len(failures), "short", short, "bytes-and-no-package commits", equal)
    for f in failures[:40]:
        print(" ", f)
    if record:
        with open(record, "w") as f:
            f.write("[\n" + ",\n".join(json.dumps(r) for r in ledger) + "\n]\n")
    sys.exit(1 if failures or short or equal < 10 else 0)


if __name__ == "__main__":
    grade(*map(os.path.abspath, sys.argv[1:]))
