"""LX-74v counts V-W0 to V-W6 on the frozen LX-74h pool (LX-NOTE-74v
version 3, ruling F152-R7). Test-only, native only, no product delta.

Usage: python3.13 -B w.py POOL LSP COUNT V --cue CUE --out DIR

POOL and LSP are the frozen LX-74h pool and native receipts, COUNT the
LX-74h count.json and V the LX-74v sizing v.json written from them. DIR
receives w.json and w.md. The native side is the LX-74b and LX-74h one:
language server names and starts, the independent lexer's tokens and the
chain rule (`chain.py`). The step facts (`depth`, `index`, `items`,
`dynamic`, `placed`) and the rules V-Q1 to V-Q5 are restated here from
the note and from "Native rules" in the reading `lx-74v-wcount.md`. No
product reader is imported.

One engine reads a revision under a configuration of switches. With
every switch off it applies the sizing's P4 to P10 as `v.py` writes them
(its index paths, holders, off-value rule, repeat cause and Q4 kept),
taking `items` and `dynamic` (without `try`) from the restated step
facts and `index` from the separator counter. That is control V-W0: it
must give the frozen v.json figures exactly, or nothing else is counted.
Switching the note's rules on one at a time, in the order of SWITCHES,
moves the answered set from 201,652 to V-W1 and attributes the
difference by cause.
"""
import argparse
import base64
from bisect import bisect_right
from collections import Counter, defaultdict
from dataclasses import dataclass, replace
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lx74h-count"))
sys.path.insert(0, str(HERE.parent / "lx74v-sizing"))

import count  # noqa: E402
import rules  # noqa: E402
import v  # noqa: E402
from chain import analyze  # noqa: E402
from lexer import OPEN, scan  # noqa: E402
import native_preflight  # noqa: E402
from spans import static_label  # noqa: E402

LIST = v.LIST
LARGEST = v.LARGEST
LINE = 200933
# Two places where the note's text disagrees with itself or with the walk
# it names (F152-R8). The count applies the reading's choice and neither
# moves V-W1, but each fixes a V-B1 fact the build must match, so both are
# escalated with the reading.
NOTE_ESCALATIONS = (
    {"rule": "V-D2 depth (I4)",
     "question": "the note defines depth as a label count, 'the one the walk keeps', and its examples give "
                 "`l: [..]` depth 1 (`1:0`). The walk keeps one more: cueextract.go:191 starts the file level "
                 "at 1. Which does list_path carry?",
     "counted as": "the label count (`l: [..]` is depth 1)", "moves V-W1": False},
    {"rule": "V-D2 placed (I7)",
     "question": "'true only when (a) and (b)' does not refuse a list whose holder has a static label under a "
                 "pattern or dynamic label above it, while 'False otherwise: ... a list under a pattern or "
                 "dynamic label' does. Is `[string]: {l: [..]}` placed?",
     "counted as": "placed: only a list held by such a label (A3) is refused",
     "moves V-W1": False},
)
NOT_KEYWORD = {b":", b"?", b"!"}
DYNAMIC = {b"for", b"if", b"let", b"try"}
DYNAMIC_LEGACY = {b"for", b"if", b"let"}
CLAUSE_HEAD = {b"for", b"if", b"try", b"let"}
# The constructs of the V-Q1(c) attribution: the four the note names first,
# then every other unplaced cause by construct.
CATEGORIES = ("directly nested lists", "aliases", "parentheses", "struct comprehensions",
              "operands of an operator", "embeddings and the file level", "comprehension clauses and let values",
              "calls", "index, slice or selector operands", "labels that are not static", "interpolations",
              "index brackets (I8)")


def keyword(tokens, k, words):
    """Whether token k is one of words used as a keyword, not as a label."""
    t = tokens[k]
    return (t.kind == "ident" and t.text in words
            and not (k + 1 < len(tokens) and tokens[k + 1].text in NOT_KEYWORD))


# --- step facts -------------------------------------------------------------
@dataclass
class ListFact:
    opener: int
    closer: int
    depth: int
    items: int
    index: dict
    dynamic: bool
    dynamic_legacy: bool
    empty_inside: bool
    nested: bool
    in_index: bool
    above: tuple
    above_sep: tuple
    placed: bool = False
    cause: str = ""
    category: str = ""
    label: int | None = None
    holder: object = None
    fields: bool = False


