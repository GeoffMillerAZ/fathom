"""Native recount of same-body renames with ast and tokenize. Reads no fathom output.

Reads a JSON list of {"old": text, "new": text} and writes one sorted list of
[old name, new name] pairs for each.
"""

import ast
import io
import json
import sys
import tokenize

SKIP = {tokenize.COMMENT, tokenize.NL, tokenize.ENCODING, tokenize.ENDMARKER}


def declarations(text):
    tokens = [t for t in tokenize.generate_tokens(io.StringIO(text).readline) if t.type not in SKIP]
    out = []

    def walk(body, owner):
        for node in body:
            if not isinstance(node, (ast.FunctionDef, ast.ClassDef)):
                continue
            own = [t for t in tokens if node.lineno <= t.start[0] <= node.end_lineno]
            own = own[next(i for i, t in enumerate(own) if t.string in ("def", "class")) :]
            depth = 0
            for colon, t in enumerate(own):
                depth += t.string in ("(", "[", "{")
                depth -= t.string in (")", "]", "}")
                if t.string == ":" and depth == 0:
                    break
            body_tokens = [t.string or str(t.type) for t in own[colon + 1 :]]
            while body_tokens and body_tokens[-1].strip() in ("", str(tokenize.DEDENT)):
                body_tokens.pop()
            signature = [t.string for t in own[: colon + 1]]
            signature[1] = "_"
            key = (type(node).__name__, owner, tuple(x for x in body_tokens if x.strip()), tuple(signature))
            count = sum(1 for x in body_tokens if x.strip())
            names = sum(1 for t in own[colon + 1 :] if t.string == node.name)
            out.append((owner + node.name, node.name, key, count, names, body_tokens))
            if isinstance(node, ast.ClassDef):
                walk(node.body, owner + node.name + ".")

    walk(ast.parse(text).body, "")
    return out


def renames(old, new):
    before, after = declarations(old), declarations(new)
    pairs = []
    for name, short, key, count, names, _ in before:
        if any(d[0] == name for d in after) or count < 20 or names:
            continue
        if sum(d[2] == key for d in before) != 1:
            continue
        to = [d for d in after if d[2] == key]
        if len(to) != 1 or any(d[0] == to[0][0] for d in before) or short in to[0][5]:
            continue
        pairs.append([name, to[0][0]])
    return sorted(pairs)


json.dump([renames(c["old"], c["new"]) for c in json.load(sys.stdin)], sys.stdout)
