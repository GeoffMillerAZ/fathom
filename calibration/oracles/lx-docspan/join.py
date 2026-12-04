#!/usr/bin/env python3
"""Join one filtered native doc-span document with the library's symbols into the LX-6 label file of a
fixture: labels.py (the Go join) generalised to the eight tree-sitter dialects.

  python3 join.py DIALECT FILTERED.json EXTRACT.json SHAPES.json > shapes.<ext>.docspan.json

FILTERED.json: a native tool's output passed through filter.py. EXTRACT.json: `fathom-lang extract
FIXTURE` (run on fixtures only, never on a pool). SHAPES.json: hand written,
{"shapes": {"<key>@<line>": shape}, "hand": {"<key>@<line>": {"doc_line", "doc_end_line", "why"}}}.

Every library symbol joins one native declaration (same line, its last name segment, a native kind the
symbol's kind admits: KINDS) and takes the filter's rule span, truth native:<tool>@<version>; or, when the
native tool reports no such declaration (a module symbol, a macro, an import, a Python class variable),
it must be in "hand", truth hand-labelled, with the reason. Every symbol needs one shape. Anything else
fails. The record is {key, line, doc_line, doc_end_line, shape, truth}.

grade() is the pool side (F3): it grades reader output against the frozen in-scope population that
census.py freeze writes from native output alone. The population is the denominator: a selected file the
reader output lacks, or an expected declaration no reader symbol joins, is a shortfall; a file the reader
skips with a typed reason is inconclusive coverage; neither removes a positive. Reader symbols that join
no expected declaration are outside the native scope (counted by kind), except NEVER_BINDS kinds, graded
as label 0. Each reader symbol credits at most one positive (pair): a positive is bound only when it is
paired with its own symbol carrying its label. Each label clears at most one reader span (K412): a row,
a 0 label too, that only a symbol carrying another row's non-zero label can take makes that symbol a
wrong binding. A c or cpp .h file the reader reads as c, cpp or objective-c
(ROUTES) joins with that dialect's kinds and is disclosed; any other route is rejected and disclosed
as misrouted, and every positive of the file is a misrouted-<dialect> shortfall. Every positive is bound,
a shortfall, inconclusive or explained by a wrong binding, or grade() refuses. A reader record or population row whose comparison fields are not of
their contract type (an int is never a float or a bool) refuses (Malformed) before anything is graded.
"""
import json
import sys

import filter as rule