class Facts:
    """The step facts of one side: every list literal and every occurrence's steps."""

    def __init__(self, raw, tokens=None, occ=(), an=None):
        self.an = an if an is not None else analyze(raw, tokens if tokens is not None else scan(raw))
        self.tokens = self.an.tokens
        an = self.an
        self.at = defaultdict(list)
        for j in range(len(self.tokens)):
            self.at[id(an.level[j])].append(j)
        self.lists = {}
        for i, t in enumerate(self.tokens):
            if t.kind == "punct" and t.text == b"[" and i in an.closer and an.raw[i + 1][-1].kind == "list":
                self.lists[i] = self._list(i)
        for i in sorted(self.lists):
            self._placed(self.lists[i])
        self.steps = {}
        self.label_count = {}
        for o in occ:
            li = an._index(o.label_at)
            ch = an.raw[li]
            steps = []
            for q, fr in enumerate(ch):
                if fr.kind != "list":
                    continue
                nxt = ch[q + 1]
                op = nxt.item[1]
                lf = self.lists[op]
                if an.raw[op + 1][-1] is not fr:
                    raise ValueError(f"step opener mismatch at byte {o.label_at}")
                lf.fields = True
                steps.append((fr.labels, lf.index[nxt.item[2]], nxt.item[2], op))
            self.steps[id(o)] = tuple(steps)
            self.label_count[id(o)] = ((ch[-1].labels if ch else 0)
                                       + sum(self.tokens[k].text == b":" for k in an.prefix[li]) + 1)
        if occ:
            holders = v._holders(_HolderSide(self.tokens, occ), sorted(self.lists))
            for i, lf in self.lists.items():
                lf.holder = next((o for o in reversed(holders[i]) if self.label_count[id(o)] == lf.depth), None)

    def separating(self, j):
        t = self.tokens[j]
        if t.kind != "punct" or t.text != b",":
            return False
        lst = self.at[id(self.an.level[j])]
        n = bisect_right(lst, j)
        return n >= len(lst) or self.an.prefix[lst[n]] == ()

    def _list(self, i):
        an, tokens = self.an, self.tokens
        close = an.closer[i]
        inner = an.level[i + 1]
        items, cur = [], []
        for j in self.at[id(inner)]:
            if j <= i or j >= close:
                continue
            if self.separating(j):
                items.append(cur)
                cur = []
            else:
                cur.append(j)
        items.append(cur)
        index, n, dynamic, legacy, empty_inside, seen_empty = {}, 0, False, False, False, False
        for s, toks in enumerate(items):
            written = [j for j in toks if not tokens[j].inserted]
            if not written:
                seen_empty = True
                continue
            if seen_empty:
                empty_inside = True
            index[s] = n
            n += 1
            first = written[0]
            if tokens[first].text == b"..." and tokens[first].kind == "punct" or keyword(tokens, first, DYNAMIC):
                dynamic = True
            if tokens[first].text == b"..." and tokens[first].kind == "punct" or keyword(tokens, first, DYNAMIC_LEGACY):
                legacy = True
        ch = (*an.raw[i], an.raw[i + 1][-1])
        above = tuple((ch[q].labels, ch[q + 1].item[2], ch[q + 1].item[1])
                      for q in range(len(ch) - 1) if ch[q].kind == "list")
        frame = an.raw[i + 1][-1]
        parent = an.raw[i][-1] if an.raw[i] else None
        return ListFact(
            opener=i, closer=close, depth=frame.labels, items=n, index=index, dynamic=dynamic,
            dynamic_legacy=legacy, empty_inside=empty_inside,
            nested=parent is not None and parent.kind == "list" and an.level[i].opener == b"[",
            in_index=any(fr.kind == "index" for fr in an.raw[i]),
            above=tuple((d, None, op) for d, s, op in above), above_sep=tuple((d, s, op) for d, s, op in above))

    def suffix(self, i):
        """Tokens after the list's closer in its item, at the opener's level."""
        an = self.an
        close = an.closer[i]
        parent = an.level[i]
        lst = self.at[id(parent)]
        pclose = an.closer.get(parent.item[1]) if parent.opener in (b"{", b"[", b"(") else None
        out = []
        for j in lst[bisect_right(lst, close):]:
            if j == pclose or self.separating(j):
                break
            out.append(j)
        return out

    def _placed(self, lf):
        """V-D2 `placed`, conditions A1 to A4, B1 to B3 and C1 to C6 of the reading."""
        an, tokens = self.an, self.tokens
        i = lf.opener
        # the index of each enclosing list is fixed once its list facts exist
        lf.above = tuple((d, self.lists[op].index.get(s), op) for (d, _, op), (_, s, _) in zip(lf.above, lf.above_sep))
        parent = an.level[i]
        pframe = an.raw[i][-1] if an.raw[i] else None
        prefix = an.prefix[i]
        sfx = self.suffix(i)

        def fail(cause, category):
            lf.placed, lf.cause, lf.category = False, cause, category

        if parent.opener in (None, b"{"):
            if not prefix:
                return fail("A2 nothing before the list (an embedding or the file level)",
                            "embeddings and the file level")
            last = tokens[prefix[-1]]
            if last.text != b":" or last.inserted:
                if keyword(tokens, prefix[0], CLAUSE_HEAD):
                    return fail("A2 a comprehension clause or a let value", "comprehension clauses and let values")
                if (last.text == b"=" and len(prefix) >= 3 and tokens[prefix[-2]].kind == "ident"
                        and tokens[prefix[-3]].text == b":"):
                    return fail("A2 value alias", "aliases")
                return fail("A2 an operator or a unary marker before the list", "operands of an operator")
            k = prefix[-1] - 1
            if k >= 0 and tokens[k].text in (b"?", b"!"):
                k -= 1
            if not (k >= 0 and k in an._label and tokens[k].segment == ""):
                return fail("A3 the label is not static (pattern, parenthesized or interpolated)",
                            "labels that are not static")
            rest = [j for j in sfx if tokens[j].kind != "attr"]
            if rest:
                t = tokens[rest[0]].text
                what, cat = {b"[": ("an index or slice", "index, slice or selector operands"),
                             b".": ("a selector", "index, slice or selector operands"),
                             b"(": ("a call", "calls")}.get(t, ("an operator", "operands of an operator"))
                return fail(f"A4 {what} after the list", cat)
            c = self._constructs(k)
            if c:
                return fail(*c)
            lf.placed, lf.label = True, k
            return
        if parent.opener == b"[" and pframe is not None and pframe.kind == "list":
            p = self.lists[parent.item[1]]
            if not p.placed:
                return fail("B1 the enclosing list is not placed: " + p.cause, p.category)
            if prefix or sfx:
                return fail("B2 or B3 not the whole item of the enclosing list", "directly nested lists")
            lf.placed, lf.label = True, p.label
            return
        if parent.opener == b"(":
            if pframe is not None and pframe.kind == "paren":
                return fail("A1 in parentheses", "parentheses")
            if pframe is not None and pframe.kind == "call":
                return fail("A1 in a call's arguments", "calls")
            return fail("A1 in a label expression", "labels that are not static")
        if parent.opener == b"[":
            if pframe is not None and pframe.kind == "index":
                return fail("A1 inside index brackets (I8)", "index brackets (I8)")
            return fail("A1 inside a pattern label", "labels that are not static")
        return fail("A1 in an interpolation", "interpolations")

    def _constructs(self, label):
        """C1 to C6 over the frames between the holding field and the file level."""
        an, tokens = self.an, self.tokens
        ch = an.raw[label]
        found = []
        for q, fr in enumerate(ch):
            if fr.kind in ("for", "if"):
                found.append((1, "C1 a comprehension (clause or yielded struct)", "struct comprehensions"))
            if fr.kind == "let":
                found.append((2, "C2 a let value", "comprehension clauses and let values"))
            if fr.kind == "call":
                found.append((3, "C3 a call", "calls"))
            if fr.kind == "interp":
                found.append((4, "C4 an interpolation", "interpolations"))
            op = ch[q + 1].item[1] if q + 1 < len(ch) else an.level[label].item[1]
            if not (0 <= op < len(tokens) and tokens[op].kind == "punct" and tokens[op].text in OPEN
                    and op in an.closer and an.raw[op + 1][-1] is fr):
                continue
            pre = an.prefix[op]
            if pre and keyword(tokens, pre[0], CLAUSE_HEAD):
                found.append((5, "C5 a comprehension clause or a let value", "comprehension clauses and let values"))
            nxt = an.closer[op] + 1
            if nxt < len(tokens):
                t = tokens[nxt]
                if t.kind == "punct" and t.text == b"(":
                    found.append((3, "C3 a call (callee)", "calls"))
                if t.kind == "punct" and t.text == b".":
                    found.append((6, "C6 a selector operand", "index, slice or selector operands"))
                if (t.kind == "punct" and t.text == b"[" and nxt in an.closer
                        and an.raw[nxt + 1][-1].kind == "index"):
                    found.append((6, "C6 an index or slice operand", "index, slice or selector operands"))
        if not found:
            return None
        return min(found, key=lambda x: x[0])[1:]


