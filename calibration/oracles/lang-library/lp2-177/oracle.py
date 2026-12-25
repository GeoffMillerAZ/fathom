"""Reads TOML files with tomllib, a parser fathom does not use. Run with python3 -I.

It takes paths on stdin and prints one JSON line per file: every table and array table as
[name, first line, last line], and the names whose lines, parsed alone, differ from the
table's direct keys. No value is printed.

A line is a header when it starts with "[" and the lines since the last header parse
without it, so a "[" inside an array or a string is none.
"""
import json
import sys
import tomllib


def parses(lines):
    try:
        tomllib.loads("".join(lines))
        return True
    except (tomllib.TOMLDecodeError, RecursionError):
        return False


def header_keys(line):
    """The key parts of a header line and whether it opens an array table."""
    node, keys = tomllib.loads(line), []
    while isinstance(node, dict) and node:
        (key, node), = node.items()
        keys.append(key)
    return keys, isinstance(node, list)


def join(prefix, key):
    if not key or any(c in '.[]"' or c.isspace() or not c.isprintable() for c in key):
        return prefix + "[" + json.dumps(key, ensure_ascii=False) + "]"
    return prefix + "." + key if prefix else key


def resolve(node, steps):
    for key, index in steps:
        node = node[key]
        if index is not None:
            node = node[index]
    return node


def resolve_alone(node, steps):
    """Parsed alone, a table has one element of each array on its path, or none."""
    for key, _ in steps:
        node = node[key]
        if isinstance(node, list):
            node = node[0]
    return node


def read(text):
    lines = [line + "\n" for line in text.split("\n")]
    doc = tomllib.loads(text)
    headers, since = [], 0
    for i, line in enumerate(lines):
        if line.lstrip().startswith("[") and parses(lines[since:i]):
            headers.append(i)
            since = i
    counts, tables = {}, []
    for n, first in enumerate(headers):
        last = (headers[n + 1] if n + 1 < len(headers) else len(lines)) - 1
        while last > first and lines[last].strip()[:1] in ("", "#") and parses(lines[first:last]):
            last -= 1
        keys, is_array = header_keys(lines[first])
        name, steps = "", []
        for depth, key in enumerate(keys):
            name, index = join(name, key), None
            if is_array and depth == len(keys) - 1:
                index = counts.get(name, 0)
                counts[name] = index + 1
            elif name in counts:
                index = counts[name] - 1
            if index is not None:
                name += "[%d]" % index
            steps.append((key, index))
        tables.append((name, first, last, steps))
    # A child that another header writes is not a direct key.
    written = set()
    for _, _, _, steps in tables:
        for depth in range(1, len(steps) + 1):
            written.add(tuple(steps[: depth - 1]) + (steps[depth - 1][0],))
    bad = []
    for name, first, last, steps in tables:
        try:
            alone = resolve_alone(tomllib.loads("".join(lines[first : last + 1])), steps)
        except (tomllib.TOMLDecodeError, KeyError, IndexError, TypeError):
            bad.append(name)
            continue
        whole = resolve(doc, steps)
        missing = [k for k in whole if k not in alone and tuple(steps) + (k,) not in written]
        differ = [k for k in alone if k not in whole or (tuple(steps) + (k,) not in written and repr(alone[k]) != repr(whole[k]))]
        if missing or differ:
            bad.append(name)
    return [[name, first + 1, last + 1] for name, first, last, _ in tables], bad


for path in sys.stdin.read().splitlines():
    record = {"path": path, "error": "", "tables": [], "bad": []}
    try:
        with open(sys.argv[1] + "/" + path, "rb") as f:
            record["tables"], record["bad"] = read(f.read().decode().replace("\r\n", "\n"))
    except (OSError, ValueError, RecursionError) as e:
        record["error"] = type(e).__name__
    print(json.dumps(record, ensure_ascii=False, separators=(",", ":")))
