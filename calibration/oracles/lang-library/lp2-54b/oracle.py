"""Native record of Python environment reads: scip-python names the callee, CPython ast the argument.

usage: python3 -I oracle.py SUBJECT_DIR INDEX.scip

A reference is native when scip-python gives its name the standard library's os.getenv or
os.environ symbol. Prints the sites as JSON, sorted, with the files ast could not parse on stderr.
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


def references(index):
    """Map each path to {(line, column): member} for the two os symbols."""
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
            for suffix, member in ((" os/getenv().", "getenv"), (" os/environ.environ.", "environ")):
                if symbol.endswith(suffix):
                    line, column = list(packed(occurrence[1]))[:2]
                    refs[line + 1, column] = member
        docs[path] = refs
    return docs


def sites(path, source, refs):
    tree = ast.parse(source)
    lines = source.split(b"\n")
    starts = [0]
    for line in lines:
        starts.append(starts[-1] + len(line) + 1)
    parents = {child: node for node in ast.walk(tree) for child in ast.iter_child_nodes(node)}

    def site(node, row, call=None, key=None):
        record = {
            "path": path,
            "row": "py-os-" + row,
            "start": starts[node.lineno - 1] + node.col_offset,
            "end": starts[node.end_lineno - 1] + node.end_col_offset,
            "class": "whole" if row == "environ" else "computed",
        }
        if call is not None:
            args = [a for a in call.args[:1]] or [k.value for k in call.keywords if k.arg == "key"]
            key = args[0] if args else None
        if isinstance(key, ast.Constant) and isinstance(key.value, str):
            record["class"] = "literal"
            if key.value.isidentifier() and key.value.isascii():
                record["key"] = key.value
        return record

    for node in ast.walk(tree):
        if isinstance(node, ast.Name):
            name, line, column = node.id, node.lineno, node.col_offset
        elif isinstance(node, ast.Attribute):
            name, line, column = node.attr, node.end_lineno, node.end_col_offset - len(node.attr.encode())
        else:
            continue
        column = len(lines[line - 1][:column].decode("utf-8", "replace"))
        member = refs.get((line, column))
        if member is None:
            continue
        parent = parents[node]
        augmented = isinstance(parents.get(parent), ast.AugAssign) and parents[parent].target is parent
        called = isinstance(parent, ast.Call) and parent.func is node
        if member == "environ" and isinstance(parent, ast.Attribute) and parent.attr == "get":
            if not isinstance(parent.ctx, ast.Load):
                continue
            outer = parents[parent]
            if isinstance(outer, ast.Call) and outer.func is parent:
                yield site(outer, "environ-get", call=outer)
            else:
                yield site(parent, "environ-get")
        elif member == "environ" and isinstance(parent, ast.Subscript) and parent.value is node:
            if isinstance(parent.ctx, ast.Load) or augmented:
                yield site(parent, "environ-item", key=parent.slice)
        elif not isinstance(node.ctx, ast.Load) and not (parents[node].__class__ is ast.AugAssign):
            continue
        elif member == "environ":
            yield site(node, "environ")
        elif called:
            yield site(parent, "getenv", call=parent)
        else:
            yield site(node, "getenv")


def main(root, index):
    warnings.simplefilter("ignore")
    out = []
    for path, refs in references(pathlib.Path(index).read_bytes()).items():
        try:
            out.extend(sites(path, (pathlib.Path(root) / path).read_bytes(), refs))
        except (SyntaxError, ValueError, OSError):
            print("unparsed", path, file=sys.stderr)
    out.sort(key=lambda s: (s["path"].encode(), s["start"]))
    json.dump(out, sys.stdout, indent=1)
    print()


if __name__ == "__main__":
    main(*sys.argv[1:])