class _HolderSide:
    def __init__(self, tokens, occ):
        self.tokens, self.occ = tokens, occ


def list_facts(src):
    """The list facts of a source, tokens only (no holders), in opener order."""
    raw = src.encode() if isinstance(src, str) else src
    f = Facts(raw)
    return [f.lists[i] for i in sorted(f.lists)]


_FACTS = {}


def facts(side):
    key = id(side)
    if key not in _FACTS:
        f = None
        if side.populated and side.analysis is not None and side.status == "eligible":
            f = Facts(side.raw, side.tokens, side.occ, side.analysis)
        _FACTS[key] = (side, f)
    return _FACTS[key][1]


# --- configurations ---------------------------------------------------------
@dataclass(frozen=True)
class Config:
    candidates: bool = True   # False: LX-74h, no name is indexed
    a: bool = False           # V-Q1(a) in place of the sizing's one-side repeat cause (P5)
    b: bool = False           # V-Q1(b)
    c: frozenset = frozenset()  # V-Q1(c): the unplaced constructs in force
    d: bool = False           # V-Q1(d)
    q3: bool = False          # V-Q3 in place of P6 to P9
    residual: bool = False    # V-Q4: P's key once and P not a residual, in place of "P in the set"
    path: bool = False        # V-Q4: the list path condition
    keys: bool = False        # structured keys in place of rendered paths (P4, P10)
    withhold: bool = True     # P9 under the legacy list rule


LEGACY = Config()
LEGACY_UNWITHHELD = Config(withhold=False)
LX74H = Config(candidates=False)
FINAL = Config(a=True, b=True, c=frozenset(CATEGORIES), d=True, q3=True, residual=True, path=True, keys=True)


def _switches():
    out = [("legacy (V-W0)", LEGACY)]
    cfg = replace(LEGACY, a=True)
    out.append(("V-Q1(a)", cfg))
    cfg = replace(cfg, b=True)
    out.append(("V-Q1(b)", cfg))
    for cat in CATEGORIES:
        cfg = replace(cfg, c=cfg.c | {cat})
        out.append((f"V-Q1(c) placed: {cat}", cfg))
    cfg = replace(cfg, d=True)
    out.append(("V-Q1(d)", cfg))
    cfg = replace(cfg, q3=True)
    out.append(("V-Q3", cfg))
    cfg = replace(cfg, residual=True)
    out.append(("V-Q4: P not a residual (I3)", cfg))
    cfg = replace(cfg, path=True)
    out.append(("V-Q4: list path condition", cfg))
    cfg = replace(cfg, keys=True)
    out.append(("keying (structured key, P10 skip, userinfo)", cfg))
    assert cfg == FINAL
    return out


SWITCHES = _switches()


# --- one revision -----------------------------------------------------------
class Rev:
    """The configuration-free facts of one usable revision."""

    def __init__(self, before, after, result=None):
        self.sides = (before, after)
        self.result = rules.compare(before, after) if result is None else result
        self.F = tuple(facts(s) for s in self.sides)
        self.V = tuple(v.view(s) for s in self.sides)
        self.C = tuple(s.counts() if s.populated else Counter() for s in self.sides)
        self.plain = all(s.plain for s in self.sides if s.populated)
        self.R = set(self.result["repeat_names"])
        self.causes = v.repeat_causes(before, after, self.result)
        self.by_name = ({}, {})
        for n, s in enumerate(self.sides):
            for o in s.occ:
                self.by_name[n].setdefault(o.pname, []).append(o)

    def steps(self, s, o):
        f = self.F[s]
        return f.steps[id(o)] if f is not None else ()


FAIL_B = "V-Q1(b) another symbol or a field outside lists"
FAIL_D = "V-Q1(d) shape"


