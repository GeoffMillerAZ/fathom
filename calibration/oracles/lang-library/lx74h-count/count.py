"""LX-74h count, K1 to K14, native only except K9, K10 and the K13 symbols.

Usage: python3.13 -B count.py POOL LSP PRODUCT --cue CUE --out DIR

POOL is the frozen revision list the opt-in Go test writes, LSP the native
language server receipts keyed by source digest and base name, PRODUCT the
reader facts K9, K10 and K13 read (labelled so). DIR receives count.json
and count.md. Every number besides those three comes from the LX-74b
native side (language server names and starts, independent lexer ends and
streams, the pinned formatter's syntax veto) and the LX-74h chain rule.
"""
import argparse
import base64
from collections import Counter, defaultdict
import difflib
import hashlib
import json
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent / "lx74b-holdout" / "f122-a2-public"))

import native_preflight  # noqa: E402
from lexer import CLOSE, OPEN  # noqa: E402
import rules  # noqa: E402
from chain import analyze  # noqa: E402
from lexer import LexicalError, scan  # noqa: E402

CUE_SHA = native_preflight.CUE_SHA
KUBEVELA = {"catalog"}
SKIPPED = {"binary", "oversize", "generated"}
K3_CAUSES = ("chain reopened", "definition declared again", "list elements",
             "disjunction or conjunction operands", "comprehension bodies", "other")
K5_CAUSES = ("quoted label with a dot", "pattern parent", "interpolated or parenthesized label",
             "repeated parent", "file level not plain", "other")
LX74B_WHOLE = ("incomplete", "bom", "cr", "module", "lexer", "experiment")


def sha(data):
    return hashlib.sha256(data).hexdigest()


def rows(path):
    with open(path, "rb") as inp:
        for line in inp:
            if line.strip():
                yield json.loads(line)


def counter(c):
    return {k: c[k] for k in sorted(c)}


def pct(n, d):
    return None if not d else round(100.0 * n / d, 2)


class Natives:
    def __init__(self, lsp, cue):
        self.lsp = lsp
        self.cue = cue
        self.status = {}
        self.sides = {}

    def side(self, path, raw):
        key = (sha(raw), path)
        if key in self.sides:
            return self.sides[key]
        digest = key[0]
        lsp_key = digest + "/" + path.rsplit("/", 1)[-1]
        receipt = self.lsp.get(lsp_key) if raw else None
        if raw:
            if receipt is None:
                raise ValueError(f"missing native receipt {lsp_key}")
            skey = (digest, path.endswith("cue.mod/module.cue"))
            if skey not in self.status:
                self.status[skey] = native_preflight.classify({"path": path}, raw, receipt, self.cue)
            cause, tokens = self.status[skey]
            cause = {"gap-syntax": "incomplete", "gap-lexer": "lexer", "gap-lsp": "lsp"}.get(cause, cause)
        else:
            cause, tokens = "empty", None
        side = rules.Side(path, raw, receipt, cause, tokens)
        self.sides[key] = side
        return side


def stream_diff(a, b):
    """Differing index ranges of two token lists, by a deterministic matcher."""
    m = difflib.SequenceMatcher(None, a, b, autojunk=False)
    return [(i1, i2, j1, j2) for tag, i1, i2, j1, j2 in m.get_opcodes() if tag != "equal"]


def file_stream(side):
    idx = [k for k in range(len(side.tokens))]
    idx = rules.normalized_idx(side.tokens, idx)
    return idx, [(side.tokens[k].kind, side.tokens[k].text) for k in idx]


def innermost_occ(side, offset):
    best = None
    for o in side.occ:
        if o.start <= offset < o.end and (best is None or o.end - o.start < best.end - best.start):
            best = o
    return best


