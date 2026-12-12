"""LX-74d build evidence over the frozen development pool (bars B1, B2, B3, B5, B8).

B2 compares every product entry, in emitted order, with full identity, and
every residual, with the native document of lx74d_predict. Each emitted before
and after record must be, field for field, the symbol the door returned for
the same occurrence, with fingerprints that agree with what the native side
attests (lx74d_predict.grade_document). B3 compares emitted bytes with main's
adapter, and in a path-tier document the document fields (path, partial) with
main's. The ledger counts graded cases per N2 outcome and per fixture shape
and tops each short one up to 30 with seeded edits of pool documents (clean
pairs are not seeded). Shapes the door cannot construct are graded through the
view with authored inputs, counted apart from natural and seeded cases. B5
grades ten corrupted witnesses, a record mutant and a document-field mutant.
B8 replays every request a second time and compares bytes. B1 writes the
witness input for TestLX74dPathWitnessDevelopmentReplay.

The aggregate holds counts only. Mismatch receipts, the B1 input, the seeds and
the authored inputs carry source text and stay in the private output directory.
"""
import argparse
import base64
import collections
import copy
import hashlib
import json
import os
import random
import subprocess
from pathlib import Path

import lx74d_predict as P

COUNT = P.COUNT
SEED = 7474
FLOOR = 30
OUTCOMES = ("clean-pair", "changed:level", "changed:body", "changed:both", "added", "removed",
            "unknown-occurrence", "unknown-identity-ancestor", "unknown-identity-section",
            "unknown-identity-tiling", "no-fingerprint", "unusable-side-members")
SHAPES = ("S01-repeat-two-parents", "S02-repeat-one-parent", "S03-level-skip",
          "S04-ancestor-retitled-name-tier-sibling", "S05-ancestor-relevelled-equal-text",
          "S06-ancestor-relevelled-closing-hashes", "S07-subtree-moved", "S08-unique-before-repeated-after",
          "S09-top-level-beside-nested", "S10-two-ancestors-one-name", "S11-ancestor-userinfo-altered",
          "S12-ancestor-not-exact", "S13-path-member-not-exact", "S14-heading-dropped-by-caller",
          "S15-added-name-under-other-path", "S16-unusable-side", "S17-no-repeat-control")
# Not reachable through the door: a usable side has every section exact, and
# the door never drops a heading. These are graded through the view with
# authored inputs (the door's results with one section's exactness withheld or
# one section dropped, as a caller could pass them), counted apart (P6, P1).
AUTHORED = {"no-fingerprint", "unknown-identity-tiling", "S12-ancestor-not-exact",
            "S13-path-member-not-exact", "S14-heading-dropped-by-caller"}
NOT_SEEDED = {"clean-pair"} | AUTHORED
OTHER_DIGEST = "v1:sha256:" + "ab" * 32
CORRUPTIONS = ("ancestor-swapped", "depth-off-by-one", "path-on-unique-name", "missing-path-on-repeated-name",
               "pair-through-failed-ancestor", "entry-inside-repeated-path", "removed-path-exists-other-side",
               "kind-changed-on-markdown", "element-differs-only-in-userinfo", "entries-swapped")


class Adapter:
    def __init__(self, binary):
        self.p = subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self.n = 0

    def ask(self, path, raw, author=(), results=False):
        self.n += 1
        req = {"id": self.n, "path": path, "paths": [path, path],
               "source": [base64.b64encode(x).decode() for x in raw]}
        if author:
            req["author"] = [{"side": side, "start_byte": start, "op": op} for side, start, op in author]
        self.p.stdin.write(json.dumps(req, separators=(",", ":")).encode() + b"\n")
        self.p.stdin.flush()
        line = self.p.stdout.readline()
        if not line:
            raise RuntimeError("adapter ended during replay")
        out = json.loads(line)
        if out["id"] != self.n:
            raise RuntimeError("adapter answered out of order")
        document = base64.b64decode(out["document"])
        entries = [base64.b64decode(e) for e in out["entries"] or []]
        if results:
            return document, entries, [json.loads(base64.b64decode(x)) for x in out["results"]]
        return document, entries

    def close(self):
        self.p.stdin.close()
        if self.p.wait():
            raise RuntimeError("adapter failed")


def receipt(**fields):
    """A mismatch receipt: plain JSON values only (no tuple keys)."""
    return json.loads(json.dumps(fields, default=list))


def flat_residual_keys(doc):
    out = collections.defaultdict(lambda: [0, 0])
    for r in doc["residuals"]:
        out[r["record"] + ":" + r["reason"]][0] += r["before"]
        out[r["record"] + ":" + r["reason"]][1] += r["after"]
    return out


