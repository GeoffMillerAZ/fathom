"""Native recount of Python declarations with ast and tokenize.

Reads one JSON object per line, {"key": .., "src": base64}, and writes one per
line, {"key": .., "decls": [..]} or {"key": .., "error": true}. Reads no fathom
output.
"""

import ast
import base64
import bisect
import hashlib
import io
import json
import sys
import tokenize
import warnings

LAYOUT = {tokenize.NEWLINE: "newline", tokenize.INDENT: "indent", tokenize.DEDENT: "dedent"}
FSTART = getattr(tokenize, "FSTRING_START", -1)
FEND = getattr(tokenize, "FSTRING_END", -1)


class Source:
    def __init__(self, raw):
        self.text = raw.decode("utf-8").replace("\r\n", "\n").replace("\r", "\n")
        self.lines = self.text.split("\n")
        self.tokens = []
        depth, opened = 0, None
        for tok in tokenize.tokenize(io.BytesIO(self.text.encode()).readline):
            if tok.type == FSTART:
                if depth == 0:
                    opened = tok.start
                depth += 1
                continue
            if depth:
                if tok.type == FEND:
                    depth -= 1
                    if depth == 0:
                        self.tokens.append((opened, tok.end, "string", self.slice(opened, tok.end)))
                continue
            if tok.type in (tokenize.COMMENT, tokenize.NL, tokenize.ENCODING, tokenize.ENDMARKER):
                continue
            if tok.type in LAYOUT:
                self.tokens.append((tok.start, tok.end, LAYOUT[tok.type], ""))
            else:
                self.tokens.append((tok.start, tok.end, "token", tok.string))
        self.starts = [t[0] for t in self.tokens]

    def slice(self, a, b):
        if a[0] == b[0]:
            return self.lines[a[0] - 1][a[1]:b[1]]
        middle = self.lines[a[0]:b[0] - 1]
        return "\n".join([self.lines[a[0] - 1][a[1]:], *middle, self.lines[b[0] - 1][:b[1]]])

    def at(self, line, byte_col):
        return (line, len(self.lines[line - 1].encode()[:byte_col].decode()))

    def start(self, node):
        return self.at(node.lineno, node.col_offset)

    def end(self, node):
        return self.at(node.end_lineno, node.end_col_offset)

    def between(self, a, b):
        i, j = bisect.bisect_left(self.starts, a), bisect.bisect_left(self.starts, b)
        out = self.tokens[i:j]
        while out and out[0][2] in ("indent", "dedent"):
            out = out[1:]
        while out and out[-1][2] != "token" and out[-1][2] != "string":
            out = out[:-1]
        return [(t[2], t[3]) for t in out]


def digest(stream):
    if not stream:
        return ""
    return hashlib.sha256(json.dumps(stream).encode()).hexdigest()


def declarations(raw):
    src = Source(raw)
    tree = ast.parse(src.text)
    future = []
    for i, node in enumerate(tree.body):
        if i == 0 and isinstance(node, ast.Expr) and isinstance(node.value, ast.Constant) and isinstance(node.value.value, str):
            continue
        if not (isinstance(node, ast.ImportFrom) and node.module == "__future__"):
            break
        future.append(("future", ""))
        future.extend(src.between(src.start(node), src.end(node)))
    out = []

    def add(kind, name, line, sig="", body="", context=None):
        out.append({"kind": kind, "name": name, "line": line, "signature": sig, "body": body,
                    "context": digest(context) if context else ""})

    def define(node, owner, direct):
        start = src.start(node)
        first = bisect.bisect_left(src.starts, start)
        depth, colon = 0, None
        for tok in src.tokens[first:]:
            if tok[3] in ("(", "[", "{"):
                depth += 1
            elif tok[3] in (")", "]", "}"):
                depth -= 1
            elif tok[3] == ":" and depth == 0:
                colon = tok
                break
        context = [("python-context-v1", ""), *future]
        if owner:
            context.append(("class", owner))
        for dec in node.decorator_list:
            context.append(("decorator", ""))
            context.extend(src.between(src.start(dec), src.end(dec)))
        kind = "PythonClass" if isinstance(node, ast.ClassDef) else "PythonFunc"
        name = node.name
        if kind == "PythonFunc" and direct:
            name = direct + "." + name
        add(kind, name, start[0], digest(src.between(start, colon[1])),
            digest(src.between(colon[1], src.end(node))), context)

    def walk(node, owner, direct, module_level):
        for child in ast.iter_child_nodes(node):
            if isinstance(child, ast.ClassDef):
                define(child, owner, direct)
                walk(child, child.name, child.name, False)
            elif isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)):
                define(child, owner, direct)
                walk(child, owner, "", False)
            else:
                if isinstance(child, (ast.Assign, ast.AnnAssign)) and not direct:
                    variable(child, module_level)
                walk(child, owner, direct, False)

    def variable(node, top):
        targets = node.targets if isinstance(node, ast.Assign) else [node.target]
        if node.value is None:
            return
        first = targets[0]
        names = first.elts if isinstance(first, (ast.Tuple, ast.List)) else [first]
        names = [n.id for n in names if isinstance(n, ast.Name)]
        plain = top and len(targets) == 1 and isinstance(first, ast.Name)
        for name in names:
            if not plain:
                add("PythonVar", name, node.lineno)
                continue
            start = src.start(node)
            i = bisect.bisect_left(src.starts, src.end(node.annotation if isinstance(node, ast.AnnAssign) else first))
            equals = next(t for t in src.tokens[i:] if t[3] == "=")
            add("PythonVar", name, start[0], digest(src.between(start, equals[0])),
                digest(src.between(equals[1], src.end(node))), [("python-context-v1", ""), *future])

    # Only a statement directly in the module body has a variable value.
    for node in tree.body:
        if isinstance(node, (ast.Assign, ast.AnnAssign)):
            variable(node, True)
        else:
            walk(ast.Module(body=[node], type_ignores=[]), "", "", False)
    return out


def main():
    warnings.simplefilter("ignore")
    sys.setrecursionlimit(20000)
    for line in sys.stdin:
        row = json.loads(line)
        try:
            out = {"key": row["key"], "decls": declarations(base64.b64decode(row["src"]))}
        except (SyntaxError, ValueError, UnicodeError, tokenize.TokenError, RecursionError):
            out = {"key": row["key"], "error": True}
        print(json.dumps(out), flush=True)


if __name__ == "__main__":
    main()
