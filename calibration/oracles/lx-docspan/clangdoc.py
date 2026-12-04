#!/usr/bin/env python3
"""LX-6 doc span truth for C and C++: Clang's own comment attachment (`-fparse-all-comments`).

  python3 clangdoc.py CLANG LANG FILE [FLAG...]                          one JSON document
  python3 clangdoc.py CLANG LANG -root DIR -list PATHS [FLAG...]         JSON lines, one per listed path

LANG is c or c++. The file is parsed alone as the main file with
`-fsyntax-only -fparse-all-comments -Wno-everything -Xclang -ast-dump=json` and the FLAGs (include
directories, defines, -std). -fparse-all-comments makes every comment eligible, so the dump carries, under
each declaration, the FullComment Clang attaches to it (it merges adjacent comments into one, and also
attaches across a blank line, on the declaration's line and a trailing comment of a field).

Each declaration whose name is written in the main file (function, method, constructor, destructor,
conversion, record, enum, enumerator, field, file-scope or static member variable, typedef, alias,
namespace, and the templated declaration of a template), not written by a macro expansion, is
{kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text}: line and col
are the name's (expansion location), lead the earliest of the declaration's own begin, its template's
begin and the begin of each attribute written on it, doc the first and last line of the attached
FullComment's text as Clang gives them (its paragraphs: a /* or */ line that carries no text is not in
it), 0 when none, -1 when Clang attaches a comment whose text range it does not report. Implicit
declarations, declarations inside function bodies, declarations whose name a macro expansion writes
(counted in macro_expanded_skipped: the source shows the macro call, not a declaration) and macro
definitions (not in the AST) are not reported. Only the top-level declarations of the translation unit
whose text mentions the main file (or starts in it) are decoded, so the system headers' share of the
dump is never parsed. Nothing here imports pkg/lang or any reader code.
"""
import bisect
import json
import mmap
import os
import re
import subprocess
import tempfile
import sys

DECLS = {
    "FunctionDecl": "function", "CXXMethodDecl": "method", "CXXConstructorDecl": "constructor",
    "CXXDestructorDecl": "destructor", "CXXConversionDecl": "conversion", "RecordDecl": "record",
    "CXXRecordDecl": "record", "EnumDecl": "enum", "EnumConstantDecl": "enumerator", "FieldDecl": "field",
    "VarDecl": "variable", "TypedefDecl": "typedef", "TypeAliasDecl": "alias", "NamespaceDecl": "namespace",
    "ConceptDecl": "concept",
}
TEMPLATES = {"FunctionTemplateDecl", "ClassTemplateDecl", "TypeAliasTemplateDecl", "VarTemplateDecl"}
SKIP_INNER = {"CompoundStmt", "ParmVarDecl", "CXXTryStmt"}
FILEKEY = b'"file": '
# a top-level declaration of the translation unit is pretty-printed from "\n    {\n" to "\n    }"
TOP, TOPEND = b"\n    {\n", b"\n    }"


class Locs:
    """Clang's JSON elides a location's file (and line) when it equals the last one written, so locations
    are read in document order with the running file. A main-file line comes from the location's byte
    offset (always written) and the main file's newline table, so the elided line is never needed."""

    def __init__(self, main, nl, file=None):
        self.main, self.nl, self.file = main, nl, file

    def bare(self, b):
        if "file" in b:
            self.file = b["file"]
        off = b.get("offset")
        line = bisect.bisect_right(self.nl, off - 1) + 1 if self.file == self.main and off is not None else None
        return (self.file, line, b.get("col"), off, False)

    def loc(self, l):
        """The expansion side of a location (the place the text is in the main file); its last field says
        whether the location is inside a macro expansion."""
        if not l:
            return None
        if "spellingLoc" in l or "expansionLoc" in l:
            s = self.bare(l["spellingLoc"]) if "spellingLoc" in l else None
            e = self.bare(l["expansionLoc"]) if "expansionLoc" in l else None
            r = e or s
            return (r[0], r[1], r[2], r[3], True)
        if "offset" in l:
            return self.bare(l)
        return None


def read_own(node, locs):
    """Read a node's own locations in document order: loc, range, then any other location-bearing key
    before inner. Returns (loc, begin, end)."""
    loc = begin = end = None
    for k, v in node.items():
        if k == "inner":
            break
        if k == "loc":
            loc = locs.loc(v)
        elif k == "range":
            begin, end = locs.loc((v or {}).get("begin")), locs.loc((v or {}).get("end"))
        elif isinstance(v, (dict, list)):
            skip_locations(v, locs)
    return loc, begin, end