def labels(sides, predicted):
    """N2 outcomes and fixture shapes the native side reads in one case."""
    found = set()
    if predicted is None:
        return found
    doc, outcomes = predicted
    tier = P.tier_names(sides)
    for label, _, _ in outcomes:
        found.add(label)
    if "no-fingerprint" in found:
        found.add("S13-path-member-not-exact")
    usable = all(s["usable"] for s in sides if s["present"])
    if not tier:
        found.add("S17-no-repeat-control")
        return found
    if not usable:
        found.add("S16-unusable-side")
        return found
    if found & {"clean-pair", "changed:level", "changed:body", "changed:both"}:
        found.add("S01-repeat-two-parents")
    if "unknown-occurrence" in found:
        found.add("S02-repeat-one-parent")
    old, new = (COUNT.groups(s["sections"], P.public_name) for s in sides)
    for name in tier:
        x, y = old.get(name, []), new.get(name, [])
        if (len(x) == 1 and len(y) >= 2) or (len(y) == 1 and len(x) >= 2):
            found.add("S08-unique-before-repeated-after")
        for rows in (x, y):
            depths = {len(r["ancestors"]) for r in rows}
            if 0 in depths and len(depths) > 1:
                found.add("S09-top-level-beside-nested")
            for r in rows:
                chain = [a["level"] for a in r["ancestors"]] + [r["level"]]
                if any(b > a + 1 for a, b in zip(chain, chain[1:])):
                    found.add("S03-level-skip")
    for side in sides:
        # Two ancestors share a name when two heading lines at one depth do.
        seen = collections.defaultdict(set)
        tier_set = set(tier)
        for row, chain in zip(side["sections"], ancestor_chains(side)):
            if P.public_name(row) in tier_set:
                for depth, a in enumerate(chain):
                    seen[depth, P.public_name(a)].add(a["start"])
        if any(len(v) > 1 for v in seen.values()):
            found.add("S10-two-ancestors-one-name")
    pairs = pair_rows(sides, tier)
    for z, w in pairs:
        if "unknown-identity-ancestor" in found and any(a.get("inexact") for a in z["ancestors"] + w["ancestors"]):
            found.add("S12-ancestor-not-exact")
        for a, b in zip(z["ancestors"], w["ancestors"]):
            if a["level"] != b["level"]:
                found.add("S05-ancestor-relevelled-equal-text" if COUNT.m8(a, b) else "S06-ancestor-relevelled-closing-hashes")
            elif a["name"] != b["name"] and P.scrubbed(a["name"]) == P.scrubbed(b["name"]):
                found.add("S11-ancestor-userinfo-altered")
    removed = [o for o in outcomes if o[0] == "removed"]
    added = [o for o in outcomes if o[0] == "added"]
    for _, name, path in added:
        if old.get(name):
            found.add("S15-added-name-under-other-path")
    for _, rname, rpath in removed:
        for _, aname, apath in added:
            if rname != aname or rpath == apath:
                continue
            found.add("S07-subtree-moved")
            if len(rpath) == len(apath) and sum(u != v for u, v in zip(rpath, apath)) == 1:
                parent_old = rpath[:-1]
                siblings = [s for s in sides[0]["sections"] if P.public_path(s)[:-1] == parent_old
                            and P.public_name(s) not in tier]
                if siblings:
                    found.add("S04-ancestor-retitled-name-tier-sibling")
    return found


def ancestor_chains(side):
    """Each section's ancestor sections, by the P1 stack."""
    stack, out = [], []
    for row in side["sections"]:
        while stack and stack[-1]["level"] >= row["level"]:
            stack.pop()
        out.append(list(stack))
        stack.append(row)
    return out


def pair_rows(sides, tier):
    old, new = (COUNT.groups(s["sections"], P.public_name) for s in sides)
    out = []
    for name in tier:
        xp = COUNT.groups(old.get(name, []), COUNT.pathkey)
        yp = COUNT.groups(new.get(name, []), COUNT.pathkey)
        for key in xp.keys() & yp.keys():
            if len(xp[key]) == 1 and len(yp[key]) == 1:
                out.append((xp[key][0], yp[key][0]))
    return out


