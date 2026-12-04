#!/usr/bin/env python3
"""LX-6 doc span truth for Python: CPython's own `ast` docstrings.

  python3.13 pyast.py FILE.py                 one JSON document
  python3.13 pyast.py -root DIR -list PATHS   JSON lines, one per listed path

Each declaration is {kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text}.
kind is module, class or function (a def or async def at any depth). line is the name's line (the def or
class keyword line, which is the name line), lead_line the first decorator's line. doc_line and
doc_end_line are the lines of the string constant `ast.get_docstring` reads (the first statement of the
body, an expression that is a str constant); both 0 when there is none. The module declaration has
line 1 and binds the module docstring. Nothing here imports pkg/lang or any reader code.
"""
import ast
import json
import platform
import sys


def docstring(node):
    body = getattr(node, "body", None)
    if not body:
        return None
    first = body[0]
    if isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant) and isinstance(first.value.value, str):
        return first.value
    return None


def extract(src, name):
    tree = ast.parse(src, filename=name)
    decls = []

    def add(kind, nm, node, line, col, lead_line, lead_col):
        d = docstring(node)
        decls.append({
            "kind": kind, "name": nm, "line": line, "col": col,
            "end_line": getattr(node, "end_lineno", None) or line,
            "lead_line": lead_line, "lead_col": lead_col,
            "doc_line": d.lineno if d else 0, "doc_end_line": d.end_lineno if d else 0,
            "doc_text": d.value if d else None,
        })

    add("module", "", tree, 1, 1, 1, 1)
    for node in ast.walk(tree):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            kind = "class" if isinstance(node, ast.ClassDef) else "function"
            lead = node.decorator_list[0] if node.decorator_list else node
            # A decorator's position is its expression's, one column right of its '@'; the '@' is the lead.
            lead_line = lead.lineno
            lead_col = lead.col_offset + 1
            if node.decorator_list:
                lead_col -= 1
            add(kind, node.name, node, node.lineno, node.col_offset + 1, lead_line, lead_col)
    decls.sort(key=lambda d: (d["line"], d["col"], d["name"]))
    return decls


def doc(path, rel):
    with open(path, "rb") as f:
        src = f.read()
    out = {"tool": "cpython-ast", "version": platform.python_version(), "path": rel, "decls": [], "error": ""}
    try:
        out["decls"] = extract(src, rel)
    except (SyntaxError, ValueError) as e:
        out["error"] = "%s: %s" % (type(e).__name__, e)
    return out


def main(argv):
    if len(argv) == 2:
        print(json.dumps(doc(argv[1], argv[1]), indent=1))
        return 0
    if len(argv) == 5 and argv[1] == "-root" and argv[3] == "-list":
        root = argv[2]
        with open(argv[4]) as f:
            for rel in f.read().split("\n"):
                if rel:
                    print(json.dumps(doc(root + "/" + rel, rel), sort_keys=True))
        return 0
    sys.stderr.write(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