def collect(node, locs, main, out, wrapper=None):
    """Walk node in document order (the order its locations were written)."""
    kind = node.get("kind", "")
    loc, begin, end = read_own(node, locs)
    rec = None
    if kind in DECLS and not node.get("isImplicit") and node.get("name") and loc and loc[0] == main and loc[4]:
        out.append(None)  # a declaration a macro expansion writes: counted, not reported
    elif kind in DECLS and not node.get("isImplicit") and node.get("name") and loc and loc[0] == main:
        if not (kind in ("RecordDecl", "CXXRecordDecl") and node.get("tagUsed") is None):
            k = DECLS[kind]
            if k == "record":
                k = node.get("tagUsed", "struct")
            rec = {"kind": k, "name": node["name"], "line": loc[1], "col": loc[2],
                   "end_line": end[1] if end and end[0] == main else loc[1], "lead": [], "doc": None,
                   "begin_off": begin[3] if begin and begin[0] == main else None,
                   "end_off": end[3] if end and end[0] == main else None,
                   "defined": defined(node, kind)}
            for b in (begin, wrapper):
                if b and b[0] == main:
                    rec["lead"].append((b[1], b[2]))
    tmpl = begin if kind in TEMPLATES else None
    comment = None
    pattern = False
    for c in node.get("inner", []) or []:
        ck = c.get("kind", "")
        if kind in TEMPLATES and ck.endswith("Decl") and not ck.startswith("Template") and \
                ck != "NonTypeTemplateParmDecl":
            # A template's first declaration is its pattern; the rest are instantiations at the pattern's
            # locations (one copy per use), never source declarations.
            if pattern:
                skip_locations(c, locs)
                continue
            pattern = True
        if ck in SKIP_INNER or (ck.endswith("Stmt") and ck != "DeclStmt") or ck.endswith("Expr"):
            skip_locations(c, locs)
            continue
        if ck == "FullComment":
            _, b, e = read_own(c, locs)
            skip_locations(c.get("inner", []), locs)
            comment = (b[1] if b and b[0] == main else -1, e[1] if e and e[0] == main else -1)
            continue
        if ck.endswith("Attr"):
            _, b, _ = read_own(c, locs)
            skip_locations(c.get("inner", []), locs)
            if rec is not None and b and b[0] == main and not c.get("inherited") and not c.get("implicit"):
                rec["lead"].append((b[1], b[2]))
            continue
        inner = collect(c, locs, main, out, tmpl or None)
        if kind in TEMPLATES and inner is not None and comment is not None and inner["doc"] is None:
            inner["doc"] = comment
    if rec is not None:
        if comment is not None:
            rec["doc"] = comment
        out.append(rec)
    if kind in TEMPLATES and comment is not None:
        for r in out[::-1]:
            if r is not None and r["doc"] is None and wrapper_matches(r, begin):
                r["doc"] = comment
                break
    return rec


def defined(node, kind):
    """Whether a declaration is a definition: a record with completeDefinition, an enum with enumerators
    (or an empty body), anything else is its own definition for this purpose."""
    if kind in ("RecordDecl", "CXXRecordDecl"):
        return bool(node.get("completeDefinition"))
    if kind == "EnumDecl":
        return any(c.get("kind") == "EnumConstantDecl" for c in node.get("inner", []) or [])
    return True


def inside_another(r, recs):
    """A tag declaration with no definition whose range lies inside another declaration's range is the
    elaborated `struct X` of a field's, parameter's, return or typedef'd type: Clang makes it a
    declaration, the source has none, so it is not reported."""
    if r["defined"] or r["kind"] not in ("struct", "union", "class", "enum") or r["begin_off"] is None:
        return False
    for o in recs:
        if o is None or o is r or o["begin_off"] is None or o["end_off"] is None or r["end_off"] is None:
            continue
        if o["begin_off"] <= r["begin_off"] and r["end_off"] <= o["end_off"] and \
                (o["begin_off"], o["end_off"]) != (r["begin_off"], r["end_off"]):
            return True
    return False


def wrapper_matches(r, begin):
    return begin is not None and (begin[1], begin[2]) in r["lead"]


def skip_locations(node, locs):
    """Read a subtree's locations in order without collecting anything from it."""
    stack = [node]
    while stack:
        n = stack.pop()
        if isinstance(n, dict):
            if "offset" in n:
                locs.bare(n)
                continue
            if "spellingLoc" in n or "expansionLoc" in n:
                locs.loc(n)
                continue
            stack.extend(reversed(list(n.values())))
        elif isinstance(n, list):
            stack.extend(reversed(n))


def file_key(data, q):
    """Whether the `"file": ` key at q is a location's (not an includedFrom object's)."""
    k = q
    while k > 0 and data[k - 1:k] in (b" ", b"\n"):
        k -= 1
    return data[max(0, k - 17):k] != b'"includedFrom": {'


def file_before(data, pos):
    """The file of the last location written before pos (the running file there), or None."""
    q = data.rfind(FILEKEY, 0, pos)
    while q >= 0 and not file_key(data, q):
        q = data.rfind(FILEKEY, 0, q)
    if q < 0:
        return None
    e = data.find(b'"', q + len(FILEKEY) + 1)
    while data[e - 1:e] == b"\\":
        e = data.find(b'"', e + 1)
    return json.loads(data[q + len(FILEKEY):e + 1])