class Run:
    def __init__(self, args):
        self.node = COUNT.Stream([str(args.node), str(Path(__file__).with_name("lx74d-native.cjs")), str(args.oracle)])
        self.cand, self.base = Adapter(args.candidate), Adapter(args.baseline)
        self.summary = collections.Counter()
        self.ledger = {k: collections.Counter() for k in OUTCOMES + SHAPES}
        self.receipts = []
        self.requests = []   # (path, raw) for B8
        self.digests = []
        self.graded = []     # cases kept for B5
        self.b1 = None

    def close(self):
        for a in (self.cand, self.base):
            a.close()
        self.node.close()

    def case(self, cls, ident, path, raw, author=()):
        sides = P.apply_edits([COUNT.snapshot(self.node, path, x) for x in raw], author)
        predicted = P.predict(path, sides)
        doc_bytes, entry_bytes, results = self.cand.ask(path, raw, author, results=True)
        base_bytes, base_entries = self.base.ask(path, raw, author)
        self.requests.append((path, raw, tuple(author)))
        self.digests.append(hashlib.sha256(doc_bytes).hexdigest())
        actual = json.loads(doc_bytes)
        base = json.loads(base_bytes)
        self.summary[cls + ":cases"] += 1
        ok = True
        # B2: the full ordered entry list and every residual against the native document.
        if predicted is None:
            self.summary[cls + ":skip-graded-by-main"] += 1
            if doc_bytes != base_bytes:
                ok = False
                self.fail(cls, "B2", "skipped side differs from main", ident, path)
        else:
            want = predicted[0]
            self.summary[cls + ":expected-entries"] += len(want["entries"])
            self.summary[cls + ":actual-entries"] += len(actual["entries"] or [])
            self.summary[cls + ":path-entries"] += sum("heading_path" in e["identity"] for e in want["entries"])
            self.summary[cls + ":bound-records"] += sum(bool(e.get(k)) for e in actual["entries"] or [] for k in ("before", "after"))
            issues = P.grade_document(want, actual, results, sides)
            if issues:
                ok = False
                self.fail(cls, "B2", "; ".join(sorted(set(issues))), ident, path, expected=want,
                          actual={"entries": [P.project(e) for e in actual["entries"] or []],
                                  "residuals": actual["residuals"]})
            if any(r["reason"] == "kind-changed" for r in actual["residuals"] or []):
                ok = False
                self.fail(cls, "B2-kind-changed", "Markdown emitted kind-changed", ident, path)
        # B3: emitted bytes against main.
        tier = bool(P.tier_names(sides)) and all(s["usable"] for s in sides if s["present"])
        if predicted is None or not tier:
            self.summary[cls + ":B3-whole-document"] += 1
            if doc_bytes != base_bytes:
                ok = False
                self.fail(cls, "B3-document", "no path-tier group yet bytes differ from main", ident, path)
        else:
            self.summary[cls + ":B3-path-tier-documents"] += 1
            if P.header_issues(actual, base):
                ok = False
                self.fail(cls, "B3-document-fields", "path or partial differs from main", ident, path,
                          expected={k: base.get(k) for k in ("path", "partial")},
                          actual={k: actual.get(k) for k in ("path", "partial")})
            flat = [b for b, e in zip(entry_bytes, actual["entries"]) if "heading_path" not in e["identity"]]
            if flat != base_entries:
                ok = False
                self.fail(cls, "B3-entries", "an entry without heading_path differs from main", ident, path,
                          expected=[x.decode() for x in base_entries], actual=[x.decode() for x in flat])
            if not self.reconciles(sides, predicted, base, actual):
                ok = False
                self.fail(cls, "B3-residuals", "residual counts do not reconcile with the native witness", ident, path,
                          expected=dict(flat_residual_keys(base)), actual=dict(flat_residual_keys(actual)))
        found = labels(sides, predicted)
        if any(op == "drop" for _, _, op in author) and "unknown-identity-tiling" in found:
            found.add("S14-heading-dropped-by-caller")
        for label in found:
            self.ledger[label][cls + (":graded" if ok else ":disagreed")] += 1
        if ok:
            self.summary[cls + ":agreed"] += 1
            self.graded.append({"class": cls, "path": path, "predicted": predicted, "actual": actual,
                                "results": results, "sides": sides, "base": base, "tier": tier,
                                "labels": sorted(found)})
        # B1: every endpoint on a usable, path-usable side of door output, public names.
        for x, side in zip(raw, sides if not author else ()):
            if side["present"] and side["pathUsable"] and side["sections"]:
                expected = [{"name": P.public_name(s), "line": s["start"], "path": P.public_path(s)}
                            for s in side["sections"]]
                self.b1.write(json.dumps({"file": path, "source": base64.b64encode(x).decode(),
                                          "expected": expected}, separators=(",", ":")) + "\n")
                self.summary[cls + ":B1-sides"] += 1
                self.summary[cls + ":B1-endpoints"] += len(expected)
                tier_names = set(P.tier_names(sides))
                self.summary[cls + ":B1-path-tier-endpoints"] += sum(P.public_name(s) in tier_names for s in side["sections"])
        return sides, predicted, found, ok

    def reconciles(self, sides, predicted, base, actual):
        """P7: each reason equals main's count plus what the witness assigns to it,
        minus the path-tier endpoints it moves out of unknown-occurrence."""
        want = flat_residual_keys(base)
        old, new = (COUNT.groups(s["sections"], P.public_name) for s in sides)
        tier = P.tier_names(sides)
        want["symbol:unknown-occurrence"][0] -= sum(len(old.get(n, [])) for n in tier)
        want["symbol:unknown-occurrence"][1] -= sum(len(new.get(n, [])) for n in tier)
        assigned = collections.Counter()
        for label, name, path in predicted[1]:
            if label in ("unknown-occurrence", "unknown-identity-ancestor", "unknown-identity-section",
                         "unknown-identity-tiling", "no-fingerprint"):
                reason = label if label in ("unknown-occurrence", "no-fingerprint") else "unknown-identity"
                if path is None:
                    x, y = len(old.get(name, [])), len(new.get(name, []))
                else:
                    x = sum(P.public_path(r) == path for r in old.get(name, []))
                    y = sum(P.public_path(r) == path for r in new.get(name, []))
                assigned[reason, 0] += x
                assigned[reason, 1] += y
        for (reason, side), n in assigned.items():
            want["symbol:" + reason][side] += n
        got = flat_residual_keys(actual)
        norm = lambda d: {k: v for k, v in d.items() if any(v)}
        return norm(want) == norm(got)

    def fail(self, cls, bar, issue, ident, path, **extra):
        self.summary[cls + ":" + bar + ":mismatch"] += 1
        self.receipts.append(receipt(bar=bar, issue=issue, identity=ident, path=path, **extra))


