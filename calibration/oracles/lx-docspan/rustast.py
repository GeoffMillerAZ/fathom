#!/usr/bin/env python3
"""LX-6 doc span truth for Rust: rustc's own parse, the pre-expansion AST (`-Zunpretty=ast-tree`).

  python3 rustast.py RUSTC FILE.rs                      one JSON document
  python3 rustast.py RUSTC -root DIR -list PATHS        JSON lines, one per listed path

RUSTC is the pinned rustc; `-Z` options on a stable rustc need RUSTC_BOOTSTRAP=1, which this sets for the
child process only. The file is parsed alone (`mod x;` is not followed before expansion) with the edition
of its nearest Cargo.toml (2021 when none says). In rustc a doc comment is an attribute with a span, so
the output carries positions:

Each item (fn, struct, enum, union, trait, impl, mod, type, const, static, macro_rules, and the fn,
const and type items of traits and impls), struct field and enum variant is
{kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text,
prefix_doc_line}. line and col are the item's own span start (after its attributes: the visibility or
keyword, which is the name's line in every fixture shape; rustc's Debug output prints no ident span), lead
the earliest of that and its non-doc attributes (#[...] and #[doc = ...]), doc the outer doc comments
(/// and /** */, DocComment attributes of Outer style) from the first to the last, 0 when none, and
prefix_doc_line the first outer doc comment that starts after the lead (inside the attribute chain), 0
when none. Inner docs (//!, /*! */) are reported by rustc as Inner attributes of the enclosing item and
are not read. Nothing here imports pkg/lang or any reader code.
"""
import json
import os
import re
import subprocess
import sys
import threading

TOKEN = re.compile(r'''
    (?P<ws>\s+)
  | (?P<span>[^\s,(){}\[\]"]+:(?P<l1>\d+):(?P<c1>\d+):\ (?P<l2>\d+):(?P<c2>\d+)\ \(\#\d+\))
  | (?P<str>"(?:[^"\\]|\\.)*")
  | (?P<atom2>\{\{[a-z]+\}\}\#\d+)
  | (?P<punct>[{}()\[\],:])
  | (?P<atom>[^\s,(){}\[\]":]+)
''', re.X | re.S)


class Span(tuple):
    pass


def tokens(text):
    out = []
    for m in TOKEN.finditer(text):
        k = m.lastgroup
        if k == "ws":
            continue
        if k == "span":
            out.append(("span", Span((int(m["l1"]), int(m["c1"]), int(m["l2"]), int(m["c2"])))))
        elif k == "str":
            out.append(("str", json.loads(m["str"]) if "\\u{" not in m["str"] and "\\'" not in m["str"] else m["str"][1:-1]))
        elif k == "punct":
            out.append(("p", m["punct"]))
        else:
            out.append(("atom", m["atom"] or m["atom2"]))  # atom2: a path-root ident, `{{root}}#0`
    return out


class Parser:
    def __init__(self, toks):
        self.t, self.i = toks, 0

    def peek(self):
        return self.t[self.i] if self.i < len(self.t) else ("eof", None)

    def take(self):
        tok = self.peek()
        self.i += 1
        return tok

    def value(self):
        k, v = self.take()
        if k in ("span", "str"):
            return v
        if k == "p" and v == "[":
            return self.seq("]")
        if k == "p" and v == "(":
            return ("tuple", "", self.seq(")"))
        if k == "p" and v == "{":
            return ("struct", "", self.fields())
        if k != "atom":
            raise ValueError("unexpected %r at token %d" % (v, self.i))
        nk, nv = self.peek()
        if nk == "p" and nv == "{":
            self.take()
            return ("struct", v, self.fields())
        if nk == "p" and nv == "(":
            self.take()
            return ("tuple", v, self.seq(")"))
        return v

    def seq(self, close):
        out = []
        while True:
            k, v = self.peek()
            if k == "p" and v == close:
                self.take()
                return out
            if k == "p" and v in (",", ":"):  # a custom Debug such as lifetime(id: 'a) puts ':' in a tuple
                self.take()
                continue
            out.append(self.value())

    def fields(self):
        out = {}
        while True:
            k, v = self.peek()
            if k == "p" and v == "}":
                self.take()
                return out
            if k == "p" and v == "..":
                self.take()
                continue
            name = self.take()[1]
            if self.peek() == ("p", ":"):
                self.take()
                out[name] = self.value()
            k, v = self.peek()
            if k == "p" and v == ",":
                self.take()


IDENT = re.compile(r"^(?:r#)?([A-Za-z_][A-Za-z0-9_]*)#\d+$")

ITEM_KINDS = {"Fn": "function", "Struct": "struct", "Enum": "enum", "Union": "union", "Trait": "trait",
              "Impl": "impl", "Mod": "mod", "TyAlias": "type_alias", "Const": "const", "Static": "static",
              "MacroDef": "macro"}
ASSOC = {"Const": "assoc_const", "TyAlias": "assoc_type", "Type": "assoc_type", "Fn": "function"}


def find_ident(v, depth=0):
    """The first ident atom (name#N) in a kind's own fields, never inside a nested item, body or type."""
    if isinstance(v, str):
        m = IDENT.match(v)
        return m.group(1) if m else None
    if depth > 2:
        return None
    if isinstance(v, tuple) and v[0] == "struct":
        if "ident" in v[2]:
            return find_ident(v[2]["ident"], depth + 1)
        return None
    if isinstance(v, tuple) and v[0] == "tuple":
        for x in v[2]:
            r = find_ident(x, depth + 1)
            if r:
                return r
    return None


