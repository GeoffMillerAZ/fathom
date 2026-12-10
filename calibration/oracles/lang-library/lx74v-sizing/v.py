"""LX-74v sizing count, V1 to V5, on the frozen LX-74h pool.

Usage: python3.13 -B v.py POOL LSP COUNT --cue CUE --lsp-bin LSPBIN --out DIR [--seed N]

POOL and LSP are the frozen LX-74h pool and native receipts, COUNT is the
LX-74h count.json written from them. The K1 to K14 instrument is reused as
frozen: `count.Natives`, `count.repeat_cause` and `rules.compare` decide
which endpoints are K3's list-element repeats, and the K11 base is
recomputed and checked against COUNT before any V is read. DIR receives
v.json and v.md.

Index path. An endpoint's indexed path is its written path (the names the
reader would give it, the LSP symbol path) with the element index joined
after the label whose value holds the list: `l[0].name`, `a.b[1].n`, and
one index per level for nested lists (`m[1][0].n`). The index of a list
item is its written item position, counted by the chain rule's item
counter: items are separated by commas, written or inserted at a newline
or comment, and a comprehension is one item. An endpoint is a V1 endpoint
when its indexed path is counted once on its side, among the indexed paths
of every field on that side, imports and the package symbol (Q5's count
with the index joined).

Count equality. A list is identified on a side by the indexed path of its
own position: the written path of the field whose value holds it, with
the indexes of the lists around it. A list written in a let value, a
comprehension clause, a call argument or an interpolation has no written
path: it is not the field's value. Its element count is the number of
non-empty written items. A V1 endpoint is `equal` when, at every list
that encloses it, outermost first, the list is identified once on each
side and the element counts are equal. Otherwise the first level that
fails names the class: `unidentified` (no written path or identified
twice on either side), `absent` (no list there on the other side) or
`differs` (both present, counts differ). An endpoint outside every list
(its repeat comes from another occurrence's list) is `not in a list`.

V3. K11 recomputed on the frozen counter: Q1 to Q10 kept, Q5 relaxed for
the admitted V1 endpoints, which pair across sides by indexed path. Q4
holds for each admitted endpoint and its counterpart, an admitted V1
endpoint above counting once. The fields Q4 refused only under a
list-element repeat are then answered by name when every such repeat
above them is admitted. V3(i) admits every V1 endpoint, V3(ii) the
equal-count ones. The Q4-dropped and no-fields-under rows are bounds.
"""
import argparse
import base64
from collections import Counter, defaultdict
from dataclasses import dataclass, field as member
import difflib
import hashlib
import json
import os
from pathlib import Path
import random
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lx74h-count"))

import count  # noqa: E402
import rules  # noqa: E402
from spans import ALIAS, displayed  # noqa: E402

LIST = "list elements"
SEED = 7474
SAMPLE = 30
LARGEST = "netmeta"
# K11 recomputed: the frozen Q1 to Q10 with Q5 relaxed for the admitted V1
# endpoints, Q4 kept (a V1 list-element endpoint above counts as identified),
# and the fields Q4 then admits under the identified V1 endpoints.
LINE = "V3(ii) equal-count V1 endpoints"
RECOMPUTES = (
    ("K11 (LX-74h)", ()),
    ("V3(i) every V1 endpoint", ("all, Q4 kept", "under: all, Q4 kept")),
    (LINE, ("equal-count, Q4 kept", "under: equal-count, Q4 kept")),
    ("sensitivity: V3(ii) without lists holding a comprehension, let or ... item",
     ("static equal-count, Q4 kept", "under: static equal-count, Q4 kept")),
    ("bound: (i) Q4 dropped, no fields under", ("all",)),
    ("bound: (ii) Q4 dropped, no fields under", ("equal-count",)),
    ("bound: (i) Q4 kept, no fields under", ("all, Q4 kept",)),
    ("bound: (ii) Q4 kept, no fields under", ("equal-count, Q4 kept",)),
)
CLAUSE = {b"for", b"if", b"let", b"..."}
OFF_VALUE = {b"for", b"if", b"let"}
OFF_VALUE_WHY = "let value, clause source, call argument or interpolation"
# V3 admission sets: every V1 endpoint, the equal-count ones, and the
# equal-count ones whose enclosing lists hold no comprehension, let or `...`.
SETS = ("all", "equal-count", "static equal-count")
MODES = (*SETS, *(f"{m}, Q4 kept" for m in SETS))
UNDER = tuple(f"under: {m}, Q4 kept" for m in SETS)