# Seeded edits. Each generator takes a pool document and its native side and
# returns (before, after) bytes or None; the native grade decides the labels.
def lines_of(raw):
    return raw.splitlines(keepends=True)


def heading_text(raw_lines, row):
    line = raw_lines[row["start"] - 1].decode()
    stripped = line.rstrip("\r\n").lstrip(" ")
    return stripped.lstrip("#").strip(" \t")


def eol(raw_lines, row):
    line = raw_lines[row["start"] - 1]
    return b"\r\n" if line.endswith(b"\r\n") else b"\n"


def set_heading(raw_lines, row, level=None, suffix=b""):
    line = raw_lines[row["start"] - 1]
    end = eol(raw_lines, row) if line.endswith(b"\n") else b""
    body = line[:len(line) - len(end)]
    lead = len(body) - len(body.lstrip(b" "))
    hashes = len(body[lead:]) - len(body[lead:].lstrip(b"#"))
    new = body[:lead] + b"#" * (level or hashes) + body[lead + hashes:] + suffix + end
    out = list(raw_lines)
    out[row["start"] - 1] = new
    return out


def repeated_members(side):
    groups = COUNT.groups(side["sections"], P.public_name)
    paths = collections.Counter(tuple(P.public_path(r)) for r in side["sections"])
    return [r for name, rows in groups.items() if len(rows) >= 2 for r in rows if paths[tuple(P.public_path(r))] == 1]


def is_leaf(side, row):
    following = [s for s in side["sections"] if s["start"] > row["start"]]
    return not following or following[0]["level"] <= row["level"]


def ends_lf(raw):
    return raw if raw.endswith(b"\n") else raw + b"\n"


def g_body(rng, raw, side):
    rows = repeated_members(side)
    if not rows:
        return None
    r = rng.choice(rows)
    L = lines_of(raw)
    L.insert(r["start"], b"Seeded body edit." + eol(L, r))
    return raw, b"".join(L)


def g_level(rng, raw, side, body=False):
    rows = [r for r in repeated_members(side) if r["level"] <= 5 and r["ancestors"] and is_leaf(side, r)
            and r["ancestors"][-1]["level"] == r["level"] - 1]
    if not rows:
        return None
    r = rng.choice(rows)
    L = set_heading(lines_of(raw), r, level=r["level"] + 1)
    if body:
        L.insert(r["start"], b"Seeded body edit." + eol(L, r))
    return raw, b"".join(L)


def g_added(rng, raw, side, unique=False):
    groups = COUNT.groups(side["sections"], P.public_name)
    rows = [r for rows in groups.values() if (len(rows) == 1) == unique for r in rows]
    if not rows:
        return None
    r = rng.choice(rows)
    text = heading_text(lines_of(raw), r).encode()
    k = rng.randrange(10**6)
    return raw, ends_lf(raw) + b"\n# Seeded parent %d\n\n## " % k + text + b"\n\nSeeded.\n"


def g_removed(rng, raw, side):
    pair = g_added(rng, raw, side)
    return None if pair is None else (pair[1], pair[0])


def g_flip(rng, raw, side):
    return g_added(rng, raw, side, unique=True)


def g_duplicate(rng, raw, side):
    rows = [r for r in repeated_members(side) if is_leaf(side, r)]
    if not rows:
        return None
    r = rng.choice(rows)
    L = lines_of(raw)
    block = L[r["start"] - 1:r["end"]]
    if not block[-1].endswith(b"\n"):
        return None
    return raw, b"".join(L[:r["end"]] + block + L[r["end"]:])


def with_ancestor(side):
    return [r for r in repeated_members(side) if r["ancestors"]]


def ancestor_row(side, member, depth=-1):
    target = member["ancestors"][depth]
    for s in side["sections"]:
        if s["start"] < member["start"] and s["name"] == target["name"] and s["level"] == target["level"]:
            last = s
    return last