# library source kind -> native kinds (pyast, clangdoc, tsdoc, JavaDocDump, RoslynDocDump, rustast)
KINDS = {
    "c": {"CFunc": {"function"}, "CStruct": {"struct"}, "CUnion": {"union"}, "CEnum": {"enum"},
          "CTypedef": {"typedef"}, "CField": {"field"}, "CEnumerator": {"enumerator"},
          "CVariable": {"variable"}},
    "cpp": {"CppFunc": {"function", "method", "constructor", "destructor", "conversion"},
            "CppClass": {"class"}, "CppStruct": {"struct"}, "CppUnion": {"union"}, "CppEnum": {"enum"},
            "CppTypedef": {"typedef", "alias"}, "CppField": {"field"}, "CppEnumerator": {"enumerator"},
            "CppVariable": {"variable"}, "CppNamespace": {"namespace"}},
    "java": {"JavaClass": {"class"}, "JavaInterface": {"interface"}, "JavaEnum": {"enum"},
             "JavaRecord": {"record"}, "JavaAnnotation": {"annotation"},
             "JavaMethod": {"method", "constructor", "compactConstructor", "annotationMember"},
             "JavaField": {"field"}},
    "csharp": {"CSharpNamespace": {"namespace"}, "CSharpClass": {"class", "record"},
               "CSharpInterface": {"interface"}, "CSharpStruct": {"struct", "recordStruct"},
               "CSharpEnum": {"enum"},
               "CSharpMethod": {"method", "constructor", "destructor", "operator", "conversionOperator"},
               "CSharpProperty": {"property"}, "CSharpField": {"field"}, "CSharpEvent": {"event"},
               "CSharpEnumMember": {"enumMember"}, "CSharpDelegate": {"delegate"},
               "CSharpIndexer": {"indexer"}},
    "rust": {"RustFn": {"function"}, "RustStruct": {"struct"}, "RustEnum": {"enum"}, "RustUnion": {"union"},
             "RustVariant": {"variant"}, "RustField": {"field"}, "RustAssocConst": {"assoc_const"},
             "RustAssocType": {"assoc_type"}, "RustTrait": {"trait"}, "RustImpl": {"impl"},
             "RustMod": {"mod"}, "RustTypeAlias": {"type_alias"}, "RustConst": {"const"},
             "RustStatic": {"static"}, "RustMacro": {"macro"}},
    "python": {"PythonModule": {"module"}, "PythonClass": {"class"}, "PythonFunc": {"function"}},
}
_JS = {"JSFunc": {"FunctionDeclaration", "VariableDeclaration"}, "JSClass": {"ClassDeclaration"},
       "JSMethod": {"MethodDeclaration", "MethodSignature", "Constructor", "GetAccessor", "SetAccessor"},
       "JSField": {"PropertyDeclaration", "PropertySignature", "EnumMember"},
       "JSConst": {"VariableDeclaration"}, "JSComponent": {"FunctionDeclaration", "VariableDeclaration"},
       "JSHook": {"FunctionDeclaration", "VariableDeclaration"}, "JSClassComponent": {"ClassDeclaration"},
       "JSProp": {"PropertySignature"}, "TSInterface": {"InterfaceDeclaration"},
       "TSType": {"TypeAliasDeclaration"}, "TSEnum": {"EnumDeclaration"}}
KINDS["javascript"] = KINDS["typescript"] = _JS


def last(name):
    return name.replace("::", ".").split(".")[-1]


# Library kinds whose rule never binds and that no native tool reports: graded as label 0 when they join
# nothing, so any non-zero reader span on them is a wrong binding.
NEVER_BINDS = {"python": {"PythonVar", "PythonField", "PythonTypeAlias"}, "javascript": {"JSModule"},
               "typescript": {"JSModule"}, "cpp": {"CppModule"}}
# population decl row: [line, col, lead_line, kind, name, label_line, label_end_line, raw_line, raw_end_line,
# shape] (census.py freeze)
LINE, COL, LEAD, KIND, NAME, LB, LE, RB, RE, SHAPE = range(10)
FORMS = ("///", "//!", "//", "/**", "/*!", "/*", "#", '"""', "'''")
# Q5: the reader picks a .h file's dialect by its content. Only a c or cpp pool's .h header read as c, cpp
# or objective-c joins with the routed dialect's kinds (objective-c is outside KINDS: it admits nothing).
ROUTES = {"c": ("cpp", "objective-c"), "cpp": ("c", "objective-c")}


class Malformed(ValueError):
    """A reader record or a population row that breaks its contract (F3)."""


def is_int(v):
    return type(v) is int  # never a bool, never a float


def check_pair(a, b, what):
    """A doc span: (0, 0) or 1 <= a <= b, both ints."""
    if not (is_int(a) and is_int(b)) or ((a, b) != (0, 0) and not 1 <= a <= b):
        raise Malformed("%s is not (0, 0) or an int span: %r" % (what, (a, b)))