def attrs_of(node):
    docs, others = [], []
    for a in node[2].get("attrs", []) or []:
        if not (isinstance(a, tuple) and a[1] == "Attribute"):
            continue
        f = a[2]
        kind, style, span = f.get("kind"), f.get("style"), f.get("span")
        if not isinstance(span, Span):
            continue
        if isinstance(kind, tuple) and kind[1] == "DocComment":
            if style == "Outer":
                docs.append((span, kind[2][1] if len(kind[2]) > 1 else ""))
        else:
            others.append(span)
    return docs, others


def walk(v, out, ctx):
    if isinstance(v, list):
        for x in v:
            walk(x, out, ctx)
        return
    if not isinstance(v, tuple):
        return
    if v[0] == "struct":
        name, f = v[1], v[2]
        span = f.get("span")
        if name == "Item" and isinstance(span, Span) and isinstance(f.get("kind"), tuple):
            kn = f["kind"][1]
            kind = (ASSOC if ctx == "assoc" else ITEM_KINDS).get(kn)
            if kind:
                ident = "impl" if kn == "Impl" else find_ident(f["kind"])
                if ident:
                    emit(out, kind, ident, v, span)
            sub = "assoc" if kn in ("Trait", "Impl") else "item"
            walk(f["kind"], out, sub)
            return
        if name == "FieldDef" and isinstance(span, Span):
            ident = find_ident(f.get("ident"))
            if isinstance(f.get("ident"), tuple):
                ident = find_ident(f["ident"][2][0]) if f["ident"][2] else None
            if ident:
                emit(out, "field", ident, v, span)
        if name == "Variant" and isinstance(span, Span):
            ident = find_ident(f.get("ident"))
            if ident:
                emit(out, "variant", ident, v, span)
        for k, x in f.items():
            if k in ("attrs", "tokens"):
                continue
            walk(x, out, "item" if name not in ("Trait", "Impl") else "assoc")
        return
    if v[0] == "tuple":
        walk(v[2], out, ctx)


def emit(out, kind, name, node, span):
    docs, others = attrs_of(node)
    lead = min([span] + others, key=lambda s: (s[0], s[1]))
    d = {"kind": kind, "name": name, "line": span[0], "col": span[1], "end_line": span[2],
         "lead_line": lead[0], "lead_col": lead[1], "doc_line": 0, "doc_end_line": 0, "doc_text": None,
         "prefix_doc_line": 0}
    if docs:
        d["doc_line"] = min(s[0] for s, _ in docs)
        d["doc_end_line"] = max(s[2] for s, _ in docs)
        d["doc_text"] = "\n".join(t for _, t in docs)
        inside = [s for s, _ in docs if (s[0], s[1]) > (lead[0], lead[1])]
        if inside:
            d["prefix_doc_line"] = min(s[0] for s in inside)
    out.append(d)


def edition(path):
    d = os.path.dirname(os.path.abspath(path))
    while True:
        toml = os.path.join(d, "Cargo.toml")
        if os.path.exists(toml):
            with open(toml, errors="replace") as f:
                m = re.search(r'^\s*edition\s*=\s*"(\d{4})"', f.read(), re.M)
            if m:
                return m.group(1)
        parent = os.path.dirname(d)
        if parent == d:
            return "2021"
        d = parent


def version(rustc):
    return subprocess.run([rustc, "--version"], capture_output=True, text=True).stdout.split()[1]


def doc(rustc, path, rel):
    out = {"tool": "rustc-ast-tree", "version": version(rustc), "path": rel, "decls": [], "error": ""}
    env = dict(os.environ, RUSTC_BOOTSTRAP="1")
    p = subprocess.run([rustc, "-Zunpretty=ast-tree", "--edition", edition(path), os.path.basename(path)],
                       cwd=os.path.dirname(os.path.abspath(path)), capture_output=True, text=True, env=env,
                       errors="replace")
    errors = len(re.findall(r"^error", p.stderr, re.M))
    if errors or p.returncode != 0:
        out["error"] = "rustc: %d errors, exit %d" % (errors, p.returncode)
    text = p.stdout
    start = text.find("Crate {")
    if start < 0:
        out["error"] = out["error"] or "rustc: no AST"
        return out
    res = {}

    def run():
        try:
            res["tree"] = Parser(tokens(text[start:])).value()
        except Exception as e:  # noqa: BLE001 -- reported in the output
            res["err"] = "%s: %s" % (type(e).__name__, e)

    th = threading.Thread(target=run)
    th.start()
    th.join()
    if "err" in res:
        out["error"] = (out["error"] + "; " if out["error"] else "") + "debug parse: " + res["err"]
        return out
    decls = []
    walk(res["tree"][2].get("items", []), decls, "item")
    decls.sort(key=lambda d: (d["line"], d["col"], d["name"]))
    out["decls"] = decls
    return out


def main(argv):
    sys.setrecursionlimit(1000000)
    threading.stack_size(512 * 1024 * 1024)
    if len(argv) == 3:
        print(json.dumps(doc(argv[1], argv[2], argv[2]), indent=1))
        return 0
    if len(argv) == 6 and argv[2] == "-root" and argv[4] == "-list":
        with open(argv[5]) as f:
            for rel in f.read().split("\n"):
                if rel:
                    print(json.dumps(doc(argv[1], os.path.join(argv[3], rel), rel), sort_keys=True))
        return 0
    sys.stderr.write(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