def g_ancestor_userinfo(rng, raw, side):
    rows = with_ancestor(side)
    if not rows:
        return None
    a = ancestor_row(side, rng.choice(rows))
    L = lines_of(raw)
    return (b"".join(set_heading(L, a, suffix=b" https://seed-a@example.test/")),
            b"".join(set_heading(L, a, suffix=b" https://seed-b@example.test/")))


def g_section_userinfo(rng, raw, side):
    groups = COUNT.groups(side["sections"], P.public_name)
    names = [n for n, rows in groups.items() if len(rows) >= 2 and len({tuple(P.public_path(r)) for r in rows}) == len(rows)]
    if not names:
        return None
    rows = groups[rng.choice(sorted(names))]
    odd = rng.choice(rows)
    before, after = lines_of(raw), lines_of(raw)
    for r in rows:
        before = set_heading(before, r, suffix=b" https://seed-a@example.test/")
        after = set_heading(after, r, suffix=b" https://seed-b@example.test/" if r is odd else b" https://seed-a@example.test/")
    return b"".join(before), b"".join(after)


def g_relevel(rng, raw, side, hashes=False):
    """Re-level an ancestor and its subtree one deeper, so the paths keep their shape."""
    rows = with_ancestor(side)
    if not rows:
        return None
    a = ancestor_row(side, rng.choice(rows))
    subtree = [a]
    for s in side["sections"]:
        if s["start"] > a["start"]:
            if s["level"] <= a["level"]:
                break
            subtree.append(s)
    if any(s["level"] >= 6 for s in subtree):
        return None
    L = lines_of(raw)
    for s in subtree:
        L = set_heading(L, s, level=s["level"] + 1, suffix=b" ##" if hashes and s is a else b"")
    return raw, b"".join(L)


def g_retitle(rng, raw, side):
    rows = with_ancestor(side)
    if not rows:
        return None
    a = ancestor_row(side, rng.choice(rows))
    return raw, b"".join(set_heading(lines_of(raw), a, suffix=b" seeded"))


def g_move(rng, raw, side):
    rows = [r for r in with_ancestor(side) if is_leaf(side, r)]
    if not rows:
        return None
    r = rng.choice(rows)
    parent = ancestor_row(side, r)
    names = COUNT.groups(side["sections"], P.public_name)
    others = [s for s in side["sections"] if s["level"] == parent["level"] and s["start"] != parent["start"]
              and not any(P.public_path(x)[:-1] == P.public_path(s) for x in names[P.public_name(r)])]
    if not others:
        return None
    target = rng.choice(others)
    L = lines_of(raw)
    block = L[r["start"] - 1:r["end"]]
    if not block[-1].endswith(b"\n"):
        return None
    rest = L[:r["start"] - 1] + L[r["end"]:]
    at = target["end"] - (len(block) if target["start"] > r["start"] else 0)
    return raw, b"".join(rest[:at] + block + rest[at:])


def g_toplevel(rng, raw, side):
    groups = COUNT.groups(side["sections"], P.public_name)
    rows = [rows[0] for rows in groups.values() if len(rows) >= 2 and all(r["ancestors"] for r in rows)]
    if not rows:
        return None
    text = heading_text(lines_of(raw), rng.choice(rows)).encode()
    return raw, ends_lf(raw) + b"\n# " + text + b"\n\nSeeded.\n"


def g_two_ancestors(rng, raw, side):
    rows = with_ancestor(side)
    if not rows:
        return None
    a = ancestor_row(side, rng.choice(rows))
    others = [s for s in side["sections"] if s["level"] == a["level"] and s["start"] != a["start"]
              and any(x["start"] > s["start"] for x in side["sections"])]
    if not others:
        return None
    b = rng.choice(others)
    L = lines_of(raw)
    line = L[b["start"] - 1]
    end = eol(L, b) if line.endswith(b"\n") else b""
    L[b["start"] - 1] = b" " * 0 + b"#" * b["level"] + b" " + heading_text(L, a).encode() + end
    return raw, b"".join(L)


def g_unusable(rng, raw, side):
    if not repeated_members(side):
        return None
    return raw, ends_lf(raw) + b"\nSeeded setext\n=============\n"


def g_userinfo_entry(rng, raw, side):
    """A changed path entry under an ancestor whose reported name carries a URL."""
    rows = with_ancestor(side)
    if not rows:
        return None
    r = rng.choice(rows)
    a = ancestor_row(side, r)
    L = set_heading(lines_of(raw), a, suffix=b" https://seed@example.test/")
    before = list(L)
    L.insert(r["start"], b"Seeded body edit." + eol(L, r))
    return b"".join(before), b"".join(L)