def main_decls(data, path):
    """Decode only the top-level declarations of the translation unit that are in the main file: those that
    write the main file's name in a location, or start while it is the running file (the file of the last
    location written before them)."""
    with open(path, "rb") as f:
        src = f.read()
    nl = [i for i, c in enumerate(src) if c == 10]
    main = os.path.basename(path)
    mainq = FILEKEY + json.dumps(main).encode()
    starts = set()
    def next_main(p):
        p = data.find(mainq, p)
        while p >= 0 and not file_key(data, p):
            p = data.find(mainq, p + 1)
        return p

    # Each chunk is visited once: a giant chunk (a test body) can name the main file and a header thousands
    # of times, so the scan moves forward from chunk end to chunk end and never searches back over one twice.
    pos = next_main(0)
    while pos >= 0:
        c, covered = data.rfind(TOP, 0, pos), pos + 1
        while c >= 0:
            starts.add(c)
            e = data.find(TOPEND, c + 1)
            covered = e + len(TOPEND) if e >= 0 else len(data)
            if file_before(data, covered) != main:
                break
            c = data.find(TOP, covered)  # the next chunk starts while the main file is the running file
        pos = next_main(covered)
    recs = []
    for start in sorted(starts):
        end = data.find(TOPEND, start + 1)
        if end < 0:
            break
        try:
            node = json.loads(data[start:end + len(TOPEND)])
        except ValueError as e:
            raise ValueError("json: %s" % e)
        collect(node, Locs(main, nl, file_before(data, start)), main, recs)
    return recs


def doc(clang, lang, path, rel, flags):
    out = {"tool": "clang", "version": "", "path": rel, "decls": [], "error": ""}
    v = subprocess.run([clang, "--version"], capture_output=True, text=True).stdout.split("\n")[0]
    m = re.search(r"clang version (\S+)(?: \((\S+)\))?", v)
    out["version"] = (m.group(1) + ("+" + m.group(2) if m.group(2) else "")) if m else v
    cmd = [clang, "-x", lang, "-fsyntax-only", "-fparse-all-comments", "-Wno-everything", "-ferror-limit=0",
           "-Xclang", "-ast-dump=json"] + flags + [os.path.basename(path)]
    # The dump of a translation unit that includes a large header runs to a gigabyte, so it goes to an
    # unnamed temporary file (under $TMPDIR) and is searched in place, never decoded whole.
    with tempfile.TemporaryFile() as tmp:
        p = subprocess.run(cmd, cwd=os.path.dirname(os.path.abspath(path)), stdout=tmp, stderr=subprocess.PIPE)
        errs = p.stderr.decode("utf-8", "replace").count("error:")
        if errs:
            out["error"] = "clang: %d errors" % errs
        if os.fstat(tmp.fileno()).st_size == 0:
            out["error"] = (out["error"] + "; " if out["error"] else "") + "clang: no output"
            return out
        with mmap.mmap(tmp.fileno(), 0, access=mmap.ACCESS_READ) as data:
            try:
                recs = main_decls(data, path)
            except ValueError as e:
                out["error"] = (out["error"] + "; " if out["error"] else "") + str(e)
                return out
    out["macro_expanded_skipped"] = sum(1 for r in recs if r is None)
    recs = [r for r in recs if r is not None]
    kept = [r for r in recs if not inside_another(r, recs)]
    out["elaborated_tag_skipped"] = len(recs) - len(kept)
    recs = kept
    for r in recs:
        lead = min(r["lead"] + [(r["line"], r["col"])])
        d = {"kind": r["kind"], "name": r["name"], "line": r["line"], "col": r["col"], "end_line": r["end_line"],
             "lead_line": lead[0], "lead_col": lead[1], "doc_line": 0, "doc_end_line": 0}
        if r["doc"] is not None:
            d["doc_line"], d["doc_end_line"] = r["doc"]
            if d["doc_line"] < 0 or d["doc_end_line"] < 0:
                d["doc_line"] = d["doc_end_line"] = -1
        out["decls"].append(d)
    out["decls"].sort(key=lambda d: (d["line"], d["col"], d["name"], d["kind"]))
    return out


def main(argv):
    if len(argv) >= 4 and argv[3] != "-root":
        print(json.dumps(doc(argv[1], argv[2], argv[3], argv[3], argv[4:]), indent=1))
        return 0
    if len(argv) >= 7 and argv[3] == "-root" and argv[5] == "-list":
        with open(argv[6]) as f:
            for rel in f.read().split("\n"):
                if rel:
                    print(json.dumps(doc(argv[1], argv[2], os.path.join(argv[4], rel), rel, argv[7:]),
                                     sort_keys=True), flush=True)
        return 0
    sys.stderr.write(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