@dataclass
class ListInfo:
    opener: int
    key: str | None
    streams: list
    dynamic: bool
    why: str = "no written path"

    @property
    def count(self):
        return len(self.streams)


@dataclass
class Endpoint:
    side: str
    name: str
    indexed: str | None
    unique: bool
    why: str
    occ: object
    openers: tuple
    count: str | None = None
    detail: str = ""
    levels: list = member(default_factory=list)


@dataclass
class Unequal:
    key: str
    before: int
    after: int
    streams_before: list
    streams_after: list


@dataclass
class Revision:
    endpoints: list
    admitted: dict
    unequal: list
    dynamic: int = 0
    refused: dict = member(default_factory=dict)


class View:
    """The index-path facts of one side."""

    def __init__(self, side):
        self.side = side
        self.lists = {}
        self.by_key = defaultdict(list)
        self.indexed = {}
        self.counts = Counter()
        if not side.populated or side.analysis is None:
            return
        an = side.analysis
        tokens = side.tokens
        for i, t in enumerate(tokens):
            if t.kind != "punct" or t.text != b"[" or i not in an.closer:
                continue
            frame = an.raw[i + 1][-1]
            if frame.kind != "list":
                continue
            self.lists[i] = None
        holders = _holders(side, sorted(self.lists))
        for i in sorted(self.lists):
            frame = an.raw[i + 1][-1]
            chain = (*an.raw[i], frame)
            depth = frame.labels
            if depth == 0:
                segs = []
            else:
                o = next((o for o in reversed(holders[i]) if len(o.path) == depth), None)
                segs = None if o is None else _segments(o.path)
            why = "no written path"
            if segs is not None and _off_value(side, chain, i):
                segs, why = None, OFF_VALUE_WHY
            key = None if segs is None else render(segs, _indices(chain))
            streams, dynamic = _items(side, i)
            info = ListInfo(i, key, streams, dynamic, why)
            self.lists[i] = info
            if key is not None:
                self.by_key[key].append(info)
        for o in side.occ:
            frames = an.frames(o.label_at)
            indices = _indices(frames)
            openers = tuple(frames[q + 1].item[1] for q in range(len(frames) - 1) if frames[q].kind == "list")
            name = indexed_name(_segments(o.path), indices)
            self.indexed[id(o)] = (name, openers)
            self.counts[name if name is not None else o.pname] += 1
        for imp in side.imports:
            self.counts[rules.userinfo(imp)] += 1
        if side.package and side.package != "_":
            self.counts[rules.userinfo("package/" + side.package)] += 1


def indexed_name(segs, indices):
    """The written path with each list's index joined after its label, or
    None when a list sits below the field's own written path."""
    if any(d > len(segs) - 1 for d, _ in indices):
        return None
    return render(segs, indices)


def _off_value(side, chain, i):
    """Whether the list at opener i, in the field whose value it is written
    under, sits in a let value, a comprehension clause, a call argument or an
    interpolation rather than in the field's value."""
    an, tokens = side.analysis, side.tokens
    depth = chain[-1].labels
    for q, frame in enumerate(chain):
        if frame.labels != depth:
            continue
        if frame.kind in ("call", "interp"):
            return True
        if frame.kind == "list":
            opener = chain[q + 1].item[1] if q + 1 < len(chain) else i
            prefix = an.prefix[opener]
            if prefix and tokens[prefix[0]].text in OFF_VALUE and tokens[prefix[0]].kind == "ident":
                return True
    return False


def _segments(path):
    return [displayed(ALIAS.sub("", n)) for n in path]


def _indices(chain):
    """(labels, item index) of each list in the chain, outermost first."""
    return [(chain[q].labels, chain[q + 1].item[2]) for q in range(len(chain) - 1) if chain[q].kind == "list"]


def render(segs, indices):
    at = defaultdict(list)
    for d, i in indices:
        at[d].append(i)
    out = "".join(f"[{i}]" for i in at[0])
    for j, s in enumerate(segs):
        out += ("." if out else "") + s + "".join(f"[{i}]" for i in at[j + 1])
    return rules.userinfo(out)


def _holders(side, openers):
    """For each list opener, the field occurrences whose span holds it, outermost first."""
    tokens = side.tokens
    occ = sorted(side.occ, key=lambda o: (o.start, -o.end))
    out = {}
    stack = []
    k = 0
    for i in openers:
        at = tokens[i].start
        while k < len(occ) and occ[k].start <= at:
            while stack and stack[-1].end <= occ[k].start:
                stack.pop()
            stack.append(occ[k])
            k += 1
        while stack and stack[-1].end <= at:
            stack.pop()
        out[i] = [o for o in stack if o.start <= at < o.end]
    return out


