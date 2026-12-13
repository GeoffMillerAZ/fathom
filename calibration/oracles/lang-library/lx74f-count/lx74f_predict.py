"""The LX-74f predictor (T146-R3): what the rules would answer, member by member.

Applies the rule order of item a and the convention of item b of the LX-74f design note (revision 3), as corrected
under T146-R2 and with the signal of T146-R5, to the output of the independent oracle `lx74f-oracle.cjs`. It is
written from the note, not from the product's code. It reuses the LX-74d counter's public-name scrubber and its M8
match (`../lx74d-holdout/lx74d-count.py`), read only.

Each present section is one member and one endpoint (the LX-74c B8 unit): an answered pair counts two endpoints and an
added or removed section one. Every member is counted exactly once, on its own side, under the first rule that takes it.

T148 narrows the answer to the exact core. `classify` gives every admitted member of every revision its class, core or
candidate, in two phases (T148-R4 correction, line 1): by name, a container heading of the same name on either side;
then by path, the heading path and ancestors built with and without container headings. The class decides no outcome.
In each tier the candidate rule follows that tier's withheld check: a unit with a candidate member reads
unknown-identity, each member once on its own side.
"""
import collections
import importlib.util
from pathlib import Path

HERE = Path(__file__).resolve().parent
_SPEC = importlib.util.spec_from_file_location("lx74d_count", HERE.parent / "lx74d-holdout" / "lx74d-count.py")
COUNT = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(COUNT)
scrubbed, m8 = COUNT.scrubbed, COUNT.m8

ANSWERED = frozenset(("added", "removed", "changed", "changed:body", "changed:level", "changed:both", "equal", "clean-pair"))


def key(section):
    """The name group key: the reported (public) name."""
    return scrubbed(section["name"])


def tiled(side, raw):
    """Byte tiling from the first heading to the end of the source, as LX-74d's P1 states it."""
    rows = side["sections"]
    if not rows:
        return False
    for i, s in enumerate(rows):
        if i + 1 < len(rows):
            if s["spanEnd"] >= len(raw) or raw[s["spanEnd"]] != 10 or rows[i + 1]["spanStart"] != s["spanEnd"] + 1:
                return False
        elif not (s["spanEnd"] == len(raw) or (s["spanEnd"] + 1 == len(raw) and raw[s["spanEnd"]] == 10)):
            return False
    return True


def status(side, raw, skip):
    """How the delta takes a side (T146-R5).

    absent: no bytes. skipped: the reader skips the file. rejected: today's rejection, residual `no-fingerprint` for
    every symbol of both sides. whole: no container heading, read as today. partial: read in part, which needs at least
    one `container-heading` section, at least one exact section, and sections that tile.
    """
    if not side["present"]:
        return "absent"
    if skip:
        return "skipped"
    rows = side["sections"]
    if side["file_causes"] or not rows:
        return "rejected"
    container = any(s["cause"] == "container-heading" for s in rows)
    exact = any(s["cause"] is None for s in rows)
    if not container:
        if not all(s["cause"] is None for s in rows):
            raise ValueError("a withheld section on a side with no container heading")
        return "whole"
    if not exact or not tiled(side, raw):
        return "rejected"
    return "partial"


def stack_paths(side):
    """Heading path and ancestors from document-level sections only (convention b), rebuilt and checked."""
    stack = []
    for s in side["sections"]:
        if s["container"]:
            continue
        while stack and stack[-1]["level"] >= s["level"]:
            stack.pop()
        s["_ancestors"] = list(stack)
        s["_path"] = tuple(scrubbed(a["name"]) for a in stack) + (key(s),)
        outline = [a["name"] for a in stack] + [s["name"]]
        ancestors = [{"name": a["name"], "level": a["level"], "admitted": a["cause"] is None} for a in stack]
        if outline != s["outline"] or ancestors != s["ancestors"]:
            raise ValueError("the oracle's outline disagrees with the document-level stack")
        stack.append(s)


def ancestor_dict(section):
    return {"name": section["name"], "level": section["level"], "heading": section["heading"]}


def ancestors_fail(z, w):
    """Rule 5's ancestor match: any ancestor that is not exact fails, then LX-74d's pairwise M8 match."""
    if any(a["cause"] is not None for a in z["_ancestors"] + w["_ancestors"]):
        return True
    za, wa = [ancestor_dict(a) for a in z["_ancestors"]], [ancestor_dict(a) for a in w["_ancestors"]]
    if za and wa:
        return any(not m8(a, b) for a, b in zip(za, wa))
    return len(za) != len(wa)


def compare(z, w, pair_label):
    if not m8(z, w):
        return "unknown-identity" if pair_label == "name" else "unknown-identity-section"
    level, body = z["level"] != w["level"], z["body"] != w["body"]
    if not level and not body:
        return "equal" if pair_label == "name" else "clean-pair"
    if pair_label == "name":
        return "changed"
    return "changed:both" if level and body else ("changed:level" if level else "changed:body")


def classify(sides):
    """Every admitted member's class, {(side, index): "core" | "candidate"}, whatever the side states."""
    names = {s["name"] for side in sides for s in side["sections"] if s["container"]}
    out = {}
    for i, side in enumerate(sides):
        doc, every = [], []
        for j, s in enumerate(side["sections"]):
            while every and every[-1][1] >= s["level"]:
                every.pop()
            if s["container"]:
                every.append((s["name"], s["level"]))
                continue
            while doc and doc[-1][1] >= s["level"]:
                doc.pop()
            if s["cause"] is None:
                out[(i, j)] = "candidate" if s["name"] in names or doc != every else "core"
            doc.append((s["name"], s["level"]))
            every.append((s["name"], s["level"]))
    return out