def check_symbol(s):
    """A pkg/lang Symbol as fathom-lang extract prints it: key, name and kind strings, line an int >= 1, and
    doc_line, doc_end_line (omitempty) both absent (0, 0) or both present as a doc span."""
    if not isinstance(s, dict):
        raise Malformed("symbol is not a record: %r" % (s,))
    for k in ("key", "name", "kind"):
        if not isinstance(s.get(k), str):
            raise Malformed("symbol %s is not a string: %r" % (k, s.get(k)))
    if not is_int(s.get("line")) or s["line"] < 1:
        raise Malformed("symbol line is not an int >= 1: %r" % (s.get("line"),))
    has = ("doc_line" in s, "doc_end_line" in s)
    if has == (True, True):
        check_pair(s["doc_line"], s["doc_end_line"], "symbol doc span")
    elif has != (False, False):
        raise Malformed("symbol has one of doc_line and doc_end_line")


def check_record(rec):
    """A file record of fathom-lang extract: path a string, error a string, result a record unless the
    error is set (then it may be null), its dialect and skipped strings (dialect non-empty on a read result),
    incomplete a bool, symbols a list (or null) of Symbols."""
    if not isinstance(rec, dict) or not isinstance(rec.get("path"), str):
        raise Malformed("reader record is not a record with a path")
    err, res = rec.get("error", ""), rec.get("result")
    if not isinstance(err, str):
        raise Malformed("%s: error is not a string" % rec["path"])
    if res is None and err:
        return
    if not isinstance(res, dict):
        raise Malformed("%s: result is not a record" % rec["path"])
    for k, t in (("dialect", str), ("skipped", str), ("incomplete", bool)):
        if k in res and type(res[k]) is not t:
            raise Malformed("%s: result %s is not a %s" % (rec["path"], k, t.__name__))
    # A read result names the dialect that read it: the reader leaves dialect empty only when nothing
    # answered (a typed skip, or an error). An empty or absent dialect on a read result is no route at all,
    # so it is refused rather than graded with the pool dialect's kinds (FIX 3).
    if not err and not res.get("skipped") and not res.get("dialect"):
        raise Malformed("%s: a read result names no dialect" % rec["path"])
    syms = res.get("symbols")
    if syms is not None and not isinstance(syms, list):
        raise Malformed("%s: symbols is not a list" % rec["path"])
    for x in syms or ():
        try:
            check_symbol(x)
        except Malformed as e:
            raise Malformed("%s: %s" % (rec["path"], e))


def check_file(f):
    """A population file record: subject and path strings, native_error a bool, decls rows of ints and
    strings in the freeze layout (line and column at least 1), the label and the raw span doc spans."""
    if not (isinstance(f, dict) and isinstance(f.get("subject"), str) and isinstance(f.get("path"), str)
            and type(f.get("native_error")) is bool and isinstance(f.get("decls"), list)):
        raise Malformed("population file record breaks its layout")
    for r in f["decls"]:
        if not (isinstance(r, list) and len(r) == 10 and all(is_int(r[i]) for i in (LINE, COL, LEAD, LB, LE, RB, RE))
                and all(isinstance(r[i], str) for i in (KIND, NAME, SHAPE)) and r[LINE] >= 1 and r[COL] >= 1):
            raise Malformed("%s: population row breaks its layout: %r" % (f["path"], r))
        check_pair(r[LB], r[LE], "%s: population label" % f["path"])
        check_pair(r[RB], r[RE], "%s: population raw span" % f["path"])


def admits(dialect, row, sym):
    """Whether reader symbol sym joins the frozen native decl row: same line, a native kind its kind
    admits in the reader's dialect (KINDS; a dialect outside KINDS admits nothing), the same last name
    segment (an impl or a module needs no name)."""
    return (sym.get("line") == row[LINE] and row[KIND] in KINDS.get(dialect, {}).get(sym.get("kind"), ())
            and (row[NAME] == last(sym.get("name", "")) or row[KIND] in ("impl", "module")))


def span(sym):
    return (sym.get("doc_line", 0), sym.get("doc_end_line", 0))