SEEDERS = {
    "changed:body": g_body, "changed:level": g_level, "changed:both": lambda r, x, s: g_level(r, x, s, body=True),
    "added": g_added, "removed": g_removed, "unknown-occurrence": g_duplicate,
    "unknown-identity-ancestor": g_ancestor_userinfo, "unknown-identity-section": g_section_userinfo,
    "unusable-side-members": g_unusable, "S01-repeat-two-parents": g_body, "S02-repeat-one-parent": g_duplicate,
    "S03-level-skip": g_level, "S04-ancestor-retitled-name-tier-sibling": g_retitle,
    "S05-ancestor-relevelled-equal-text": g_relevel,
    "S06-ancestor-relevelled-closing-hashes": lambda r, x, s: g_relevel(r, x, s, hashes=True),
    "S07-subtree-moved": g_move, "S08-unique-before-repeated-after": g_flip, "S09-top-level-beside-nested": g_toplevel,
    "S10-two-ancestors-one-name": g_two_ancestors, "S11-ancestor-userinfo-altered": g_ancestor_userinfo,
    "S15-added-name-under-other-path": g_added, "S16-unusable-side": g_unusable, "S17-no-repeat-control": None,
}


def corrupt(kind, case, rng):
    """Return a corrupted copy of the native document, or None if the case cannot carry it."""
    doc = copy.deepcopy(case["predicted"][0])
    entries = doc["entries"]
    path_entries = [e for e in entries if "heading_path" in e["identity"]]
    flat_entries = [e for e in entries if "heading_path" not in e["identity"]]
    outcomes = case["predicted"][1]
    sym = {r["reason"]: r for r in doc["residuals"] if r["record"] == "symbol"}

    def lower(reason):
        r = sym.get(reason)
        if not r or r["before"] < 1 or r["after"] < 1:
            return False
        r["before"] -= 1
        r["after"] -= 1
        return True

    if kind == "ancestor-swapped":
        cands = [e for e in path_entries if len(e["identity"]["heading_path"]) >= 2]
        parents = sorted({tuple(e["identity"]["heading_path"][:-1]) for e in path_entries})
        for e in cands:
            other = [p for p in parents if p and p[-1] != e["identity"]["heading_path"][-2]]
            if other:
                e["identity"]["heading_path"][-2] = other[0][-1]
                return doc
        return None
    if kind == "depth-off-by-one":
        for e in path_entries:
            if len(e["identity"]["heading_path"]) >= 2:
                del e["identity"]["heading_path"][0]
                return doc
        return None
    if kind == "path-on-unique-name":
        if flat_entries:
            flat_entries[0]["identity"]["heading_path"] = [flat_entries[0]["identity"]["name"]]
            return doc
        return None
    if kind == "missing-path-on-repeated-name":
        if path_entries:
            del path_entries[0]["identity"]["heading_path"]
            return doc
        return None
    if kind == "pair-through-failed-ancestor":
        for label, name, path in outcomes:
            if label == "unknown-identity-ancestor" and lower("unknown-identity"):
                entries.append({"kind": "changed", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": name,
                                "owner": Path(case["path"]).stem, "occurrence": 1, "heading_path": path}})
                entries.sort(key=P.entry_order)
                return doc
        return None
    if kind == "entry-inside-repeated-path":
        for label, name, path in outcomes:
            if label == "unknown-occurrence" and lower("unknown-occurrence"):
                entries.append({"kind": "added", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": name,
                                "owner": Path(case["path"]).stem, "occurrence": 1, "heading_path": path}})
                entries.sort(key=P.entry_order)
                return doc
        return None
    if kind == "removed-path-exists-other-side":
        for label, name, path in outcomes:
            if label == "clean-pair":
                entries.append({"kind": "removed", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": name,
                                "owner": Path(case["path"]).stem, "occurrence": 1, "heading_path": path}})
                entries.sort(key=P.entry_order)
                return doc
        return None
    if kind == "kind-changed-on-markdown":
        if entries:
            entries[0]["kind"] = "kind-changed"
            return doc
        return None
    if kind == "element-differs-only-in-userinfo":
        for e in path_entries:
            for i, part in enumerate(e["identity"]["heading_path"]):
                if "https://example.test/" in part:
                    e["identity"]["heading_path"][i] = part.replace("https://example.test/", "https://seed@example.test/")
                    return doc
        return None
    if kind == "entries-swapped":
        if len(entries) >= 2 and entries[0] != entries[1]:
            entries[0], entries[1] = entries[1], entries[0]
            return doc
        return None
    raise ValueError(kind)


def grade_against(doc, case):
    return not P.grade_document(doc, case["actual"], case["results"], case["sides"])


def projection_only(doc, actual):
    """The FIX 1 comparator, kept to show what the record mutant passed."""
    got = {"entries": [P.project(e) for e in actual["entries"] or []],
           "residuals": [r for r in actual["residuals"] or [] if r["record"] in ("<document>", "symbol")]}
    return got["entries"] == doc["entries"] and got["residuals"] == doc["residuals"]