def predict(sides, raws, skips, emitted=None):
    """Return one outcome per member: a list of (side, index, outcome, rule), in side and document order.

    When `emitted` is a list, each entry the predicted document makes is appended to it as
    (kind, name key, heading path or None, before index or None, after index or None)."""
    states = [status(s, r, k) for s, r, k in zip(sides, raws, skips)]
    classes = classify(sides)
    candidate = lambda members: any(classes.get((i, j)) == "candidate" for i, j, _ in members)
    out = {}

    def emit(kind, name, path, before, after):
        if emitted is not None:
            emitted.append((kind, name, path, before, after))

    def put(i, j, outcome, rule):
        if (i, j) in out:
            raise ValueError("a member counted twice")
        out[(i, j)] = (outcome, rule)

    present = [i for i in (0, 1) if states[i] != "absent"]
    if "skipped" in states:
        for i in present:
            for j, _ in enumerate(sides[i]["sections"]):
                put(i, j, f"skipped:{skips[i]}" if states[i] == "skipped" else "no-fingerprint", "skipped-side")
    elif "rejected" in states:
        for i in present:
            for j, _ in enumerate(sides[i]["sections"]):
                put(i, j, "no-fingerprint", "rejected-side")
    else:
        for i in present:
            stack_paths(sides[i])
        # Rule 1: container headings, and every name group that shares a container heading's name on either side.
        names = {key(s) for i in present for s in sides[i]["sections"] if s["container"]}
        groups = [collections.defaultdict(list), collections.defaultdict(list)]
        for i in present:
            for j, s in enumerate(sides[i]["sections"]):
                if s["container"]:
                    put(i, j, "no-fingerprint", "rule1-container")
                elif key(s) in names:
                    put(i, j, "no-fingerprint", "rule1-suppressed")
                else:
                    groups[i][key(s)].append((j, s))
        path_ok = all(tiled(sides[i], raws[i]) for i in present)
        for name in sorted(groups[0].keys() | groups[1].keys()):
            xs, ys = groups[0].get(name, []), groups[1].get(name, [])
            members = [(0, j, s) for j, s in xs] + [(1, j, s) for j, s in ys]
            withheld = any(s["cause"] is not None for _, _, s in members)
            if len(xs) <= 1 and len(ys) <= 1:
                # Rule 2: the name tier.
                if withheld:
                    for i, j, _ in members:
                        put(i, j, "no-fingerprint", "rule2")
                elif candidate(members):
                    for i, j, _ in members:
                        put(i, j, "unknown-identity", "candidate")
                elif not xs:
                    put(1, ys[0][0], "added", "name-tier")
                    emit("added", name, None, None, ys[0][0])
                elif not ys:
                    put(0, xs[0][0], "removed", "name-tier")
                    emit("removed", name, None, xs[0][0], None)
                else:
                    outcome = compare(xs[0][1], ys[0][1], "name")
                    put(0, xs[0][0], outcome, "name-tier")
                    put(1, ys[0][0], outcome, "name-tier")
                    if outcome == "changed":
                        emit("changed", name, None, xs[0][0], ys[0][0])
                continue
            if not path_ok:
                # Rule 3: a side that fails tiling.
                for i, j, s in members:
                    put(i, j, "no-fingerprint" if s["cause"] is not None else "unknown-identity-tiling", "rule3")
                continue
            paths = [collections.defaultdict(list), collections.defaultdict(list)]
            for i, j, s in members:
                paths[i][s["_path"]].append((j, s))
            for p in sorted(paths[0].keys() | paths[1].keys()):
                x, y = paths[0].get(p, []), paths[1].get(p, [])
                here = [(0, j, s) for j, s in x] + [(1, j, s) for j, s in y]
                if any(s["cause"] is not None for _, _, s in here):
                    for i, j, _ in here:
                        put(i, j, "no-fingerprint", "rule4")
                elif candidate(here):
                    for i, j, _ in here:
                        put(i, j, "unknown-identity", "candidate")
                elif len(x) > 1 or len(y) > 1:
                    for i, j, _ in here:
                        put(i, j, "unknown-occurrence", "rule5")
                elif not x:
                    put(1, y[0][0], "added", "rule5")
                    emit("added", name, p, None, y[0][0])
                elif not y:
                    put(0, x[0][0], "removed", "rule5")
                    emit("removed", name, p, x[0][0], None)
                else:
                    z, w = x[0][1], y[0][1]
                    outcome = "unknown-identity-ancestor" if ancestors_fail(z, w) else compare(z, w, "path")
                    put(0, x[0][0], outcome, "rule5")
                    put(1, y[0][0], outcome, "rule5")
                    if outcome.startswith("changed"):
                        emit("changed", name, p, x[0][0], y[0][0])
    rows = []
    for i in present:
        for j, _ in enumerate(sides[i]["sections"]):
            if (i, j) not in out:
                raise ValueError("a member left uncounted")
            rows.append((i, j) + out[(i, j)])
    return states, rows, classes