def package_import_offsets(side):
    """Byte ranges of the package clause and import declarations."""
    out = []
    toks = side.tokens
    for i, t in enumerate(toks):
        if t.scope != () or t.inserted or side.analysis.level[i].opener is not None:
            continue
        if t.kind == "ident" and t.text in (b"package", b"import") and i + 1 < len(toks) \
                and toks[i + 1].text not in (b":", b"?", b"!"):
            j = i + 1
            if t.text == b"import" and toks[j].text == b"(":
                while j < len(toks) and toks[j].text != b")":
                    j += 1
            elif t.text == b"import":
                while j < len(toks) and toks[j].kind != "string":
                    j += 1
            out.append((t.start, toks[min(j, len(toks) - 1)].end))
    return out


def region_causes(side, idx, lo, hi, status_of):
    causes = set()
    pkg = package_import_offsets(side)
    for k in idx[lo:hi]:
        t = side.tokens[k]
        o = innermost_occ(side, t.start) if not t.inserted else innermost_occ(side, max(t.start - 1, 0))
        if o is not None:
            causes.add(status_of(o))
        elif any(a <= t.start < b for a, b in pkg):
            causes.add("package or imports")
        else:
            causes.add("file-level constructs")
    return causes


def repeat_cause(side, occs):
    if len(occs) < 2:
        return "other"
    frames = [side.analysis.frames(o.label_at) for o in occs]
    common = 0
    while all(len(f) > common for f in frames) and all(f[common] is frames[0][common] for f in frames):
        common += 1
    below = [f[common:] for f in frames]
    inner = frames[0][common - 1] if common else None
    kinds = {fr.kind for b in below for fr in b}
    if inner is not None and inner.kind in ("list", "index", "label") or kinds & {"list", "element", "index"}:
        return "list elements"
    if kinds & {"for", "if"}:
        return "comprehension bodies"
    if any(fr.ops for b in below for fr in b):
        return "disjunction or conjunction operands"
    if occs[0].kind == "CUEDefinition":
        return "definition declared again"
    if all(fr.kind == "struct" for b in below for fr in b):
        return "chain reopened"
    return "other"