def _items(side, i):
    """The token streams of a list's non-empty written items, and whether one
    is a comprehension, a let clause or `...`."""
    an = side.analysis
    tokens = side.tokens
    close = an.closer[i]
    level = an.level[i + 1]
    mine = [j for j in range(i + 1, close + 1) if an.level[j] is level]
    seps = [j for n, j in enumerate(mine[:-1])
            if tokens[j].kind == "punct" and tokens[j].text == b"," and an.prefix[mine[n + 1]] == ()]
    bounds = [i, *seps, close]
    streams, dynamic = [], False
    for lo, hi in zip(bounds, bounds[1:]):
        idx = [k for k in range(lo + 1, hi)]
        if not idx:
            continue
        first = next((tokens[k] for k in idx if not tokens[k].inserted), None)
        if first is None:
            continue
        if first.text in CLAUSE:
            dynamic = True
        streams.append(tuple((tokens[k].kind, tokens[k].text) for k in rules.normalized_idx(tokens, idx)))
    return streams, dynamic


_VIEWS = {}


def view(side):
    key = id(side)
    if key not in _VIEWS:
        _VIEWS[key] = (side, View(side))
    return _VIEWS[key][1]


def repeat_causes(before, after, result):
    """K3's cause of every repeated name, as count.py reads it."""
    out = {}
    for name in sorted(result["repeat_names"]):
        cb, ca = result["repeat_names"][name]
        side = before if cb >= 2 else after
        occs = [o for o in side.occ if o.pname == name]
        out[name] = count.repeat_cause(side, occs) if len(occs) >= 2 else "other"
    return out


def list_endpoints(before, after, result, causes=None):
    """K3's list-element endpoints of one revision, as count.py counts them."""
    out = []
    sides = (before, after)
    causes = repeat_causes(before, after, result) if causes is None else causes
    for name in sorted(result["repeat_names"]):
        if causes[name] != LIST:
            continue
        for n, s in enumerate(sides):
            for o in s.occ:
                if o.pname == name:
                    out.append((("before", "after")[n], s, o))
    return out


def _level(mine, other, opener):
    """The class of one enclosing list, and why when it is unidentified."""
    info = mine.lists[opener]
    if info.key is None:
        return "unidentified", info.why, info, None
    if len(mine.by_key[info.key]) != 1:
        return "unidentified", "written twice on its side", info, None
    there = other.by_key.get(info.key, [])
    if not there:
        return "absent", "", info, None
    if len(there) > 1:
        return "unidentified", "written twice on the other side", info, None
    return ("equal" if info.count == there[0].count else "differs"), "", info, there[0]