def record_mutant(case):
    """A path-tier entry's before-body fingerprint changed to another valid hash."""
    actual = copy.deepcopy(case["actual"])
    for entry in actual["entries"] or []:
        record = entry.get("before")
        if "heading_path" in entry["identity"] and record and record.get("body_fingerprint") != OTHER_DIGEST:
            record["body_fingerprint"] = OTHER_DIGEST
            return actual
    return None


# Authored inputs: (before, after, edits) where an edit is (side, start byte, op).
def a_member_inexact(rng, raw, side):
    rows = repeated_members(side)
    if not rows:
        return None
    r = rng.choice(rows)
    L = lines_of(raw)
    L.insert(r["start"], b"Seeded body edit." + eol(L, r))
    return raw, b"".join(L), [(0, r["spanStart"], "inexact")]


def a_ancestor_inexact(rng, raw, side):
    rows = with_ancestor(side)
    if not rows:
        return None
    r = rng.choice(rows)
    a = ancestor_row(side, r)
    L = lines_of(raw)
    L.insert(r["start"], b"Seeded body edit." + eol(L, r))
    return raw, b"".join(L), [(0, a["spanStart"], "inexact")]


def a_drop(rng, raw, side):
    if len(side["sections"]) < 2 or not repeated_members(side):
        return None
    d = rng.choice(side["sections"][1:])
    return raw, raw, [(0, d["spanStart"], "drop")]


