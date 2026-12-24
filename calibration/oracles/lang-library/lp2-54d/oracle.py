"""Native record of the Python rows of a caller table: scip-python names the callee, CPython ast
the argument.

usage: python3 -I oracle.py TABLES.json SUBJECT_DIR INDEX.scip

A reference is native when scip-python gives its name the standard library's symbol of a table
function. A call without the key argument is classed omitted. Prints the sites as JSON, sorted,
with the files ast could not parse on stderr.
"""

import ast
import json
import pathlib
import sys
import warnings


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


def references(index, rows):
    """Map each path to {(line, column): row} for the table's symbols."""
    suffixes = {" %s/%s()." % (row["module"], row["member"]): row for row in rows}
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
            symbol = occurrence.get(2, b"").decode()
            if " python-stdlib " not in symbol:
                continue
            for suffix, row in suffixes.items():
                if symbol.endswith(suffix):
                    line, column = list(packed(occurrence[1]))[:2]
                    refs[line + 1, column] = row
        docs[path] = refs
    return docs


def classify(call, row):
    """Give the class and key of the key argument of one call."""
    index = row["key_arg"]
    arg = None
    for at, candidate in enumerate(call.args[: index + 1]):
        if isinstance(candidate, ast.Starred):
            return "computed", None
        if at == index:
            arg = candidate
    if arg is None:
        arg = next((k.value for k in call.keywords if k.arg == row.get("key_name")), None)
    if arg is None:
        unknown = any(k.arg is None for k in call.keywords)
        return ("computed" if unknown else "omitted"), None
    if isinstance(arg, ast.Constant) and isinstance(arg.value, str):
        return "literal", arg.value
    return "computed", None


def sites(path, source, refs):
    tree = ast.parse(source)
    lines = source.split(b"\n")
    starts = [0]
    for line in lines:
        starts.append(starts[-1] + len(line) + 1)
    parents = {child: node for node in ast.walk(tree) for child in ast.iter_child_nodes(node)}
    for node in ast.walk(tree):
        if isinstance(node, ast.Name):
            line, column = node.lineno, node.col_offset
        elif isinstance(node, ast.Attribute):
            line, column = node.end_lineno, node.end_col_offset - len(node.attr.encode())
        else:
            continue
        column = len(lines[line - 1][:column].decode("utf-8", "replace"))
        row = refs.get((line, column))
        if row is None or not isinstance(node.ctx, ast.Load):
            continue
        parent = parents[node]
        cls, key = "computed", None
        if isinstance(parent, ast.Call) and parent.func is node:
            cls, key = classify(parent, row)
            node = parent
        record = {
            "path": path,
            "row": row["id"],
            "start": starts[node.lineno - 1] + node.col_offset,
            "end": starts[node.end_lineno - 1] + node.end_col_offset,
            "class": cls,
        }
        if key is not None:
            record["key"] = key
        yield record


def main(tables, root, index):
    warnings.simplefilter("ignore")
    rows = [r for r in json.loads(pathlib.Path(tables).read_text()) if r["dialect"] == "python"]
    out = []
    for path, refs in references(pathlib.Path(index).read_bytes(), rows).items():
        try:
            out.extend(sites(path, (pathlib.Path(root) / path).read_bytes(), refs))
        except (SyntaxError, ValueError, OSError):
            print("unparsed", path, file=sys.stderr)
    out.sort(key=lambda s: (s["path"].encode(), s["start"]))
    json.dump({"files": None, "sites": out}, sys.stdout)
    print()


if __name__ == "__main__":
    main(*sys.argv[1:])