def revision(before, after, result=None):
    if result is None:
        result = rules.compare(before, after)
    views = {"before": view(before), "after": view(after)}
    other = {"before": views["after"], "after": views["before"]}
    causes = repeat_causes(before, after, result)
    endpoints = []
    for side_name, s, o in list_endpoints(before, after, result, causes):
        mine = views[side_name]
        name, openers = mine.indexed[id(o)]
        if name is None:
            why = "not placed"
        elif mine.counts[name] == 1:
            why = "unique"
        elif not openers:
            why = "no enclosing list"
        else:
            why = "index path written twice"
        e = Endpoint(side_name, o.pname, name, why == "unique", why, o, openers)
        if e.unique:
            if not openers:
                e.count = "not in a list"
            else:
                e.count = "equal"
                for opener in openers:
                    cls, detail, info, there = _level(mine, other[side_name], opener)
                    e.levels.append((cls, info, there))
                    if cls != "equal" and e.count == "equal":
                        e.count = cls
                        e.detail = detail
        endpoints.append(e)
    admitted = {m: {"equal": 0, "changed": 0, "added": 0, "removed": 0} for m in (*MODES, *UNDER)}
    refused = {m: Counter() for m in SETS}
    v1 = {"before": {}, "after": {}}
    for e in endpoints:
        if e.unique:
            v1[e.side][e.indexed] = e
    static = {id(e) for e in endpoints if e.count == "equal" and not _dynamic(e)}
    in_set = {"all": lambda e: True, "equal-count": lambda e: e.count == "equal",
              "static equal-count": lambda e: id(e) in static}
    keeps = {m: Q4Kept(before, after, result, causes, {id(e.occ) for e in endpoints if e.unique and in_set[m](e)})
             for m in SETS}
    for p in sorted(set(v1["before"]) | set(v1["after"])):
        x, y = v1["before"].get(p), v1["after"].get(p)
        present = [e for e in (x, y) if e is not None]
        if x is None and views["before"].counts[p] or y is None and views["after"].counts[p]:
            continue
        if x is not None and y is not None:
            kind = "equal" if x.occ.sig == y.occ.sig and x.occ.body == y.occ.body else "changed"
        else:
            kind = "removed" if x is not None else "added"
        for m in SETS:
            if not all(in_set[m](e) for e in present):
                continue
            admitted[m][kind] += 1
            failing = [e for e in present if not keeps[m].passes(e)]
            if failing:
                refused[m][keeps[m].reason(failing[0].side, failing[0].occ)] += len(present)
            else:
                admitted[f"{m}, Q4 kept"][kind] += 1
    # fields Q4 refused only under a list-element repeat, answered by name
    # once the V1 endpoint above them is identified
    by_name = ({}, {})
    for n, s in enumerate((before, after)):
        for o in s.occ:
            by_name[n].setdefault(o.pname, []).append(o)
    for name, fb, fa in result["refused"]:
        ob, oa = by_name[0].get(name, []), by_name[1].get(name, [])
        if ob and oa:
            x, y = ob[0], oa[0]
            kind = "equal" if x.sig == y.sig and x.body == y.body else "changed"
            present = (("before", x), ("after", y))
        elif ob:
            if keeps["all"].counts["after"][name]:
                continue
            kind, present = "removed", (("before", ob[0]),)
        else:
            if keeps["all"].counts["before"][name]:
                continue
            kind, present = "added", (("after", oa[0]),)
        for m, keep in keeps.items():
            admitted[f"under: {m}, Q4 kept"][kind] += all(keep.ok(side, o) for side, o in present)
    unequal = {}
    for e in endpoints:
        if e.count != "differs":
            continue
        for cls, info, there in e.levels:
            if cls != "differs":
                continue
            b, a = (info, there) if e.side == "before" else (there, info)
            unequal[info.key] = Unequal(info.key, b.count, a.count, b.streams, a.streams)
    dynamic = sum(1 for e in endpoints if e.count == "equal" and _dynamic(e))
    return Revision(endpoints, admitted, [unequal[k] for k in sorted(unequal)], dynamic,
                    {m: dict(c) for m, c in refused.items()})


def _dynamic(e):
    """Whether a list around the endpoint holds a comprehension, let or `...` item on either side."""
    return any(info.dynamic or (there is not None and there.dynamic) for _, info, there in e.levels)


class Q4Kept:
    """Q4 as frozen, except that a field above the endpoint that is itself a
    V1 list-element endpoint counts as identified rather than repeated."""

    def __init__(self, before, after, result, causes, v1_ids):
        self.sides = {"before": before, "after": after}
        self.counts = {"before": before.counts() if before.populated else Counter(),
                       "after": after.counts() if after.populated else Counter()}
        self.plain = all(s.plain for s in (before, after) if s.populated)
        self.causes = causes
        self.v1 = v1_ids
        self.memo = {}

    def passes(self, e):
        return self._ok(e.side, e.occ)

    def ok(self, side, o):
        return self._ok(side, o)

    def _ok(self, side, o):
        key = id(o)
        if key not in self.memo:
            self.memo[key] = False
            self.memo[key] = self._check(side, o)
        return self.memo[key]

    def reason(self, side, o):
        """The first Q4 condition the endpoint fails, followed up the parents."""
        p = o.parent
        if p is None:
            if "." in o.pname:
                return "dotted name at the top"
            if not self.plain:
                return "file level not plain (Q10)"
        else:
            prefix = p.pname + "."
            if not o.pname.startswith(prefix) or "." in o.pname[len(prefix):]:
                return "path not one label under its parent"
            if self.counts[side][p.pname] >= 2:
                if self.causes.get(p.pname) != LIST:
                    return f"parent repeated: {self.causes.get(p.pname)}"
                if id(p) not in self.v1:
                    return "parent a list-element repeat outside the set"
            if not self._ok(side, p):
                return self.reason(side, p)
        return "label not attested"

    def _check(self, side, o):
        p = o.parent
        if p is None:
            if "." in o.pname or not self.plain:
                return False
            segment = o.pname
        else:
            prefix = p.pname + "."
            if not o.pname.startswith(prefix) or "." in o.pname[len(prefix):]:
                return False
            segment = o.pname[len(prefix):]
            if self.counts[side][p.pname] >= 2:
                if self.causes.get(p.pname) != LIST or id(p) not in self.v1:
                    return False
            if not self._ok(side, p):
                return False
        return rules.label_attested(self.sides[side].raw[o.start:o.end], segment)