AUTHORS = {"no-fingerprint": a_member_inexact, "S13-path-member-not-exact": a_member_inexact,
           "S12-ancestor-not-exact": a_ancestor_inexact, "unknown-identity-tiling": a_drop,
           "S14-heading-dropped-by-caller": a_drop}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("selection", type=Path)
    ap.add_argument("node", type=Path)
    ap.add_argument("oracle", type=Path)
    ap.add_argument("candidate", type=Path)
    ap.add_argument("baseline", type=Path)
    ap.add_argument("out", type=Path, help="new private directory")
    ap.add_argument("--seed", type=int, default=SEED)
    a = ap.parse_args()
    a.out.mkdir(mode=0o700)
    plan = json.loads(a.selection.read_bytes())
    run = Run(a)
    run.b1 = (a.out / "b1-witness.jsonl").open("x")
    pool_docs = []
    try:
        for subject in plan["selection"]:
            blobs = COUNT.Stream(["git", "-C", subject["root"], "cat-file", "--batch"])
            try:
                for site in subject["files"]:
                    raw = [blobs.blob(site[k]) for k in ("before", "after")]
                    ident = {"subject": subject["name"], "commit": site["commit"], "path": site["path"]}
                    sides, predicted, found, ok = run.case("history", ident, site["path"], raw)
                    if sides[1]["present"] and sides[1]["pathUsable"] and repeated_members(sides[1]):
                        pool_docs.append((subject["name"], site["path"], site["after"], raw[1], sides[1]))
            finally:
                blobs.close()
        # Seeded top-ups: each short label reaches the floor, in a fixed order.
        natural = {k: v["history:graded"] for k, v in run.ledger.items()}
        unique_docs = sorted({(d[0], d[1], d[2]): d for d in pool_docs}.values(), key=lambda d: (d[0], d[1], d[2]))
        seeds = (a.out / "seeds.jsonl").open("x")
        seeded_total = collections.Counter()
        for label in OUTCOMES + SHAPES:
            if label in NOT_SEEDED or SEEDERS.get(label) is None:
                continue
            rng = random.Random(f"{a.seed}:{label}")
            order = list(unique_docs)
            rng.shuffle(order)
            tries = 0
            while run.ledger[label]["history:graded"] + run.ledger[label]["seed:graded"] < FLOOR and tries < 40 * FLOOR:
                subject, path, oid, raw, side = order[tries % len(order)]
                tries += 1
                pair = SEEDERS[label](rng, raw, side)
                if pair is None or pair[0] == pair[1]:
                    continue
                probe = [COUNT.snapshot(run.node, path, x) for x in pair]
                if label not in labels(probe, P.predict(path, probe)):
                    continue
                ident = {"subject": subject, "seed_for": label, "base_blob": oid, "try": tries}
                run.case("seed", ident, path, list(pair))
                seeded_total[label] += 1
                seeds.write(json.dumps({"identity": ident, "path": path, "sha256": [hashlib.sha256(x).hexdigest() for x in pair],
                                        "source": [base64.b64encode(x).decode() for x in pair]}, separators=(",", ":")) + "\n")
        # One seeded case carries a URL ancestor for the userinfo corruption.
        rng = random.Random(f"{a.seed}:userinfo-entry")
        for subject, path, oid, raw, side in unique_docs:
            pair = g_userinfo_entry(rng, raw, side)
            if pair:
                run.case("seed", {"subject": subject, "seed_for": "B5-userinfo-entry", "base_blob": oid}, path, list(pair))
                seeds.write(json.dumps({"identity": {"seed_for": "B5-userinfo-entry", "base_blob": oid}, "path": path,
                                        "sha256": [hashlib.sha256(x).hexdigest() for x in pair],
                                        "source": [base64.b64encode(x).decode() for x in pair]}, separators=(",", ":")) + "\n")
                break
        seeds.close()
        # Authored inputs for the shapes the door cannot construct, counted apart.
        authored = (a.out / "authored.jsonl").open("x")
        for label in sorted(AUTHORED):
            rng = random.Random(f"{a.seed}:authored:{label}")
            order = list(unique_docs)
            rng.shuffle(order)
            probe_label = "unknown-identity-tiling" if label == "S14-heading-dropped-by-caller" else label
            tries = 0
            while run.ledger[label]["authored:graded"] < FLOOR and tries < 40 * FLOOR:
                subject, path, oid, raw, side = order[tries % len(order)]
                tries += 1
                made = AUTHORS[label](rng, raw, side)
                if made is None:
                    continue
                before, after, edits = made
                pair = [before, after]
                probe = P.apply_edits([COUNT.snapshot(run.node, path, x) for x in pair], edits)
                if probe_label not in labels(probe, P.predict(path, probe)):
                    continue
                ident = {"subject": subject, "authored_for": label, "base_blob": oid, "try": tries}
                run.case("authored", ident, path, pair, author=edits)
                authored.write(json.dumps({"identity": ident, "path": path, "edits": edits,
                                           "sha256": [hashlib.sha256(x).hexdigest() for x in pair],
                                           "source": [base64.b64encode(x).decode() for x in pair]},
                                          separators=(",", ":")) + "\n")
        authored.close()
        run.b1.close()
        # B5: each corruption applied to up to 30 graded cases must be rejected.
        b5 = {}
        rng = random.Random(f"{a.seed}:B5")
        cases = [c for c in run.graded if c["predicted"] is not None]
        for kind in CORRUPTIONS:
            applied = rejected = 0
            for c in cases:
                if applied >= FLOOR:
                    break
                doc = corrupt(kind, c, rng)
                if doc is None:
                    continue
                applied += 1
                rejected += not grade_against(doc, c)
            b5[kind] = {"applied": applied, "rejected": rejected}
        # The record mutant: B2 must reject it; the FIX 1 projection accepted it.
        mutant = {"applied": 0, "rejected": 0, "projection_accepted": 0}
        for c in cases:
            if mutant["applied"] >= FLOOR:
                break
            m = record_mutant(c)
            if m is None:
                continue
            mutant["applied"] += 1
            mutant["rejected"] += bool(P.grade_document(c["predicted"][0], m, c["results"], c["sides"]))
            mutant["projection_accepted"] += projection_only(c["predicted"][0], m)
        # The header mutant: a path-tier document's path and partial changed; B3 must reject it.
        header = {"applied": 0, "rejected": 0}
        for c in cases:
            if header["applied"] >= FLOOR:
                break
            if not c["tier"]:
                continue
            m = dict(c["actual"], path="other.md", partial=True)
            header["applied"] += 1
            header["rejected"] += bool(P.header_issues(m, c["base"]))
        # B8: a second candidate run over every request, byte for byte.
        again = Adapter(a.candidate)
        b8_diff = sum(hashlib.sha256(again.ask(path, raw, author)[0]).hexdigest() != d
                      for (path, raw, author), d in zip(run.requests, run.digests))
        again.close()
    finally:
        run.close()
    ledger = {}
    for label in OUTCOMES + SHAPES:
        row = run.ledger[label]
        graded = row["history:graded"] + row["seed:graded"] + row["authored:graded"]
        ledger[label] = {"natural": row["history:graded"], "seeded": row["seed:graded"],
                         "authored": row["authored:graded"],
                         "disagreed": row["history:disagreed"] + row["seed:disagreed"] + row["authored:disagreed"],
                         "graded": graded, "floor_met": graded >= FLOOR, "authored_only": label in AUTHORED,
                         "seeded_allowed": label not in NOT_SEEDED}
    out = {"seed": a.seed, "floor": FLOOR, "summary": dict(sorted(run.summary.items())), "ledger": ledger,
           "b5": b5, "record_mutant": mutant, "header_mutant": header, "b8": {"requests": len(run.requests), "byte_differences": b8_diff},
           "receipts": len(run.receipts)}
    with (a.out / "receipts.jsonl").open("x") as f:
        for r in run.receipts:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    with (a.out / "evidence.json").open("x") as f:
        json.dump(out, f, sort_keys=True, indent=2)
        f.write("\n")
    print(json.dumps({"summary": out["summary"], "b8": out["b8"], "receipts": out["receipts"]}, sort_keys=True))
    bad = (run.receipts or b8_diff or any(v["rejected"] != v["applied"] or not v["applied"] for v in b5.values())
           or not mutant["applied"] or mutant["rejected"] != mutant["applied"]
           or not header["applied"] or header["rejected"] != header["applied"])
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    os.umask(0o077)
    main()