def pair(pos, edges, start=None):
    """One credit per occurrence: a maximum matching of rows (row indices, in row order) to reader symbols,
    where edges[i] lists the symbols row i may take (in symbol order), extending the matching start
    ({row: symbol}, a sub-matching of edges). A row takes its first free symbol, else an augmenting path
    reassigns one, so no row is left unpaired while a reassignment would pair it; an augmenting path never
    unpairs a row or a symbol. Returns {row: symbol}."""
    owner = {j: i for i, j in (start or {}).items()}

    def augment(i, seen):
        for j in edges[i]:
            if j not in owner and j not in seen:
                owner[j] = i
                return True
        for j in edges[i]:
            if j in seen:
                continue
            seen.add(j)
            if augment(owner[j], seen):
                owner[j] = i
                return True
        return False
    for i in pos:
        if i not in owner.values():
            augment(i, set())
    return {i: j for j, i in owner.items()}


def form(src, row):
    """The opening form of the label's first comment line, from the source bytes, or "?" without them."""
    if src is None:
        return "?"
    lines = rule.split_lines(src)
    text = lines[row[LB] - 1].strip() if 0 < row[LB] <= len(lines) else ""
    text = text.lstrip("rRbBuUfF")
    return next((f for f in FORMS if text.startswith(f)), "?")


def shortfall_shape(cause, row, src, incomplete=False, routed=""):
    """The mechanical shortfall shape: cause, native kind, lead-above-name, multi-line-run, the opening
    form, nested, incomplete-read, routed-<dialect> (a .h the reader read as another dialect, ROUTES) or
    misrouted-<dialect> (any other route, passed as "!<dialect>")."""
    parts = [cause, row[KIND]]
    if row[LEAD] < row[LINE]:
        parts.append("lead-above-name")
    if row[LE] > row[LB]:
        parts.append("multi-line-run")
    parts.append(form(src, row))
    if row[COL] > 1:
        parts.append("nested")
    if incomplete:
        parts.append("incomplete-read")
    if routed:
        parts.append("misrouted-" + routed[1:] if routed.startswith("!") else "routed-" + routed)
    return ":".join(parts)


def empty_metrics():
    return {"files": 0, "files_read": 0, "files_missing": 0, "files_read_error": 0, "files_skipped": {},
            "files_incomplete": 0, "files_routed": {}, "routed_would_bind": {}, "routed_bound": {},
            "routed_shortfall": {}, "files_misrouted": {}, "misrouted_would_bind": {}, "expected": 0,
            "would_bind": 0, "bound": 0, "shortfall": 0, "wrong_positive": 0,
            "shortfall_shapes": {}, "inconclusive": 0, "inconclusive_reasons": {}, "wrong": [],
            "none_correct": 0, "unread_none": 0, "missing_none": 0, "outside_scope": {},
            "outside_scope_nonzero": 0, "never_binds_joined": 0, "ambiguous": [], "ambiguous_positives": 0,
            "ambiguous_bound": 0, "joined_unique": 0,
            "raw_agree": 0, "filtered_agree": 0, "subjects": {}, "subjects_inconclusive": {}}


def bump(m, key, k, n=1):
    m[key][k] = m[key].get(k, 0) + n