def answered(adm):
    """(with equal pairs, without equal pairs) endpoints the admitted entries answer."""
    without = 2 * adm["changed"] + adm["added"] + adm["removed"]
    return without + 2 * adm["equal"], without


def align(before, after):
    """Index pairing against a deterministic alignment of element streams."""
    m = difflib.SequenceMatcher(None, before, after, autojunk=False)
    blocks = [(i1, i2, j1) for tag, i1, i2, j1, j2 in m.get_opcodes() if tag == "equal"]
    shifted = sum(i2 - i1 for i1, i2, j1 in blocks if i1 != j1)
    changed = sum(1 for i in range(min(len(before), len(after))) if before[i] != after[i])
    if shifted:
        cls = "shift"
    elif not blocks:
        cls = "no element kept equal"
    else:
        cls = "index pairing names it"
    return {"class": cls, "shifted": shifted, "index changed": changed}


# --- V5 ---------------------------------------------------------------------
V5_FIXTURES = {
    "f1.cue": 'package p\n\nl: [{name: "a", port: 1}, {name: "b", port: 2}]\nm: [[{n: 1}], [{n: 2}, {n: 3}]]\n'
              "x: l[1].name\ny: m[1][1].n\n",
    "f2.cue": 'package p\n\nl: [{name: "a"}, {name: "b"}]\nl: [_, {name: "c"}]\n'
              "m: [[{n: 1}], [{n: 2}, {n: 3}]]\nm: [_, [_, {n: 4}]]\n",
}


def _pos(text, needle, nth, plus=0):
    at = -1
    for _ in range(nth + 1):
        at = text.index(needle, at + 1)
    at += plus
    line = text.count("\n", 0, at)
    return {"line": line, "character": at - (text.rfind("\n", 0, at) + 1)}