class Tally:
    def __init__(self):
        self.c = defaultdict(Counter)

    def add(self, subject, key, n=1):
        self.c[subject][key] += n

    def table(self, subjects):
        out = {}
        for s in subjects:
            out[s] = counter(self.c[s])
        pooled = Counter()
        for s in subjects:
            pooled.update(self.c[s])
        out["pooled"] = counter(pooled)
        nokv = Counter()
        for s in subjects:
            if s not in KUBEVELA:
                nokv.update(self.c[s])
        out["pooled without kubevela"] = counter(nokv)
        return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("pool")
    ap.add_argument("lsp")
    ap.add_argument("product")
    ap.add_argument("--cue", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()
    if sha(Path(args.cue).read_bytes()) != CUE_SHA:
        raise SystemExit("unbound CUE runtime")
    pool_bytes = Path(args.pool).read_bytes()
    lsp_bytes = Path(args.lsp).read_bytes()
    product_bytes = Path(args.product).read_bytes()
    meta = None
    revisions = []
    for row in rows(args.pool):
        if row.get("meta"):
            meta = row["meta"]
        else:
            revisions.append(row)
    lsp = {}
    for row in rows(args.lsp):
        if row["id"] in lsp:
            raise SystemExit("duplicate native receipt")
        lsp[row["id"]] = row
    product = {}
    for row in rows(args.product):
        product[(row["id"], row["side"])] = row
    natives = Natives(lsp, args.cue)
    subjects = [s["name"] for s in meta["subjects"]]

    k1, k2, k2f, k3, k4, k5, k6, k7, k8, k9, k10, k11, k12, k13, k14 = (Tally() for _ in range(15))
    k14_list, k10_list, k9_escalate, k4_ancestor_list = [], [], [], []
    k12_names = Counter()
    k3_other = Counter()
    k5_other = Counter()
    k7_detail = Counter()
    dialect_pairs = Counter()
    fathom_dialects = Counter()

    for rev in revisions:
        subject = rev["subject"]
        k1.add(subject, "modified file revisions")
        raws = (base64.b64decode(rev["before"]["src"]), base64.b64decode(rev["after"]["src"]))
        path = rev["path"]
        dialects = tuple(rules.native_dialect(path, r, rev[side]["roots"]) if r else None
                         for r, side in zip(raws, ("before", "after")))
        prod = (product.get((rev["id"], "before")), product.get((rev["id"], "after")))
        for n, side in enumerate(("before", "after")):
            p = prod[n]
            if p is None:
                continue
            if "/.fathom/" in "/" + path:
                fathom_dialects[(rules.fathom_glob(path) or "no fathom glob", p["dialect"])] += 1
            for kind, count in p["kinds"].items():
                k9.add(subject, f"{p['dialect'] or p['skipped']}: {kind}", count)
                if kind not in ("CUEPackage", "CUEImport", "CUEField", "CUEDefinition"):
                    k9_escalate.append({"id": rev["id"], "side": side, "kind": kind, "count": count})
        if any(d not in (None, "cue") for d in dialects):
            dialect_pairs[f"{dialects[0] or 'empty'} -> {dialects[1] or 'empty'}"] += 1
            k1.add(subject, "revisions not read as cue")
            continue
        sides = tuple(natives.side(path, r) for r in raws)
        before, after = sides
        k1.add(subject, "cue revisions")

        # K2 admission and K10 whole files
        for n, s in enumerate(sides):
            if not s.populated:
                k2.add(subject, "empty sides")
                continue
            word = ("before", "after")[n]
            k1.add(subject, f"native fields {word}, all sides", s.offered)
            k2f.add(subject, "native fields", s.offered)
            # K14 on every populated side the lexer can scan
            if s.analysis is not None:
                found = s.k14
            else:
                try:
                    found = analyze(s.raw, s.tokens if s.tokens is not None else scan(s.raw)).k14()
                except (LexicalError, UnicodeDecodeError, ValueError):
                    found = None
            if found is None:
                k14.add(subject, f"sides the lexer cannot scan: {s.status}")
            else:
                k14.add(subject, f"sides scanned: {'usable' if s.status == 'eligible' else s.status}")
                for at in found:
                    k14_list.append({"id": rev["id"], "subject": subject, "commit": rev["commit"],
                                     "path": path, "side": word, "status": s.status, "offset": at})
                k14.add(subject, f"{word} fields inside a struct-level ...T or a label expression", len(found))
            if s.status in SKIPPED:
                k2.add(subject, f"skipped sides: {s.status}")
                k2f.add(subject, f"skipped: {s.status}", s.offered)
                continue
            k2.add(subject, "sides")
            k2f.add(subject, "native fields outside generated skips", s.offered)
            if s.status == "eligible":
                k2.add(subject, "usable sides")
                k2f.add(subject, "fields on usable sides", len(s.occ))
            elif s.status == "lexer":
                k2.add(subject, "unmeasured sides: lexer (native tool gap)")
                k2f.add(subject, "fields on unmeasured sides: lexer (native tool gap)", s.offered)
            else:
                k2.add(subject, f"unusable sides: {s.status}")
                k2f.add(subject, f"fields on unusable sides: {s.status}", s.offered)
            p = prod[n]
            if p is not None:
                whole = p["whole_withheld"]
                if s.status == "eligible" and whole:
                    k10.add(subject, "reader withholds whole, native parses")
                    k10_list.append({"id": rev["id"], "side": ("before", "after")[n], "path": path,
                                     "reader": p["whole_reason"]})
                else:
                    k10.add(subject, f"native {s.status}, reader {'whole' if whole else 'not whole'}")
                # K13
                if "testdata" in path.split("/")[:-1]:
                    k13.add(subject, "testdata sides")
                    k13.add(subject, "synthesized symbols", p["synthesized"])
                    if not p["q2_with"]:
                        k13.add(subject, "sides Q2 refuses with the exemption")
                    if not p["q2_without"]:
                        k13.add(subject, "sides Q2 refuses without the exemption")
            # K12
            for o in s.occ:
                if o.pname != o.name:
                    k12.add(subject, "names the userinfo rule rewrites")
                    k12_names[f"{o.name} -> {o.pname}"] += 1
                if o.raw_label.startswith('"') and rules.displayed(o.raw_label)[:1] in ("#", "_"):
                    k12.add(subject, "quoted labels starting with # or _")
                if "\\" in o.raw_label:
                    k12.add(subject, "labels with escapes")
            if s.status == "eligible" and s.owner() != (s.package if s.package is not None else rules._stem(path)):
                k12.add(subject, "owners the userinfo rule rewrites")

        populated = [s for s in sides if s.populated]
        usable = all(s.status == "eligible" for s in populated) and populated

        # K1 raw supply: names once per side, Q5 only
        if usable:
            k1.add(subject, "usable revisions")
            k1.add(subject, "fields before, usable revisions", len(before.occ))
            k1.add(subject, "fields after, usable revisions", len(after.occ))
            cb = before.counts() if before.populated else Counter()
            ca = after.counts() if after.populated else Counter()
            ob = {o.pname: o for o in before.occ}
            oa = {o.pname: o for o in after.occ}
            for name in sorted(set(ob) | set(oa)):
                x, y = ob.get(name), oa.get(name)
                if x is not None and y is not None and cb[name] == 1 and ca[name] == 1:
                    if x.sig == y.sig and x.body == y.body:
                        k1.add(subject, "equal pairs")
                    else:
                        how = "both" if x.sig != y.sig and x.body != y.body else "signature only" if x.sig != y.sig else "body only"
                        k1.add(subject, f"changed: {how}")
                elif x is not None and y is None and cb[name] == 1 and ca[name] == 0:
                    k1.add(subject, "removed")
                elif y is not None and x is None and ca[name] == 1 and cb[name] == 0:
                    k1.add(subject, "added")
        else:
            k1.add(subject, "revisions with an unusable side")

        # K8 owner
        if before.populated and after.populated and before.analysis is not None and after.analysis is not None:
            if before.package != after.package:
                k8.add(subject, "package clause name differs" if before.package and after.package
                       else "package clause added or removed")

        k11.add(subject, "native field endpoints", sum(s.offered for s in populated))
        k11.add(subject, "native field endpoints outside generated skips",
                sum(s.offered for s in populated if s.status not in SKIPPED))
        if not usable:
            k7.add(subject, "no entry: an unusable side (no-fingerprint)")
            continue
        result = rules.compare(before, after)
        if result.get("owner"):
            k7.add(subject, "no entry: owner differs (unknown-identity)")
            k5.add(subject, "owner differs (all unknown-identity)", len(before.occ) + len(after.occ))
            continue
        q4 = result["q4"]
        entries = result["entries"]
        k11.add(subject, "answered without equal pairs", len(result["answered"]))
        k11.add(subject, "answered with equal pairs", len(result["answered_eq"]))
        for kind, name, how in entries:
            k4.add(subject, f"entries: {kind}" + (f" ({how})" if how else ""))
        k4.add(subject, "equal pairs", len(result["equal"]))
        inner = rules.innermost(entries)
        changed = [n for k, n, _ in entries if k == "changed"]
        ancestors = [n for n in changed if any(m.startswith(n + ".") for m in changed)]
        k4.add(subject, "changed pairs", len(changed))
        k4.add(subject, "innermost changed pairs", len(changed) - len(ancestors))
        k4.add(subject, "ancestor changed pairs (of another changed pair)", len(ancestors))
        k4.add(subject, "innermost changed pairs, no entry of any kind under them", len(inner))
        if len(changed) > len(ancestors):
            k4.add(subject, "revisions with an innermost changed pair")
        if inner:
            k4.add(subject, "revisions with an innermost changed pair, no entry of any kind under it")

        status = {}
        for name, (cb, ca) in result["repeat_names"].items():
            status[name] = "repeats only"
        for name, fb, fa in result["refused"]:
            status[name] = "refused names only"

        def status_of(o):
            return status.get(o.pname, "compared")

        # K4 ancestors with no descendant entry
        rev_causes = set()
        for name in inner:
            desc = [o for s in sides for o in s.occ if o.pname.startswith(name + ".")]
            if not desc:
                continue
            x = next(o for o in before.occ if o.pname == name)
            y = next(o for o in after.occ if o.pname == name)
            causes = set()
            if x.sig != y.sig:
                causes.add("a token of its own")
            for i1, i2, j1, j2 in stream_diff(x.body, y.body):
                for side, idx, lo, hi in ((before, x.body_idx, i1, i2), (after, y.body_idx, j1, j2)):
                    for k in idx[lo:hi]:
                        t = side.tokens[k]
                        inside = [o for o in side.occ if o.pname.startswith(name + ".") and o.start <= t.start < o.end]
                        if inside:
                            causes.add("a repeated or refused descendant")
                            continue
                        frames = side.analysis.frames(t.start) if not t.inserted else ()
                        depth = len((x if side is before else y).path)
                        mine = [fr for fr in frames if fr.labels >= depth]
                        if any(fr.kind in ("list", "element", "for", "if", "let") for fr in mine):
                            causes.add("a list or comprehension inside it")
                        else:
                            causes.add("a token of its own")
            rev_causes |= causes
            cause = causes.pop() if len(causes) == 1 else "mixed: " + ", ".join(sorted(causes))
            k4.add(subject, f"entries: ancestor changed, no descendant entry: {cause}")
            k4_ancestor_list.append({"id": rev["id"], "name": name, "cause": cause})
        if rev_causes:
            cause = rev_causes.pop() if len(rev_causes) == 1 else "mixed: " + ", ".join(sorted(rev_causes))
            k4.add(subject, f"revisions: ancestor changed, no descendant entry: {cause}")
            k4.add(subject, "revisions: ancestor changed, no descendant entry")

        # K3 repeats and the fields Q4 refuses under them
        rep_cause = {}
        for name in sorted(result["repeat_names"]):
            cb, ca = result["repeat_names"][name]
            side = before if cb >= 2 else after
            occs = [o for o in side.occ if o.pname == name]
            cause = repeat_cause(side, occs) if len(occs) >= 2 else "other"
            if cause == "other":
                k3_other["import or package name" if len(occs) < 2 else
                         ",".join(sorted({fr.kind for o in occs for fr in side.analysis.frames(o.label_at)}))] += 1
            rep_cause[name] = cause
            n_occ = sum(1 for s in sides for o in s.occ if o.pname == name)
            k3.add(subject, f"{cause}: names", 1)
            k3.add(subject, f"{cause}: fields taken out directly", n_occ)
        # K5 refusals
        for n, s in enumerate(sides):
            for o in s.occ:
                if o.pname in result["repeat_names"]:
                    continue
                c = q4[n].cause(o)
                if c is None:
                    continue
                root, own = c
                if root == "repeated parent":
                    anc = _repeated_ancestor(o, result)
                    k3.add(subject, f"{rep_cause.get(anc, 'other')}: fields Q4 refuses under them")
                    k3.add(subject, "all causes: fields Q4 refuses under them")
                label = root if root in K5_CAUSES else "other"
                if label == "other":
                    k5_other[root] += 1
                k5.add(subject, f"{('before', 'after')[n]} {'own' if own else 'under a refused field'}: {label}")
            for o in s.occ:
                if o.pname in result["repeat_names"]:
                    continue
                c = q4[n].cause(o)
                if c is None and any(name == o.pname for name, fb, fa in result["refused"]):
                    k5.add(subject, f"{('before', 'after')[n]} counterpart")
        # W1
        w1 = rules.compare(before, after, w1=True)
        k11.add(subject, "W1 answered without equal pairs", len(w1["answered"]))
        k11.add(subject, "W1 answered with equal pairs", len(w1["answered_eq"]))
        gained = len(w1["answered_eq"]) - len(result["answered_eq"])
        k3.add(subject, "W1: fields under a repeated parent with a direct struct chain, answered", gained)
        for n, s in enumerate(sides):
            for o in s.occ:
                if o.pname in result["repeat_names"]:
                    continue
                c = q4[n].cause(o)
                if c is None or c[0] != "repeated parent":
                    continue
                cw = w1["q4"][n].cause(o)
                if cw is None or cw[0] != "repeated parent":
                    k3.add(subject, "W1: fields Q4 refuses under them with a direct struct chain")

        # K6 enclosing construct
        cb, ca = before.counts(), after.counts()
        ob = {o.pname: o for o in before.occ}
        oa = {o.pname: o for o in after.occ}
        for name in sorted(set(ob) & set(oa)):
            if cb[name] != 1 or ca[name] != 1:
                continue
            x, y = ob[name], oa[name]
            if x.sig != y.sig or x.body != y.body or x.chain == y.chain:
                continue
            if x.parent is None and y.parent is None:
                where = "at file level"
            else:
                ps = [p for p in (x.parent, y.parent) if p is not None]
                compared = len(ps) == 2 and all(cb[p.pname] == 1 and ca[p.pname] == 1 for p in ps) \
                    and q4[0].cause(x.parent) is None and q4[1].cause(y.parent) is None
                where = "under a compared ancestor" if compared else "under a repeated or refused ancestor"
            k6.add(subject, f"chain differs, tokens equal: {where}")
        for n, s in enumerate(sides):
            if not s.populated:
                continue
            for construct in sorted(s.top):
                k6.add(subject, f"{('before', 'after')[n]} files with a top-level {construct}")
            taken = sum(1 for o in s.occ if o.pname not in result["repeat_names"]
                        and (q4[n].cause(o) or ("",))[0] == "file level not plain")
            k6.add(subject, f"{('before', 'after')[n]} fields Q10 takes out", taken)

        # K7 silent revisions
        if not entries:
            ib, sb = file_stream(before) if before.populated else ([], [])
            ia, sa = file_stream(after) if after.populated else ([], [])
            if sb == sa:
                cause = "comments or formatting only"
            else:
                causes = set()
                for i1, i2, j1, j2 in stream_diff(sb, sa):
                    if before.populated:
                        causes |= region_causes(before, ib, i1, i2, status_of)
                    if after.populated:
                        causes |= region_causes(after, ia, j1, j2, status_of)
                causes.discard("compared")
                if not causes:
                    causes = {"other"}
                cause = causes.pop() if len(causes) == 1 else "mixed: " + ", ".join(sorted(causes))
            k7.add(subject, f"silent: {cause}")
            k7_detail[cause] += 1

    out = {
        "pool": meta,
        "receipts": {"pool_sha256": sha(pool_bytes), "lsp_sha256": sha(lsp_bytes),
                     "product_sha256": sha(product_bytes), "cue_sha256": CUE_SHA,
                     "lsp_binary_sha256": native_preflight.LSP_SHA},
        "dialects": {"revisions not compared, native dialect pair": counter(dialect_pairs),
                     ".fathom sides (manifest glob, reader dialect)": {f"{a} / {b}": n for (a, b), n in sorted(fathom_dialects.items())}},
        "K1": k1.table(subjects), "K2 sides": k2.table(subjects), "K2 fields": k2f.table(subjects),
        "K3": k3.table(subjects), "K3 other": counter(k3_other),
        "K4": k4.table(subjects), "K4 ancestors with no descendant entry": k4_ancestor_list,
        "K5": k5.table(subjects), "K5 other": counter(k5_other),
        "K6": k6.table(subjects), "K7": k7.table(subjects),
        "K8": k8.table(subjects),
        "K9 (read from the reader)": k9.table(subjects), "K9 escalated": k9_escalate,
        "K10 (read from the reader)": k10.table(subjects), "K10 escalated": k10_list,
        "K11": k11.table(subjects),
        "K12": k12.table(subjects), "K12 rewritten names": counter(k12_names),
        "K13 (symbols read from the reader)": k13.table(subjects),
        "K14": k14.table(subjects), "K14 listed": k14_list,
    }
    cols = [*subjects, "pooled", "pooled without kubevela"]
    k2f_t = out["K2 fields"]
    out["K2 share"] = {c: {
        "usable fields over native fields": pct(k2f_t[c].get("fields on usable sides", 0), k2f_t[c].get("native fields", 0)) or 0.0,
        "generated skips apart": pct(k2f_t[c].get("fields on usable sides", 0),
                                     k2f_t[c].get("native fields outside generated skips", 0)) or 0.0,
        "generated skips and the lexer gap apart": pct(
            k2f_t[c].get("fields on usable sides", 0),
            k2f_t[c].get("native fields outside generated skips", 0)
            - k2f_t[c].get("fields on unmeasured sides: lexer (native tool gap)", 0)) or 0.0,
    } for c in cols}
    k11_t = out["K11"]
    shares = {}
    for c in cols:
        row = {}
        for label, den in (("", "native field endpoints"),
                           (", generated skips apart", "native field endpoints outside generated skips")):
            d = k11_t[c].get(den, 0)
            row["with equal pairs" + label] = pct(k11_t[c].get("answered with equal pairs", 0), d) or 0.0
            row["without equal pairs" + label] = pct(k11_t[c].get("answered without equal pairs", 0), d) or 0.0
            row["W1, with equal pairs" + label] = pct(k11_t[c].get("W1 answered with equal pairs", 0), d) or 0.0
            row["W1, without equal pairs" + label] = pct(k11_t[c].get("W1 answered without equal pairs", 0), d) or 0.0
        shares[c] = row
    out["K11 share"] = shares
    pooled4 = out["K4"]["pooled"]
    pooled11 = out["K11"]["pooled"]
    inner = pooled4.get("innermost changed pairs", 0)
    revs = pooled4.get("revisions with an innermost changed pair", 0)
    share = pct(pooled11.get("answered with equal pairs", 0), pooled11.get("native field endpoints", 0))
    k4_go = inner >= 300 and revs >= 50
    k11_go = share is not None and share >= 50.0
    out["go_or_stop"] = {"K4 innermost changed pairs": inner, "K4 revisions": revs, "K4 line": k4_go,
                         "K11 answered share with equal pairs (percent)": share, "K11 line": k11_go,
                         "count": "GO" if k4_go and k11_go else "STOP"}
    dest = Path(args.out)
    (dest / "count.json").write_text(json.dumps(out, indent=1, sort_keys=True, ensure_ascii=False) + "\n")
    (dest / "count.md").write_text(render(out, subjects))
    print(json.dumps(out["go_or_stop"], sort_keys=True))


def render(out, subjects):
    """Markdown tables, one per K, rows by measure and columns by subject."""
    cols = [*subjects, "pooled", "pooled without kubevela"]
    lines = []
    for key in sorted(out):
        table = out[key]
        if not isinstance(table, dict) or "pooled" not in table:
            continue
        measures = sorted({m for c in cols for m in table.get(c, {})})
        lines.append(f"### {key}\n")
        lines.append("| Measure | " + " | ".join(cols) + " |")
        lines.append("| --- | " + " | ".join("---:" for _ in cols) + " |")
        for m in measures:
            lines.append(f"| {m} | " + " | ".join(_cell(table.get(c, {}).get(m, 0)) for c in cols) + " |")
        lines.append("")
    return "\n".join(lines)


def _cell(v):
    return f"{v:.2f}" if isinstance(v, float) else f"{v:,}"


def _repeated_ancestor(o, result):
    p = o.parent
    while p is not None:
        if p.pname in result["repeat_names"]:
            return p.pname
        p = p.parent
    return None


if __name__ == "__main__":
    main()
