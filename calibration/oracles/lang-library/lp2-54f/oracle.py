"""Native record of Python crypto calls: scip-python names the callee, CPython ast the argument.

usage: python3 -I oracle.py SUBJECT_DIR INDEX.scip

A reference is native when scip-python gives its name a standard library symbol of hashlib, hmac or
ssl, or of the C modules typeshed aliases them to, that a row of the crypto table names. Prints the
sites as JSON, sorted, with the files ast could not parse on stderr.
"""

import ast
import json
import pathlib
import re
import sys
import warnings

TABLE = pathlib.Path(__file__).resolve().parents[4] / "pkg/lang/view/calltables/crypto.json"


def fields(buf):
    """Yield (field, value) of one protobuf message."""
    at = 0

    def varint():
        nonlocal at
        value = shift = 0
        while True:
            byte = buf[at]
            at += 1
            value |= (byte & 0x7F) << shift
            shift += 7
            if byte < 0x80:
                return value

    while at < len(buf):
        tag = varint()
        if tag & 7 == 0:
            yield tag >> 3, varint()
            continue
        size = {1: 8, 5: 4}.get(tag & 7) or varint()
        yield tag >> 3, buf[at : at + size]
        at += size


def packed(buf):
    value = shift = 0
    for byte in buf:
        value |= (byte & 0x7F) << shift
        shift += 7
        if byte < 0x80:
            yield value
            value = shift = 0


def member_of(symbol, rows):
    """The table row a symbol names, or None."""
    if " python-stdlib " not in symbol:
        return None
    match = re.search(r" `?(_?hashlib|_blake2|hmac|ssl)`?/(?:(\w+)#|(\w+)\(\)\.|(\w+)\.)(?:__init__\(\)\.)?$", symbol)
    if not match:
        return None
    module = {"_hashlib": "hashlib", "_blake2": "hashlib"}.get(match[1], match[1])
    name = next(g for g in match.groups()[1:] if g)
    name = name.removeprefix("openssl_")
    return rows.get((module, name))


def references(index, rows):
    """Map each path to {(line, column): row}, and count the symbols kept."""
    docs = {}
    for field, document in fields(index):
        if field != 2:
            continue
        path, refs = "", {}
        for name, value in fields(document):
            if name == 1:
                path = value.decode()
            if name != 2:
                continue
            occurrence = dict(fields(value))
            row = member_of(occurrence.get(2, b"").decode(), rows)
            # Role bit 2 is an import.
            if row and not occurrence.get(3, 0) & 2:
                line, column = list(packed(occurrence[1]))[:2]
                refs[line + 1, column] = row
        docs[path] = refs
    return docs


def classify(row, call, algorithms):
    """The class, algorithm and key size a called row reads from its argument."""
    at, keyword = row.get("key_arg", 0), row.get("key_name")
    arg = None
    positional = 0
    for given in call.args:
        if isinstance(given, ast.Starred):
            return "computed", None
        if positional == at:
            arg = given
            break
        positional += 1
    if arg is None:
        arg = next((k.value for k in call.keywords if k.arg == keyword), None)
    if arg is None:
        return ("computed" if any(k.arg is None for k in call.keywords) else "unresolved"), None
    if not isinstance(arg, ast.Constant) or arg.value is Ellipsis:
        return "computed", None
    if isinstance(arg.value, str) and arg.value.lower() in algorithms:
        return "literal", arg.value.lower()
    return "withheld", None


def sites(path, source, refs, algorithms):
    tree = ast.parse(source)
    lines = source.split(b"\n")
    starts = [0]
    for line in lines:
        starts.append(starts[-1] + len(line) + 1)
    parents = {child: node for node in ast.walk(tree) for child in ast.iter_child_nodes(node)}
    for node in ast.walk(tree):
        if isinstance(node, ast.Name):
            name, line, column = node.id, node.lineno, node.col_offset
        elif isinstance(node, ast.Attribute):
            name, line, column = node.attr, node.end_lineno, node.end_col_offset - len(node.attr.encode())
        else:
            continue
        column = len(lines[line - 1][:column].decode("utf-8", "replace"))
        row = refs.get((line, column))
        if row is None or not isinstance(node.ctx, ast.Load):
            continue
        parent = parents[node]
        called = isinstance(parent, ast.Call) and parent.func is node
        if row.get("called_only") and not called:
            continue
        span = parent if called else node
        record = {
            "path": path,
            "row": row["id"],
            "start": starts[span.lineno - 1] + span.col_offset,
            "end": starts[span.end_lineno - 1] + span.end_col_offset,
            "class": "literal",
        }
        if row["form"] == "fixed":
            record["algorithm"] = row["algorithm"]
        elif not called:
            record["class"] = "computed"
        else:
            record["class"], algorithm = classify(row, parent, algorithms)
            if algorithm:
                record["algorithm"] = algorithm
        yield record


def main(root, index):
    warnings.simplefilter("ignore")
    table = json.loads(TABLE.read_text())
    rows = {(r["module"], r["member"]): r for r in table["rows"] if r["dialect"] == "python"}
    out = []
    for path, refs in references(pathlib.Path(index).read_bytes(), rows).items():
        if not refs:
            continue
        try:
            out.extend(sites(path, (pathlib.Path(root) / path).read_bytes(), refs, table["algorithms"]))
        except (SyntaxError, ValueError, OSError):
            print("unparsed", path, file=sys.stderr)
    out.sort(key=lambda s: (s["path"].encode(), s["start"]))
    json.dump(out, sys.stdout, indent=1)
    print()


if __name__ == "__main__":
    main(*sys.argv[1:])