class _LSP:
    def __init__(self, cue, root, env):
        self.p = subprocess.Popen([cue, "lsp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                  stderr=subprocess.DEVNULL, cwd=root, env=env)
        self.n = 0

    def _send(self, msg):
        b = json.dumps(msg).encode()
        self.p.stdin.write(b"Content-Length: %d\r\n\r\n" % len(b) + b)
        self.p.stdin.flush()

    def _read(self):
        head = {}
        while True:
            line = self.p.stdout.readline()
            if not line:
                raise SystemExit("cue lsp closed its output")
            line = line.decode().strip()
            if not line:
                break
            k, val = line.split(":", 1)
            head[k.lower()] = val.strip()
        return json.loads(self.p.stdout.read(int(head["content-length"])))

    def notify(self, method, params):
        self._send({"jsonrpc": "2.0", "method": method, "params": params})

    def request(self, method, params):
        self.n += 1
        self._send({"jsonrpc": "2.0", "id": self.n, "method": method, "params": params})
        while True:
            msg = self._read()
            if "method" in msg:
                if "id" in msg:
                    self._send({"jsonrpc": "2.0", "id": msg["id"], "result": None})
                continue
            if msg.get("id") == self.n:
                return msg.get("result", msg.get("error"))

    def close(self):
        self.request("shutdown", None)
        self.notify("exit", None)
        self.p.wait(timeout=30)


def v5(cue, lsp_bin, work):
    """What the pinned tooling gives as the path of a field inside a list element."""
    work.mkdir(parents=True)
    root = (work / "fixtures").resolve()
    root.mkdir()
    for name, text in V5_FIXTURES.items():
        (root / name).write_text(text)
    env = {**os.environ, "CUE_REGISTRY": "none", "CUE_CACHE_DIR": str(work / "cache")}
    uri = root.as_uri()

    def clean(s):
        return s.replace(uri, "file:///FIXTURES").replace(str(root), "FIXTURES")

    out = {"fixtures": V5_FIXTURES, "cli": [], "lsp": [], "native receipts": {}}
    for argv in (["export", "--out", "json", "f1.cue"], ["export", "-e", "l[1].name", "f1.cue"],
                 ["export", "-e", "m[1][1].n", "f1.cue"], ["def", "f1.cue"], ["eval", "f1.cue"],
                 ["export", "--out", "json", "f2.cue"], ["vet", "-c", "f2.cue"]):
        got = subprocess.run([cue, *argv], cwd=root, env=env, capture_output=True, text=True, timeout=60)
        out["cli"].append({"command": "cue " + " ".join(argv), "exit": got.returncode,
                           "stdout": clean(got.stdout), "stderr": clean(got.stderr)})
    native = subprocess.run([lsp_bin, "-cue", cue, "-root", str(root)], cwd=root, env=env, text=True,
                            input="".join(json.dumps({"id": n, "path": n}) + "\n" for n in V5_FIXTURES),
                            capture_output=True, timeout=120, check=True)
    for line in native.stdout.splitlines():
        row = json.loads(clean(line))
        out["native receipts"][row["id"]] = row
    lsp = _LSP(cue, root, env)
    lsp.request("initialize", {"processId": None, "rootUri": uri, "workspaceFolders": [{"uri": uri, "name": "fixtures"}],
                               "capabilities": {"textDocument": {"documentSymbol": {"hierarchicalDocumentSymbolSupport": True},
                                                                 "hover": {"contentFormat": ["plaintext"]}}}})
    lsp.notify("initialized", {})
    text = V5_FIXTURES["f1.cue"]
    furi = (root / "f1.cue").as_uri()
    lsp.notify("textDocument/didOpen", {"textDocument": {"uri": furi, "languageId": "cue", "version": 1, "text": text}})
    doc = {"textDocument": {"uri": furi}}
    asks = [("textDocument/documentSymbol", "f1.cue", None, doc),
            ("textDocument/hover", "f1.cue", "second `name` label (l element 1)", {**doc, "position": _pos(text, "name", 1)}),
            ("textDocument/hover", "f1.cue", "`n` label in m[1][1]", {**doc, "position": _pos(text, "n:", 2)}),
            ("textDocument/hover", "f1.cue", "`name` in `x: l[1].name`", {**doc, "position": _pos(text, "l[1].name", 0, 5)}),
            ("textDocument/definition", "f1.cue", "`name` in `x: l[1].name`", {**doc, "position": _pos(text, "l[1].name", 0, 5)}),
            ("textDocument/definition", "f1.cue", "`n` in `y: m[1][1].n`", {**doc, "position": _pos(text, "m[1][1].n", 0, 8)}),
            ("textDocument/references", "f1.cue", "second `name` label (l element 1)",
             {**doc, "position": _pos(text, "name", 1), "context": {"includeDeclaration": True}})]
    for method, fname, what, params in asks:
        res = lsp.request(method, params)
        out["lsp"].append({"method": method, "file": fname, "at": what,
                           "position": params.get("position"), "result": json.loads(clean(json.dumps(res)))})
    lsp.close()
    return out


# --- the count ----------------------------------------------------------------
class Table:
    def __init__(self):
        self.c = defaultdict(Counter)

    def add(self, subject, key, n=1):
        self.c[subject][key] += n

    def table(self, subjects):
        out = {s: count.counter(self.c[s]) for s in subjects}
        for col, drop in (("pooled", set()), (f"pooled without {LARGEST}", {LARGEST}),
                          ("pooled without kubevela", count.KUBEVELA)):
            pooled = Counter()
            for s in subjects:
                if s not in drop:
                    pooled.update(self.c[s])
            out[col] = count.counter(pooled)
        return out


def columns(subjects):
    return [*subjects, "pooled", f"pooled without {LARGEST}", "pooled without kubevela"]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("pool")
    ap.add_argument("lsp")
    ap.add_argument("count")
    ap.add_argument("--cue", required=True)
    ap.add_argument("--lsp-bin", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--seed", type=int, default=SEED)
    args = ap.parse_args()
    if count.sha(Path(args.cue).read_bytes()) != count.CUE_SHA:
        raise SystemExit("unbound CUE runtime")
    if count.sha(Path(args.lsp_bin).read_bytes()) != count.native_preflight.LSP_SHA:
        raise SystemExit("unbound language server")
    frozen = json.loads(Path(args.count).read_text())
    meta, revisions = None, []
    for row in count.rows(args.pool):
        if row.get("meta"):
            meta = row["meta"]
        else:
            revisions.append(row)
    lsp = {}
    for row in count.rows(args.lsp):
        lsp[row["id"]] = row
    natives = count.Natives(lsp, args.cue)
    subjects = [s["name"] for s in meta["subjects"]]

    base, v1, v2, v3, v3q4, v4p = Table(), Table(), Table(), Table(), Table(), Table()
    population, unequal_by_rev, revs_by_id = [], {}, {}
    for rev in revisions:
        subject = rev["subject"]
        raws = (base64.b64decode(rev["before"]["src"]), base64.b64decode(rev["after"]["src"]))
        path = rev["path"]
        dialects = tuple(rules.native_dialect(path, r, rev[side]["roots"]) if r else None
                         for r, side in zip(raws, ("before", "after")))
        if any(d not in (None, "cue") for d in dialects):
            continue
        before, after = (natives.side(path, r) for r in raws)
        populated = [s for s in (before, after) if s.populated]
        base.add(subject, "native field endpoints", sum(s.offered for s in populated))
        usable = all(s.status == "eligible" for s in populated) and populated
        if not usable:
            continue
        result = rules.compare(before, after)
        if result.get("owner"):
            continue
        base.add(subject, "answered with equal pairs", len(result["answered_eq"]))
        base.add(subject, "answered without equal pairs", len(result["answered"]))
        r = revision(before, after, result)
        for e in r.endpoints:
            base.add(subject, "list elements: fields taken out directly")
            v1.add(subject, "list-element endpoints (K3, taken out directly)")
            v1.add(subject, f"{e.side}: list-element endpoints")
            if e.unique:
                v1.add(subject, "V1: indexed path unique on its side")
                v1.add(subject, f"{e.side}: V1")
                v2.add(subject, f"V2: {e.count}")
                if e.detail:
                    v2.add(subject, f"V2: {e.count}: {e.detail}")
            else:
                v1.add(subject, f"not V1: {e.why}")
        v2.add(subject, "V2 equal: an enclosing list holds a comprehension, let or ... item", r.dynamic)
        for mode in (*MODES, *UNDER):
            adm = r.admitted[mode]
            for kind in ("equal", "changed", "added", "removed"):
                v3.add(subject, f"{mode}: {kind} entries", adm[kind])
            w, wo = answered(adm)
            v3.add(subject, f"{mode}: admitted endpoints with equal pairs", w)
            v3.add(subject, f"{mode}: admitted endpoints without equal pairs", wo)
        for m, causes in r.refused.items():
            for cause, n in causes.items():
                v3q4.add(subject, f"{m}: {cause}", n)
        if r.unequal:
            population.append(rev["id"])
            unequal_by_rev[rev["id"]] = r.unequal
            revs_by_id[rev["id"]] = rev
            classes = [align(u.streams_before, u.streams_after)["class"] for u in r.unequal]
            v4p.add(subject, "unequal-count revisions")
            v4p.add(subject, "unequal-count lists", len(classes))
            for c in classes:
                v4p.add(subject, f"lists: {c}")
            v4p.add(subject, f"revisions: {_rev_class(classes)}")

    # the frozen K figures must come back unchanged
    bt = base.table(subjects)
    for s in subjects:
        want = {"native field endpoints": frozen["K11"][s].get("native field endpoints", 0),
                "answered with equal pairs": frozen["K11"][s].get("answered with equal pairs", 0),
                "answered without equal pairs": frozen["K11"][s].get("answered without equal pairs", 0),
                "list elements: fields taken out directly": frozen["K3"][s].get("list elements: fields taken out directly", 0)}
        got = {k: bt[s].get(k, 0) for k in want}
        if got != want:
            raise SystemExit(f"{s}: recomputed K figures {got} differ from the frozen count {want}")

    cols = columns(subjects)
    v3t = v3.table(subjects)
    def answered_at(c, label, modes):
        return bt[c].get(f"answered {label}", 0) + sum(
            v3t[c].get(f"{m}: admitted endpoints {label}", 0) for m in modes)

    shares, answered_n = {}, {}
    for c in cols:
        d = bt[c].get("native field endpoints", 0)
        row, nrow = {}, {}
        for label in ("with equal pairs", "without equal pairs"):
            for title, modes in RECOMPUTES:
                n = answered_at(c, label, modes)
                row[f"{title}, {label}"] = count.pct(n, d) or 0.0
                nrow[f"{title}, {label}"] = n
        shares[c], answered_n[c] = row, nrow

    rng = random.Random(args.seed)
    sample = sorted(rng.sample(sorted(population), min(SAMPLE, len(population))))
    rows4, tally4 = [], Counter()
    for rid in sample:
        rev = revs_by_id[rid]
        lists = []
        for u in unequal_by_rev[rid]:
            a = align(u.streams_before, u.streams_after)
            lists.append({"list": u.key, "before": u.before, "after": u.after, **a})
        cls = _rev_class([x["class"] for x in lists])
        tally4[f"revisions: {cls}"] += 1
        tally4["lists"] += len(lists)
        for x in lists:
            tally4[f"lists: {x['class']}"] += 1
        rows4.append({"id": rid, "subject": rev["subject"], "at": f"{rev['commit'][:12]}:{rev['path']}",
                      "class": cls, "lists": lists})

    work = Path(args.out) / ".v5"
    fx = v5(args.cue, args.lsp_bin, work)

    den = bt["pooled"]["native field endpoints"]
    line = {title: answered_at("pooled", "with equal pairs", modes) for title, modes in RECOMPUTES}
    pooled = shares["pooled"][f"{LINE}, with equal pairs"]
    go = 2 * line[LINE] >= den
    out = {
        "receipts": {"pool_sha256": count.sha(Path(args.pool).read_bytes()),
                     "lsp_sha256": count.sha(Path(args.lsp).read_bytes()),
                     "count_sha256": count.sha(Path(args.count).read_bytes()),
                     "cue_sha256": count.CUE_SHA, "lsp_binary_sha256": count.native_preflight.LSP_SHA},
        "K base (recomputed, equal to the frozen count)": bt,
        "V1": v1.table(subjects), "V2": v2.table(subjects), "V3": v3t, "V3 share": shares,
        "V3 answered": answered_n,
        "V3 Q4 refusals (endpoints the Q4-dropped bound admits and the recompute refuses, by first failing condition)":
            v3q4.table(subjects),
        "V4": {"seed": args.seed, "population (revisions)": len(population), "sample": rows4,
               "sample tally": count.counter(tally4), "population": v4p.table(subjects)},
        "V5": fx,
        "go_or_stop": {f"{LINE}, with equal pairs, full pool (percent)": pooled, "line (percent)": 50.0,
                       "the line reads": LINE,
                       "answered with equal pairs over the full pool": {
                           k: {"answered": n, "endpoints": den, "at or over half": 2 * n >= den}
                           for k, n in line.items()},
                       "reading": f"LX-74v sizing: {'GO' if go else 'STOP'}"},
    }
    dest = Path(args.out)
    (dest / "v.json").write_text(json.dumps(out, indent=1, sort_keys=True, ensure_ascii=False) + "\n")
    (dest / "v.md").write_text(render_md(out, subjects))
    print(json.dumps(out["go_or_stop"], sort_keys=True))
    print(out["go_or_stop"]["reading"])


def _rev_class(classes):
    kinds = set(classes)
    return kinds.pop() if len(kinds) == 1 else "mixed"


def render_md(out, subjects):
    cols = columns(subjects)
    lines = [out["go_or_stop"]["reading"], ""]
    for key in ("K base (recomputed, equal to the frozen count)", "V1", "V2", "V3", "V3 share", "V3 answered",
                "V3 Q4 refusals (endpoints the Q4-dropped bound admits and the recompute refuses, by first failing condition)"):
        table = out[key]
        measures = sorted({m for c in cols for m in table.get(c, {})})
        lines.append(f"### {key}\n")
        lines.append("| Measure | " + " | ".join(cols) + " |")
        lines.append("| --- | " + " | ".join("---:" for _ in cols) + " |")
        for m in measures:
            lines.append(f"| {m} | " + " | ".join(count._cell(table.get(c, {}).get(m, 0)) for c in cols) + " |")
        lines.append("")
    v4 = out["V4"]
    lines.append(f"### V4 (seed {v4['seed']}, {v4['population (revisions)']} unequal-count revisions)\n")
    measures = sorted({m for c in cols for m in v4["population"].get(c, {})})
    lines.append("| Measure | " + " | ".join(cols) + " |")
    lines.append("| --- | " + " | ".join("---:" for _ in cols) + " |")
    for m in measures:
        lines.append(f"| {m} | " + " | ".join(count._cell(v4["population"].get(c, {}).get(m, 0)) for c in cols) + " |")
    lines.append("")
    for k, n in v4["sample tally"].items():
        lines.append(f"- sample {k}: {n}")
    lines.append("")
    lines.append("| Revision | Subject | Class | Lists (before -> after: class, shifted, index changed) |")
    lines.append("| --- | --- | --- | --- |")
    for r in v4["sample"]:
        ls = "; ".join(f"`{x['list']}` {x['before']} -> {x['after']}: {x['class']}, {x['shifted']}, {x['index changed']}"
                       for x in r["lists"])
        lines.append(f"| `{r['at']}` | {r['subject']} | {r['class']} | {ls} |")
    lines.append("")
    return "\n".join(lines)


if __name__ == "__main__":
    main()