class Eval:
    """One revision read under one configuration."""

    def __init__(self, rev, cfg):
        self.rev, self.cfg = rev, cfg
        self.gate = {}
        self.cand = self._candidates()
        self.key = ({}, {})
        self.counts = (Counter(), Counter())
        self.by_key = (defaultdict(list), defaultdict(list))
        for s in (0, 1):
            self._keys(s)
        self.memo_own, self.memo_q4, self.memo_status, self.memo_known = {}, {}, {}, {}

    # candidates (V-Q1, or the sizing's P5 cause) ---------------------------
    def _candidates(self):
        rev, cfg = self.rev, self.cfg
        out = set()
        if not cfg.candidates:
            for name in rev.R:
                self.gate[name] = "Q5 repeated"
            return out
        for name in sorted(rev.R):
            occs = [(s, o) for s in (0, 1) for o in rev.by_name[s].get(name, [])]
            if not cfg.a and rev.causes.get(name) != LIST:
                self.gate[name] = "repeat cause not list elements (P5)"
                continue
            if cfg.b and (any(rev.C[s][name] != len(rev.by_name[s].get(name, [])) for s in (0, 1))
                          or any(not rev.steps(s, o) for s, o in occs)):
                self.gate[name] = FAIL_B
                continue
            if cfg.c:
                bad = [rev.F[s].lists[st[3]] for s, o in occs for st in rev.steps(s, o)
                       if not rev.F[s].lists[st[3]].placed]
                bad = [lf for lf in bad if lf.category in cfg.c]
                if bad:
                    self.gate[name] = "V-Q1(c) unplaced: " + bad[0].category
                    continue
            if cfg.d and len({tuple(st[0] for st in rev.steps(s, o)) for s, o in occs}) > 1:
                self.gate[name] = FAIL_D
                continue
            out.add(name)
        return out

    # keys ------------------------------------------------------------------
    def _keys(self, s):
        rev, cfg = self.rev, self.cfg
        side = rev.sides[s]
        if not side.populated:
            return
        counts = self.counts[s]
        for name, n in rev.C[s].items():
            counts[("n", name)] += n
        if cfg.keys:
            extra = Counter()
            for o in side.occ:
                if o.pname in self.cand:
                    k = ("s", o.pname, tuple((d, i) for d, i, _, _ in rev.steps(s, o)))
                    counts[k] += 1
                    extra[o.pname] += 1
                    self.key[s][id(o)] = k
                else:
                    self.key[s][id(o)] = ("n", o.pname)
            for name in extra:
                others = rev.C[s][name] - len(rev.by_name[s].get(name, []))
                if others:
                    counts[("s", name, ())] += others
        else:
            vw = rev.V[s]
            for name, n in vw.counts.items():
                counts[("r", name)] += n
            for o in side.occ:
                if o.pname in self.cand:
                    self.key[s][id(o)] = ("r", vw.indexed[id(o)][0])
                else:
                    self.key[s][id(o)] = ("n", o.pname)
        for o in side.occ:
            self.by_key[s][self.key[s][id(o)]].append(o)

    def count(self, s, k):
        return self.counts[s][k]

    def counterpart(self, s, o):
        k = self.key[s][id(o)]
        there = self.by_key[1 - s].get(k, [])
        return there[0] if len(there) == 1 and self.counts[1 - s][k] == 1 else None

    # own checks --------------------------------------------------------------
    def admit(self, s, o):
        """The candidate's own-side admission: the sizing's "in the set"."""
        rev, cfg = self.rev, self.cfg
        k = self.key[s][id(o)]
        if k[0] == "r" and k[1] is None:
            return "not placed in its written path (P4)"
        if not cfg.b and not rev.steps(s, o):
            return "not in a list"
        if self.count(s, k) != 1:
            return "V-Q2 key repeated"
        return self.lists(s, o)

    def own(self, s, o):
        """'' when the occurrence passes every check of its own, else the first reason."""
        mk = (s, id(o))
        if mk in self.memo_own:
            return self.memo_own[mk]
        self.memo_own[mk] = "cycle"
        self.memo_own[mk] = r = self._own(s, o)
        return r

    def _own(self, s, o):
        name = o.pname
        k = self.key[s][id(o)]
        if name in self.rev.R and name not in self.cand:
            return self.gate[name]
        if name in self.cand:
            r = self.admit(s, o)
            if r:
                return r
        elif self.count(s, k) != 1:
            return "Q5 repeated"
        n = self.count(1 - s, k)
        if n >= 2:
            return "V-Q2 key repeated on the other side"
        if n == 1 and not self.by_key[1 - s].get(k):
            return "present as another symbol"
        return self.q4(s, o)

    def status(self, s, o):
        """'' when the occurrence is stated (pair or entry), else its residual reason."""
        mk = (s, id(o))
        if mk in self.memo_status:
            return self.memo_status[mk]
        self.memo_status[mk] = "cycle"
        r = self.own(s, o)
        if not r:
            c = self.counterpart(s, o)
            if c is not None and self.own(1 - s, c):
                r = "counterpart"
        self.memo_status[mk] = r
        return r

    # lists: the sizing's P6 to P9, or V-Q3 ---------------------------------
    def lists(self, s, o):
        rev, cfg = self.rev, self.cfg
        steps = rev.steps(s, o)
        t = 1 - s
        if not cfg.q3:
            mine, other = rev.V[s], rev.V[t]
            for _, _, _, op in steps:
                info = mine.lists[op]
                if info.key is None:
                    return "list has no written path (P6, P7)"
                if len(mine.by_key[info.key]) != 1:
                    return "list written twice (P8)"
                there = other.by_key.get(info.key, [])
                if len(there) != 1:
                    return "list absent or written twice on the other side (P8)"
                if rev.F[s].lists[op].items != rev.F[t].lists[there[0].opener].items:
                    return "items differ (P8)"
                if cfg.withhold and (rev.F[s].lists[op].dynamic_legacy or rev.F[t].lists[there[0].opener].dynamic_legacy):
                    return "dynamic (P9)"
            return ""
        for _, _, _, op in steps:
            lid = self.lid(s, op)
            a, b = self.known(s, lid), self.known(t, lid)
            if isinstance(a, str):
                return a
            if isinstance(b, str):
                return b + " (other side)"
            if a[0] != b[0]:
                return "V-Q3 items differ"
            if a[1] or b[1]:
                return "V-Q3 dynamic"
        return ""

    def lid(self, s, op):
        """A list's name: its holder's reader name, the steps above it and its depth."""
        lf = self.rev.F[s].lists[op]
        above = lf.above if self.cfg.keys else lf.above_sep
        return (lf.holder.pname if lf.holder is not None else None,
                tuple((d, i) for d, i, _ in above), lf.depth)

    def known(self, s, lid):
        """(items, dynamic) when the list is known on side s, else the reason."""
        mk = (s, lid)
        if mk in self.memo_known:
            return self.memo_known[mk]
        f = self.rev.F[s]
        r = None
        if f is None:
            r = "V-Q3 list not known: the side is empty"
        elif lid[0] is None:
            r = "V-Q3 list not known: no holder"
        else:
            lits = [lf for lf in self._lits(s).get(lid, ())]
            if not lits:
                r = "V-Q3 list not known: no field of that side in it"
            for lf in lits:
                a = lf.holder
                while r is None and a is not None:
                    if self.count(s, self.key[s][id(a)]) != 1:
                        r = "V-Q3 list not known: holder or label chain written twice"
                    a = a.parent
            if r is None and len({(lf.items, lf.dynamic) for lf in lits}) != 1:
                r = "V-Q3 list not known: literals disagree"
            if r is None:
                r = (lits[0].items, lits[0].dynamic)
        self.memo_known[mk] = r
        return r

    def _lits(self, s):
        attr = "_lits_keys" if self.cfg.keys else "_lits_sep"
        f = self.rev.F[s]
        cached = getattr(f, attr, None)
        if cached is None:
            cached = defaultdict(list)
            for lf in f.lists.values():
                if lf.fields and lf.holder is not None:
                    above = lf.above if self.cfg.keys else lf.above_sep
                    cached[(lf.holder.pname, tuple((d, i) for d, i, _ in above), lf.depth)].append(lf)
            setattr(f, attr, cached)
        return cached

    # Q4: the sizing's Q4 kept, or V-Q4 ---------------------------------------
    def q4(self, s, o):
        mk = (s, id(o))
        if mk in self.memo_q4:
            return self.memo_q4[mk]
        self.memo_q4[mk] = "cycle"
        self.memo_q4[mk] = r = self._q4(s, o)
        return r

    def _q4(self, s, o):
        rev, cfg = self.rev, self.cfg
        p = o.parent
        if p is None:
            if "." in o.pname:
                return "Q4 dotted name at the top"
            if not rev.plain:
                return "Q4 file level not plain (Q10)"
            segment = o.pname
        else:
            prefix = p.pname + "."
            if not o.pname.startswith(prefix) or "." in o.pname[len(prefix):]:
                return "Q4 path not one label under its parent"
            segment = o.pname[len(prefix):]
            if cfg.residual:
                if self.count(s, self.key[s][id(p)]) != 1:
                    return "V-Q4 parent key counted twice"
                if self.status(s, p):
                    return "V-Q4 parent a residual"
            elif rev.C[s][p.pname] >= 2 and not (p.pname in self.cand and not self.admit(s, p)):
                return "Q4 parent repeated"
            if self.q4(s, p):
                return "Q4 parent refused"
            if cfg.path:
                mine, up = rev.steps(s, o), rev.steps(s, p)
                lc = rev.F[s].label_count[id(p)]
                if mine[:len(up)] != up or any(st[0] != lc for st in mine[len(up):]):
                    return "V-Q4 list path condition"
        if not rules.label_attested(rev.sides[s].raw[o.start:o.end], segment):
            return "Q4 label not attested"
        return ""

    # results -------------------------------------------------------------------
    def path_of(self, s, o):
        if o.pname not in self.cand:
            return ""
        return "/".join(f"{d}:{i}" for d, i, _, _ in self.rev.steps(s, o))

    def stated(self):
        """Every stated pair or entry: (kind, how, side, occurrence, counterpart)."""
        out = []
        for s in (0, 1):
            side = self.rev.sides[s]
            if not side.populated:
                continue
            for o in side.occ:
                if self.status(s, o):
                    continue
                c = self.counterpart(s, o)
                if c is None:
                    out.append(("removed" if s == 0 else "added", "", s, o, None))
                elif s == 0:
                    sig, body = o.sig != c.sig, o.body != c.body
                    if sig or body:
                        out.append(("changed", "both" if sig and body else "signature" if sig else "body", s, o, c))
                    else:
                        out.append(("equal", "", s, o, c))
        return out

    def entries(self):
        return sorted((k, o.pname, self.path_of(s, o)) for k, _, s, o, _ in self.stated())

    def answered(self):
        """(with equal pairs, without equal pairs) answered endpoints."""
        w = wo = 0
        for kind, _, _, _, c in self.stated():
            n = 1 if c is None else 2
            w += n
            if kind != "equal":
                wo += n
        return w, wo

    def reason(self, s, name):
        o = self.rev.by_name[s][name][0]
        return self.status(s, o)


