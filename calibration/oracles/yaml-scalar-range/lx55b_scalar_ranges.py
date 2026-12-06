#!/usr/bin/env python3
"""LX-55b C3/B2: compare written path-operand ranges with PyYAML's scanner.

Opt-in oracle, never a gate dependency. It needs PyYAML 6.0.3 installed
outside the repository (README.md) and uses only the pure-Python scanner
(yaml.Loader), never CLoader, which is libyaml, the lineage of yaml.v3.

Usage: lx55b_scalar_ranges.py PYYAML_DIR OPERANDS_JSON ROOTS_JSON
       lx55b_scalar_ranges.py PYYAML_DIR OPERANDS_JSON FIXTURE_DIR -by-offset

OPERANDS_JSON is the list the LX-55b harness writes. Each entry carries the
dialect, subject, path, a YAML path (keys and indices), the form and the
byte range. ROOTS_JSON maps each subject to its tree root. For every operand
in a closed form (plain, single, double) the oracle composes the document,
walks the YAML path to the node, takes the scanner's scalar token that
starts where that node starts, and converts the token's start and end
character indices to bytes. Quoted styles drop one quote at each end.
It prints equal, different and not comparable per dialect and form, and
exits 1 on any difference.

With -by-offset (the LX-55b product fixtures, which carry no YAML path) the
file is FIXTURE_DIR/subject/path, and the oracle takes the scanner's scalar
token that starts at the operand's start byte (one byte before it for a
quoted form): no such token, a different style or a different end is a
difference.
"""
import collections
import json
import os
import sys


def main():
    by_offset = len(sys.argv) == 5 and sys.argv[4] == "-by-offset"
    if len(sys.argv) != 4 and not by_offset:
        sys.exit(__doc__)
    sys.path.insert(0, sys.argv[1])
    import yaml

    if yaml.__version__ != "6.0.3":
        sys.exit("PyYAML %s, want 6.0.3" % yaml.__version__)
    with open(sys.argv[2], encoding="utf-8") as f:
        operands = json.load(f)
    if by_offset:
        sys.exit(by_offset_main(yaml, operands, sys.argv[3]))
    with open(sys.argv[3], encoding="utf-8") as f:
        roots = json.load(f)

    cache = {}

    def load(root, rel):
        key = (root, rel)
        if key not in cache:
            with open(os.path.join(root, rel), "rb") as f:
                raw = f.read()
            text = raw.decode("utf-8")
            node = yaml.compose(text, Loader=yaml.Loader)
            tokens = {}
            for tok in yaml.scan(text, Loader=yaml.Loader):
                if isinstance(tok, yaml.ScalarToken):
                    tokens[tok.start_mark.index] = tok
            cache[key] = (text, node, tokens)
        return cache[key]

    def walk(node, ypath):
        for step in ypath:
            if isinstance(step, int):
                if not isinstance(node, yaml.SequenceNode) or step >= len(node.value):
                    return None
                node = node.value[step]
                continue
            if not isinstance(node, yaml.MappingNode):
                return None
            match = None
            for k, v in node.value:
                if isinstance(k, yaml.ScalarNode) and k.value == step:
                    match = v
            if match is None:
                return None
            node = match
        return node

    def to_bytes(text, index):
        return len(text[:index].encode("utf-8"))

    tally = collections.Counter()
    differences = []
    for op in operands:
        form = op.get("form")
        if form not in ("plain", "single", "double"):
            continue
        group = (op["dialect"], form)
        root = roots.get(op["subject"]) or roots.get(op["dialect"])
        if root is None:
            tally[group + ("not comparable",)] += 1
            continue
        try:
            text, doc, tokens = load(root, op["path"])
        except Exception as err:
            tally[group + ("not comparable",)] += 1
            print("NOT COMPARABLE", op["subject"], op["path"], type(err).__name__, sep="\t")
            continue
        node = walk(doc, op.get("ypath") or [])
        tok = tokens.get(node.start_mark.index) if isinstance(node, yaml.ScalarNode) else None
        if tok is None:
            tally[group + ("not comparable",)] += 1
            print("NOT COMPARABLE", op["subject"], op["path"], op.get("ypath"), sep="\t")
            continue
        start, end = tok.start_mark.index, tok.end_mark.index
        if tok.style in ("'", '"'):
            start, end = start + 1, end - 1
        got = (to_bytes(text, start), to_bytes(text, end))
        if got == (op["start_byte"], op["end_byte"]):
            tally[group + ("equal",)] += 1
        else:
            tally[group + ("different",)] += 1
            differences.append((op["subject"], op["path"], op.get("ypath"), got, (op["start_byte"], op["end_byte"])))
    for key in sorted(tally):
        print("\t".join(key) + "\t%d" % tally[key])
    for d in differences:
        print("DIFFERENT", *d, sep="\t")
    sys.exit(1 if differences else 0)


def by_offset_main(yaml, operands, base):
    styles = {"plain": None, "single": "'", "double": '"'}
    tally = collections.Counter()
    differences = []
    for op in operands:
        form = op.get("form")
        group = (op["dialect"], form)
        try:
            with open(os.path.join(base, op["subject"], op["path"]), "rb") as f:
                text = f.read().decode("utf-8")
            tokens = {}
            for tok in yaml.scan(text, Loader=yaml.Loader):
                if isinstance(tok, yaml.ScalarToken):
                    tokens[len(text[: tok.start_mark.index].encode("utf-8"))] = tok
        except Exception as err:
            tally[group + ("not comparable",)] += 1
            print("NOT COMPARABLE", op["subject"], op["path"], type(err).__name__, sep="\t")
            continue
        quoted = styles.get(form) is not None
        start = op["start_byte"] - (1 if quoted else 0)
        tok = tokens.get(start)
        got = None
        if tok is not None and tok.style == styles.get(form):
            end = len(text[: tok.end_mark.index].encode("utf-8")) - (1 if quoted else 0)
            got = (start + (1 if quoted else 0), end)
        if got == (op["start_byte"], op["end_byte"]):
            tally[group + ("equal",)] += 1
        else:
            tally[group + ("different",)] += 1
            differences.append((op["subject"], op["path"], got, (op["start_byte"], op["end_byte"])))
    for key in sorted(tally):
        print("\t".join(key) + "\t%d" % tally[key])
    for d in differences:
        print("DIFFERENT", *d, sep="\t")
    return 1 if differences else 0


if __name__ == "__main__":
    main()
