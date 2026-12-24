"""Native recount of Python rename candidates with ast and tokenize.

Reads one JSON object per line, {"old": text, "new": text}, and writes one list
per line of [kind, old name, new name, old line, old end, new line, new end,
body tokens]. A candidate is a name gone and a name new in one file with equal
body tokens, signature apart from the name, class and decorators. No size floor
and no uniqueness rule apply. Reads no fathom output.
"""

import ast
import io
import json
import sys
import tokenize
import warnings

SKIP = {tokenize.COMMENT, tokenize.NL, tokenize.ENCODING, tokenize.ENDMARKER}
LAYOUT = {tokenize.NEWLINE: "\x00n", tokenize.INDENT: "\x00i", tokenize.DEDENT: "\x00d"}


def declarations(text):
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    tokens = [t for t in tokenize.generate_tokens(io.StringIO(text).readline) if t.type not in SKIP]
    by_line = {}
    for i, t in enumerate(tokens):
        by_line.setdefault(t.start[0], i)
    out = []

    def walk(node, owner, scope):
        for child in ast.iter_child_nodes(node):
            if not isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                walk(child, owner, scope)
                continue
            i = by_line[child.lineno]
            while tokens[i].string not in ("def", "class", "async"):
                i += 1
            depth = 0
            colon = i
            while depth or tokens[colon].string != ":":
                depth += tokens[colon].string in ("(", "[", "{")
                depth -= tokens[colon].string in (")", "]", "}")
                colon += 1
            end = colon + 1
            while end < len(tokens) and (tokens[end].start[0] <= child.end_lineno):
                end += 1
            body = [LAYOUT.get(t.type, t.string) for t in tokens[colon + 1 : end]]
            while body and body[-1].startswith("\x00"):
                body.pop()
            signature = [t.string for t in tokens[i : colon + 1]]
            signature[signature.index(child.name)] = "\x00name"
            decorators = tuple(ast.dump(d) for d in child.decorator_list)
            kind = "class" if isinstance(child, ast.ClassDef) else "def"
            key = (kind, owner, scope, tuple(body), tuple(signature), decorators)
            count = sum(not x.startswith("\x00") for x in body)
            out.append((scope + owner + child.name, kind, key, child.lineno, child.end_lineno, count))
            if kind == "class":
                walk(child, child.name + ".", scope + owner)
            else:
                walk(child, "", scope + owner + child.name + ".")

    walk(ast.parse(text), "", "")
    return out


def candidates(old, new):
    before, after = declarations(old), declarations(new)
    had, has = {d[0] for d in before}, {d[0] for d in after}
    added = [d for d in after if d[0] not in had]
    out = []
    for name, kind, key, line, end, count in before:
        if name in has:
            continue
        out.extend([kind, name, d[0], line, end, d[3], d[4], count] for d in added if d[2] == key)
    return out


warnings.simplefilter("ignore")
for row in sys.stdin:
    case = json.loads(row)
    try:
        out = candidates(case["old"], case["new"])
    except (SyntaxError, ValueError, tokenize.TokenError, RecursionError, KeyError, IndexError):
        out = []
    print(json.dumps(out), flush=True)