# --- the count ----------------------------------------------------------------
Table = v.Table


def columns(subjects):
    return v.columns(subjects)


def fixtures(cue, work):
    """What the pinned tooling and the native side do with the two owed fixtures (F152-R7)."""
    texts = {
        "alias-on-a-list.cue": "package p\n\nl: X=[{a: 1}, {a: 2}]\n",
        "alias-on-a-list-referenced.cue": "package p\n\nl: X=[{a: 1}, {a: 2}]\nk: X[1].a\n",
        "try-list-item.cue": "package p\n\nl: [try {a: 1}, {a: 2}]\n",
        "try-after-for.cue": "package p\n\ny: [{a: 1}]\nm: [for x in y try v = x.a {b: v}, {b: 2}]\n",
        "try-struct.cue": "package p\n\ns: {try {l: [{b: 1}]}}\n",
    }
    work.mkdir(parents=True)
    root = (work / "fixtures").resolve()
    root.mkdir()
    env = {**os.environ, "CUE_REGISTRY": "none", "CUE_CACHE_DIR": str(work / "cache")}
    out = {}
    for name, text in sorted(texts.items()):
        (root / name).write_text(text)
        row = {"source": text, "cue": []}
        for argv in (["fmt", "-"], ["export", "--out", "json", name], ["vet", "-c", name]):
            got = subprocess.run([cue, *argv], cwd=root, env=env, capture_output=True, text=True, timeout=60,
                                 input=text if argv[-1] == "-" else None)
            row["cue"].append({"command": "cue " + " ".join(argv), "exit": got.returncode,
                               "stderr": got.stderr.replace(str(root), "FIXTURES")})
        status, _ = native_preflight.classify({"path": name}, text.encode(), {}, cue)
        row["native side"] = status
        row["lists"] = [{"placed": lf.placed, "cause": lf.cause, "dynamic": lf.dynamic, "items": lf.items}
                        for lf in list_facts(text)]
        out[name] = row
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("pool")
    ap.add_argument("lsp")
    ap.add_argument("count")
    ap.add_argument("v")
    ap.add_argument("--cue", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()
    if count.sha(Path(args.cue).read_bytes()) != count.CUE_SHA:
        raise SystemExit("unbound CUE runtime")
    frozen = json.loads(Path(args.count).read_text())
    sizing = json.loads(Path(args.v).read_text())
    meta, revisions = None, []
    for row in count.rows(args.pool):
        if row.get("meta"):
            meta = row["meta"]
        else:
            revisions.append(row)
    lsp = {row["id"]: row for row in count.rows(args.lsp)}
    natives = count.Natives(lsp, args.cue)
    subjects = [s["name"] for s in meta["subjects"]]
    cols = columns(subjects)

    usable = []
    base = Table()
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
        if not (all(s.status == "eligible" for s in populated) and populated):
            continue
        result = rules.compare(before, after)
        if result.get("owner"):
            continue
        usable.append((rev, Rev(before, after, result)))
    bt = base.table(subjects)
    for s in subjects:
        if bt[s].get("native field endpoints", 0) != frozen["K11"][s].get("native field endpoints", 0):
            raise SystemExit(f"{s}: native field endpoints differ from the frozen count")

    # V-W0 first: nothing else is counted unless it reproduces the sizing exactly.
    controls = (("LX-74h K11", LX74H, "K11 (LX-74h)"),
                ("legacy, dynamic lists kept (204,317)", LEGACY_UNWITHHELD, v.LINE),
                ("legacy, dynamic lists withheld (201,652)", LEGACY,
                 "sensitivity: V3(ii) without lists holding a comprehension, let or ... item"))
    w0 = Table()
    for rev, r in usable:
        for label, cfg, _ in controls:
            wq, wo = Eval(r, cfg).answered()
            w0.add(rev["subject"], f"{label}: with equal pairs", wq)
            w0.add(rev["subject"], f"{label}: without equal pairs", wo)
    w0t = w0.table(subjects)
    frozen_v = sizing["V3 answered"]
    mismatch = []
    for c in cols:
        for label, _, row in controls:
            for eq in ("with equal pairs", "without equal pairs"):
                got = w0t[c].get(f"{label}: {eq}", 0)
                want = frozen_v[c][f"{row}, {eq}"]
                if got != want:
                    mismatch.append({"column": c, "control": label, "pairs": eq, "got": got, "frozen": want})
    out = {"receipts": {"pool_sha256": count.sha(Path(args.pool).read_bytes()),
                        "lsp_sha256": count.sha(Path(args.lsp).read_bytes()),
                        "count_sha256": count.sha(Path(args.count).read_bytes()),
                        "v_sha256": count.sha(Path(args.v).read_bytes()),
                        "cue_sha256": count.CUE_SHA},
           "V-W0": {"control": w0t, "mismatches": mismatch, "exact": not mismatch}}
    dest = Path(args.out)
    if mismatch:
        out["reading"] = "LX-74v count: V-W0 FAILED, nothing counted"
        (dest / "w.json").write_text(json.dumps(out, indent=1, sort_keys=True, ensure_ascii=False) + "\n")
        print(json.dumps(mismatch[:20], sort_keys=True))
        raise SystemExit("V-W0 does not reproduce the sizing: nothing counted")

    out.update(count_all(usable, subjects, cols, bt, sizing))
    out["fixtures (F152-R7)"] = fixtures(args.cue, dest / ".wfx")
    (dest / "w.json").write_text(json.dumps(out, indent=1, sort_keys=True, ensure_ascii=False) + "\n")
    (dest / "w.md").write_text(render_md(out, subjects))
    print(json.dumps(out["go_or_stop"], sort_keys=True))
    print(out["reading"])


def bucket(n):
    for hi, label in ((0, "0"), (1, "1"), (2, "2"), (3, "3"), (5, "4-5"), (10, "6-10"), (50, "11-50")):
        if n <= hi:
            return label
    return "51+"


def count_all(usable, subjects, cols, bt, sizing):
    w1, w2, w3, w4, w5, w6, lo = (Table() for _ in range(7))
    attr = Table()
    for rev, r in usable:
        subj = rev["subject"]
        rid = rev["id"]
        prev = None
        for label, cfg in SWITCHES:
            ev = Eval(r, cfg)
            wq, wo = ev.answered()
            attr.add(subj, f"{label}: with equal pairs", wq)
            attr.add(subj, f"{label}: without equal pairs", wo)
            prev = ev
        final = prev
        wq, wo = final.answered()
        w1.add(subj, "answered with equal pairs", wq)
        w1.add(subj, "answered without equal pairs", wo)
        # leave one rule out of the final configuration (sensitivity, not attribution)
        for label, cfg in (("without V-Q1(a)", replace(FINAL, a=False)),
                           ("without V-Q1(b)", replace(FINAL, b=False)),
                           ("without V-Q1(c)", replace(FINAL, c=frozenset())),
                           ("without V-Q1(d)", replace(FINAL, d=False)),
                           ("without V-Q3", replace(FINAL, q3=False)),
                           ("without V-Q4 not-a-residual", replace(FINAL, residual=False)),
                           ("without V-Q4 path condition", replace(FINAL, path=False)),
                           ("without keying", replace(FINAL, keys=False))):
            lo.add(subj, f"{label}: with equal pairs", Eval(r, cfg).answered()[0])

        # V-W2 indexed statements
        stated = final.stated()
        cand = final.cand
        indexed = [x for x in stated if x[3].pname in cand]
        starts = ([], [])
        for kind, how, s, o, c in stated:
            if kind == "equal":
                continue
            starts[s].append((o.start, o.end))
            if c is not None:
                starts[1 - s].append((c.start, c.end))
        for lst in starts:
            lst.sort()

        def holds_entry(side, x):
            lst = starts[side]
            n = bisect_right(lst, (x.start, x.end))
            return n < len(lst) and lst[n][0] < x.end

        lists_here = set()
        for kind, how, s, o, c in indexed:
            if kind == "equal":
                w2.add(subj, "indexed equal pairs")
                continue
            label = f"changed ({how} only)" if kind == "changed" and how != "both" else (
                "changed (both)" if kind == "changed" else kind)
            w2.add(subj, f"indexed {label}")
            w2.add(subj, "indexed statements")
            steps = r.steps(s, o)
            lists_here.add(final.lid(s, steps[-1][3]))
            if kind == "changed":
                under = holds_entry(s, o) or holds_entry(1 - s, c)
                w2.add(subj, "indexed changed: ancestors" if under else "indexed changed: innermost")
        if any(k != "equal" for k, _, _, _, _ in indexed):
            w2.add(subj, "revisions with an indexed statement")
            w2.add(subj, "lists holding an indexed statement", len(lists_here))

        # V-W4 reorder noise
        groups = defaultdict(list)
        for kind, how, s, o, c in indexed:
            if kind != "changed":
                continue
            steps = r.steps(s, o)
            groups[(o.pname, tuple((d, i) for d, i, _, _ in steps[:-1]), final.lid(s, steps[-1][3]))].append((o, c))
        noisy = 0
        for g in groups.values():
            if len(g) >= 2 and Counter((tuple(o.sig), tuple(o.body)) for o, _ in g) == \
                    Counter((tuple(c.sig), tuple(c.body)) for _, c in g):
                noisy += len(g)
        w4.add(subj, "indexed changed entries", sum(1 for x in indexed if x[0] == "changed"))
        if noisy:
            w4.add(subj, "indexed changed entries in a permutation across positions", noisy)
            w4.add(subj, "revisions with a permutation", 1)

        # V-W5 names that fail V-Q1(d) alone
        failed_d = [n for n, g in final.gate.items() if g == FAIL_D]
        if failed_d:
            w5.add(subj, "revisions")
            w5.add(subj, "names", len(failed_d))
            w5.add(subj, "endpoints", sum(len(r.by_name[s].get(n, [])) for n in failed_d for s in (0, 1)))

        # V-W1 residual causes of list-path endpoints of repeated names
        for s in (0, 1):
            side = r.sides[s]
            if not side.populated:
                continue
            for o in side.occ:
                if not r.steps(s, o):
                    continue
                if o.pname not in r.R:
                    w3.add(subj, "paths, name not repeated (LX-74h meaning): "
                           + ("stated" if not final.status(s, o) else "residual"))
                    continue
                why = final.status(s, o)
                w3.add(subj, "paths, name repeated: " + (why or "stated"))

        # V-W3 and V-W6 the fact, natively
        for s in (0, 1):
            f = r.F[s]
            if f is None:
                continue
            for lf in f.lists.values():
                w3.add(subj, "lists")
                w3.add(subj, f"lists: placed {str(lf.placed).lower()}, dynamic {str(lf.dynamic).lower()}")
                if not lf.placed:
                    w3.add(subj, f"unplaced lists by cause: {lf.cause}")
                    w3.add(subj, f"unplaced lists by construct: {lf.category}")
                if lf.nested:
                    w3.add(subj, f"directly nested lists: placed {str(lf.placed).lower()}")
                w3.add(subj, f"lists by item count: {bucket(lf.items)}")
                if not lf.fields:
                    w3.add(subj, "lists with no field in any item")
                if lf.empty_inside:
                    w3.add(subj, "guard I5: lists with an empty item before a written one")
                if lf.in_index:
                    w3.add(subj, "escalate I8: lists inside index brackets")
                if lf.dynamic != lf.dynamic_legacy:
                    w3.add(subj, "lists dynamic only by try")
                if lf.category == "aliases" and not lf.cause.startswith("B1"):
                    w3.add(subj, "lists with a value alias")
                if lf.placed and lf.holder is None:
                    w3.add(subj, "escalate: placed lists with no holder")
                if lf.placed and lf.holder is not None and not all(static_label(n) for n in lf.holder.path):
                    w3.add(subj, "I7: placed lists under a non-static label above the holder")
            for o in r.sides[s].occ:
                for st in r.steps(s, o):
                    w3.add(subj, f"steps by depth: {st[0]}")
                if f.label_count[id(o)] != len(o.path):
                    w3.add(subj, "guard: occurrences whose label count differs from the language server path")
        if collision(r):
            w6.add(subj, "revisions with a G4 collision")
        for s in (0, 1):
            for kind in collision_labels(r, s):
                w6.add(subj, f"sides with {kind}")

    t1 = w1.table(subjects)
    at = attr.table(subjects)
    den = {c: bt[c].get("native field endpoints", 0) for c in cols}
    share = {c: {eq: count.pct(t1[c].get(f"answered {eq}", 0), den[c]) or 0.0
                 for eq in ("with equal pairs", "without equal pairs")} for c in cols}
    causes_tbl = {}
    for c in cols:
        rows, last = [], None
        for label, _ in SWITCHES:
            n = at[c].get(f"{label}: with equal pairs", 0)
            rows.append({"after": label, "answered with equal pairs": n,
                         "answered without equal pairs": at[c].get(f"{label}: without equal pairs", 0),
                         "difference": None if last is None else n - last})
            last = n
        causes_tbl[c] = rows
    pooled = t1["pooled"].get("answered with equal pairs", 0)
    go = pooled >= LINE
    sv = sizing["V3 answered"]["pooled"]
    carried = {
        "204,317 (V3(ii) equal-count, with equal pairs)": sv[f"{v.LINE}, with equal pairs"],
        "201,652 (static equal-count, with equal pairs)":
            sv["sensitivity: V3(ii) without lists holding a comprehension, let or ... item, with equal pairs"],
        "share without kubevela (percent)": sizing["V3 share"]["pooled without kubevela"][f"{v.LINE}, with equal pairs"],
        f"share {LARGEST} alone (percent)": sizing["V3 share"][LARGEST][f"{v.LINE}, with equal pairs"],
        "share without equal pairs (percent)": sizing["V3 share"]["pooled"][f"{v.LINE}, without equal pairs"],
    }
    escalations = [dict(e) for e in NOTE_ESCALATIONS]
    for c in ("pooled",):
        for k, n in sorted(w3.table(subjects)[c].items()):
            if k.startswith("escalate") and n:
                escalations.append({"row": k, "count": n})
    return {
        "V-W1": {"answered": t1, "native field endpoints": den, "share (percent)": share,
                 "difference from 201,652 by cause (switched in this order, cumulative)": causes_tbl,
                 "leave one rule out of the note's rules (sensitivity)": lo.table(subjects),
                 "carried figures (F149-R2)": carried},
        "V-W2": w2.table(subjects), "V-W3": w3.table(subjects), "V-W4": w4.table(subjects),
        "V-W5": w5.table(subjects), "V-W6": w6.table(subjects),
        "escalations": escalations,
        "go_or_stop": {"V-W1 answered with equal pairs, full pool": pooled, "line": LINE,
                       "endpoints": den["pooled"], "percent": share["pooled"]["with equal pairs"],
                       "reading": f"LX-74v count: {'GO' if go else 'STOP'}"},
        "reading": f"LX-74v count: {'GO' if go else 'STOP'}",
    }


def collision_labels(r, s):
    """G4 on one side: a quoted label holding `[`, or a digit-only label,
    under the same parent as a list holder whose name it spells (V-W6)."""
    side = r.sides[s]
    f = r.F[s]
    if f is None:
        return set()
    holders = {lf.holder.pname for lf in f.lists.values() if lf.holder is not None}
    out = set()
    for o in side.occ:
        raw = o.raw_label
        if raw.startswith('"'):
            text = rules.displayed(raw)
            parent = o.parent.pname + "." if o.parent is not None else ""
            if "[" in text and parent + text.split("[", 1)[0] in holders:
                out.add("a quoted label with brackets beside a list of the same holder name")
            if text.isdigit() and o.parent is not None and o.parent.pname in holders:
                out.add("a digit-only label under a list holder's name")
    return out


def collision(r):
    return any(collision_labels(r, s) for s in (0, 1))


def render_md(out, subjects):
    cols = columns(subjects)
    lines = [out["reading"], ""]
    g = out["go_or_stop"]
    lines.append(f"V-W1 {g['V-W1 answered with equal pairs, full pool']:,} of {g['endpoints']:,} "
                 f"({g['percent']}%), line {g['line']:,}.")
    lines.append("")
    lines.append("### Escalations\n")
    for e in out["escalations"]:
        if "rule" in e:
            lines.append(f"- {e['rule']}: {e['question']} Counted as {e['counted as']}. "
                         f"Moves V-W1: {'yes' if e['moves V-W1'] else 'no'}.")
        else:
            lines.append(f"- V-W3 row {e['row']}: {e['count']:,}.")
    lines.append("")
    w1 = out["V-W1"]
    lines.append("### V-W1 difference from 201,652 by cause (pooled)\n")
    lines.append("| After switching | Answered with equal pairs | Difference | Without equal pairs |")
    lines.append("| --- | ---: | ---: | ---: |")
    for row in w1["difference from 201,652 by cause (switched in this order, cumulative)"]["pooled"]:
        d = "" if row["difference"] is None else f"{row['difference']:+,}"
        lines.append(f"| {row['after']} | {row['answered with equal pairs']:,} | {d} | "
                     f"{row['answered without equal pairs']:,} |")
    lines.append("")
    for key, table in (("V-W0 control", out["V-W0"]["control"]), ("V-W1 answered", w1["answered"]),
                       ("V-W1 leave one out", w1["leave one rule out of the note's rules (sensitivity)"]),
                       ("V-W2", out["V-W2"]), ("V-W3", out["V-W3"]), ("V-W4", out["V-W4"]),
                       ("V-W5", out["V-W5"]), ("V-W6", out["V-W6"])):
        measures = sorted({m for c in cols for m in table.get(c, {})})
        lines.append(f"### {key}\n")
        lines.append("| Measure | " + " | ".join(cols) + " |")
        lines.append("| --- | " + " | ".join("---:" for _ in cols) + " |")
        for m in measures:
            lines.append(f"| {m} | " + " | ".join(count._cell(table.get(c, {}).get(m, 0)) for c in cols) + " |")
        lines.append("")
    return "\n".join(lines)


if __name__ == "__main__":
    main()