def grade_file(dialect, f, rec, src, m):
    """Grade one selected file of the frozen population against its reader record (None when the reader
    output has none). The denominator is the population's rows: a missing file or symbol is a shortfall,
    a typed skip is inconclusive coverage, never a removed positive."""
    rows, subj = f["decls"], f["subject"]
    m["files"] += 1
    m["expected"] += len(rows)
    pos = [r for r in rows if r[LB] != 0]
    m["would_bind"] += len(pos)
    bump(m, "subjects", subj, len(pos))
    if rec is None or rec.get("error"):
        cause = "missing-file" if rec is None else "read-error"
        m["files_missing" if rec is None else "files_read_error"] += 1
        for r in pos:
            m["shortfall"] += 1
            bump(m, "shortfall_shapes", shortfall_shape(cause, r, src))
        m["unread_none"] += len(rows) - len(pos)
        return
    res = rec.get("result") or {}
    if res.get("skipped"):
        bump(m, "files_skipped", res["skipped"])
        m["inconclusive"] += len(pos)
        bump(m, "subjects_inconclusive", subj, len(pos))
        if pos:
            bump(m, "inconclusive_reasons", res["skipped"], len(pos))
        m["unread_none"] += len(rows) - len(pos)
        return
    m["files_read"] += 1
    incomplete = bool(res.get("incomplete"))
    m["files_incomplete"] += incomplete
    # The reader picks a .h file's dialect by its content (c, cpp, objective-c). A c or cpp .h read as
    # another of those joins with that dialect's kinds (KINDS, ROUTES) and is disclosed. Any other route is
    # rejected: the file is not graded, every positive is a misrouted-<dialect> shortfall and W is unchanged.
    # The pool dialect's kinds never credit a record whose route was rejected (FIX 3).
    rd = res.get("dialect") or dialect
    routed = ""
    if rd != dialect:
        if f["path"].endswith(".h") and rd in ROUTES.get(dialect, ()):
            routed = rd
            bump(m, "files_routed", rd)
            bump(m, "routed_would_bind", rd, len(pos))
        else:
            bump(m, "files_misrouted", rd)
            bump(m, "misrouted_would_bind", rd, len(pos))
            for r in pos:
                m["shortfall"] += 1
                bump(m, "shortfall_shapes", shortfall_shape("misrouted", r, src, incomplete, "!" + rd))
            m["unread_none"] += len(rows) - len(pos)
            return
    before = (m["bound"], m["shortfall"])
    syms = res.get("symbols") or []
    # components of the row-symbol join graph
    parent = list(range(len(rows) + len(syms)))

    def find(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i
    cands = [[] for _ in rows]
    scands = [[] for _ in syms]
    at = {}
    for i, r in enumerate(rows):
        at.setdefault(r[LINE], []).append(i)
    for j, s in enumerate(syms):
        for i in at.get(s.get("line"), ()):
            r = rows[i]
            if admits(rd, r, s):
                cands[i].append(j)
                scands[j].append(i)
                parent[find(i)] = find(len(rows) + j)
    comps = {}
    for i in range(len(rows)):
        comps.setdefault(find(i), ([], []))[0].append(i)
    for j in range(len(syms)):
        comps.setdefault(find(len(rows) + j), ([], []))[1].append(j)
    lines = None
    for key in sorted(comps, key=lambda k: (sorted(comps[k][0]), sorted(comps[k][1]))):
        ri, sj = comps[key]
        if not sj:
            for i in ri:
                r = rows[i]
                if r[LB]:
                    m["shortfall"] += 1
                    bump(m, "shortfall_shapes", shortfall_shape("missing-symbol", r, src, incomplete, routed))
                else:
                    m["missing_none"] += 1
            continue
        if not ri:
            for j in sj:
                s = syms[j]
                if s.get("kind") in NEVER_BINDS.get(rd, ()):
                    m["never_binds_joined"] += 1
                    if span(s) != (0, 0):
                        m["wrong"].append({"subject": subj, "path": f["path"], "line": s.get("line"),
                                           "key": s.get("key"), "label": [0, 0], "reader": list(span(s))})
                else:
                    bump(m, "outside_scope", s.get("kind", "?"))
                    m["outside_scope_nonzero"] += span(s) != (0, 0)
            continue
        wrong = set()
        for j in sj:
            s, labels = syms[j], {(rows[i][LB], rows[i][LE]) for i in scands[j]}
            if span(s) != (0, 0) and span(s) not in labels:
                wrong.add(j)
                m["wrong"].append({"subject": subj, "path": f["path"], "line": s.get("line"), "key": s.get("key"),
                                   "label": sorted(labels)[0] if len(labels) == 1 else sorted(labels),
                                   "reader": list(span(s))})
        # K412: one label clears one span. Every row (a 0 label too) is matched to a symbol carrying its label
        # or 0 (an unbound positive is a shortfall, not wrong); the matching is then extended over every join.
        # A row only a symbol with another row's non-zero label can take is that symbol's occurrence, a wrong
        # binding. The extension grows only when the first matching is short, which is independent of which
        # maximum matching is found; a duplicate symbol carrying its row's label leaves no row for it.
        ro = sorted(ri)
        ok = pair(ro, {i: [j for j in cands[i] if j not in wrong
                           and span(syms[j]) in ((rows[i][LB], rows[i][LE]), (0, 0))] for i in ro})
        full = pair(ro, {i: [j for j in cands[i] if j not in wrong] for i in ro}, ok)
        for i, j in sorted(full.items()):
            r, s = rows[i], syms[j]
            if span(s) not in ((r[LB], r[LE]), (0, 0)):
                wrong.add(j)
                m["wrong"].append({"subject": subj, "path": f["path"], "line": s.get("line"), "key": s.get("key"),
                                   "label": [r[LB], r[LE]], "reader": list(span(s))})
        # one credit per occurrence: a positive binds only paired with its own symbol carrying its label
        pos_ri = [i for i in sorted(ri) if rows[i][LB]]
        paired = pair(pos_ri, {i: [j for j in cands[i] if span(syms[j]) == (rows[i][LB], rows[i][LE])]
                               for i in pos_ri})
        if len(ri) > 1 or len(sj) > 1:
            # the ambiguity census, for the adjudication: rows and symbols in component order, and the pairs
            ro, so = sorted(ri), sorted(sj)
            m["ambiguous"].append({"subject": subj, "path": f["path"], "rows": [rows[i][:7] for i in ro],
                                   "reader": [[syms[j].get("key"), list(span(syms[j]))] for j in so],
                                   "pairs": sorted([ro.index(i), so.index(j)] for i, j in paired.items())})
            m["ambiguous_positives"] += len(pos_ri)
            m["ambiguous_bound"] += len(paired)
        for i in ri:
            r, got = rows[i], [span(syms[j]) for j in cands[i]]
            if len(ri) == 1 and len(sj) == 1:
                m["joined_unique"] += 1
                R = got[0]
                m["filtered_agree"] += R == (r[LB], r[LE])
                if dialect in ("c", "cpp") and src is not None and R[0] > 0 and r[RB] > 0:
                    if lines is None:
                        lines = rule.split_lines(src)
                    m["raw_agree"] += rule.raw_agrees(lines, (r[RB], r[RE]), R)
                else:
                    m["raw_agree"] += R == (r[RB], r[RE])
            if r[LB]:
                if i in paired:
                    m["bound"] += 1
                elif any(j in wrong for j in cands[i]):
                    m["wrong_positive"] += 1  # explained by a wrong binding, listed above
                else:
                    # every candidate is 0, or (ambiguous) carries another row's label or credits another row
                    cause = "unbound" if all(g == (0, 0) for g in got) else "ambiguous-unbound"
                    m["shortfall"] += 1
                    bump(m, "shortfall_shapes", shortfall_shape(cause, r, src, incomplete, routed))
            elif all(g == (0, 0) for g in got):
                m["none_correct"] += 1
    if routed and not routed.startswith("!"):
        bump(m, "routed_bound", routed, m["bound"] - before[0])
        bump(m, "routed_shortfall", routed, m["shortfall"] - before[1])


def verdict(m):
    """The bars: FAIL on any wrong binding; UNMEASURED when the frozen would-bind (or its conclusive part)
    is under 200 or held by fewer than 3 subjects; PROVEN with no shortfall and no inconclusive coverage;
    PARTIAL otherwise."""
    if m["wrong"]:
        return "FAIL"
    if m["would_bind"] < 200 or sum(1 for n in m["subjects"].values() if n > 0) < 3:
        return "UNMEASURED"
    conclusive = {k: v - m["subjects_inconclusive"].get(k, 0) for k, v in m["subjects"].items()}
    if m["would_bind"] - m["inconclusive"] < 200 or sum(1 for n in conclusive.values() if n > 0) < 3:
        return "UNMEASURED"
    if m["shortfall"] == 0 and m["inconclusive"] == 0:
        return "PROVEN"
    return "PARTIAL"


def grade(dialect, files, got, source=None):
    """Grade a dialect's frozen population (files: the population's file records) against reader records
    (got: {(subject, path): extract file record}). Every count is split all / clean (files the native tool
    read without error); c and cpp also need the clean files PROVEN for a PROVEN verdict. Every population
    row and reader record is checked first (Malformed)."""
    for f in files:
        check_file(f)
    for rec in got.values():
        check_record(rec)
    out = {"all": empty_metrics(), "clean": empty_metrics()}
    for f in files:
        src = source(f["subject"], f["path"]) if source else None
        rec = got.get((f["subject"], f["path"]))
        grade_file(dialect, f, rec, src, out["all"])
        if not f.get("native_error"):
            grade_file(dialect, f, rec, src, out["clean"])
    for m in out.values():
        if m["bound"] + m["shortfall"] + m["inconclusive"] + m["wrong_positive"] != m["would_bind"]:
            raise AssertionError("a positive is not accounted for: %d bound + %d shortfall + %d inconclusive "
                                 "+ %d wrong != %d would-bind" % (m["bound"], m["shortfall"], m["inconclusive"],
                                                                 m["wrong_positive"], m["would_bind"]))
        m["share"] = "%d/%d" % (m["bound"], m["would_bind"])
        m["verdict"] = verdict(m)
    v = out["all"]["verdict"]
    if dialect in ("c", "cpp") and v == "PROVEN" and out["clean"]["verdict"] != "PROVEN":
        v = "UNMEASURED"
    out["verdict"] = v
    return out


def main(argv):
    if len(argv) != 5:
        sys.stderr.write(__doc__)
        return 2
    dialect = argv[1]
    native = json.load(open(argv[2]))
    symbols = json.load(open(argv[3]))["files"][0]["result"]["symbols"]
    spec = json.load(open(argv[4]))
    shapes, hand = spec["shapes"], spec.get("hand", {})
    truth = "native:%s@%s" % (native["tool"], native["version"])
    kinds = KINDS[dialect]
    out, used = [], set()
    for s in symbols:
        sid = "%s@%d" % (s["key"], s["line"])
        if sid not in shapes:
            sys.exit("symbol %s has no shape" % sid)
        admit = kinds.get(s["kind"], set())
        m = [i for i, d in enumerate(native["decls"]) if d["line"] == s["line"] and d["kind"] in admit
             and (d["name"] == last(s["name"]) or d["kind"] in ("impl", "module"))]
        rec = {"key": s["key"], "line": s["line"], "shape": shapes[sid]}
        if len(m) == 1 and sid not in hand:
            d = native["decls"][m[0]]
            if m[0] in used:
                sys.exit("symbol %s: native declaration joined twice" % sid)
            used.add(m[0])
            rec.update(doc_line=d["rule_doc_line"], doc_end_line=d["rule_doc_end_line"], truth=truth)
        elif not m and sid in hand:
            rec.update(doc_line=hand[sid]["doc_line"], doc_end_line=hand[sid]["doc_end_line"],
                       truth="hand-labelled")
        else:
            sys.exit("symbol %s %s: %d native declarations%s" % (sid, s["kind"], len(m),
                                                                 " (and a hand label)" if sid in hand else ""))
        out.append(rec)
    out = [{k: r[k] for k in ("key", "line", "doc_line", "doc_end_line", "shape", "truth")} for r in out]
    out.sort(key=lambda r: (r["line"], r["key"]))
    json.dump(out, sys.stdout, indent=1)
    print()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
