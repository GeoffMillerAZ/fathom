#!/usr/bin/env python3
"""LX-55b B2b: the operand bytes, joined by the reader's rule, equal the native endpoint.

Opt-in, standard library only, never a gate dependency.

Usage: lx55b_native_endpoints.py MANIFEST_JSON

MANIFEST_JSON is a list of {dialect, subject, root, links, native}: the tree
root, the `fathom-lang links` output for it, and the native oracle's JSON
for it (calibration/oracles/docker-compose `-subject` output, or
calibration/oracles/github-actions `-xref-out` output). The attested links
are the linked links whose (source path, source key, target path) is a
native cross-reference, as the LX-22 and LX-26 link-site graders compute
them (for Actions, the reusable-workflow endpoints under .github/workflows).

For every attested link, the bytes at each operand's range are read from
the source file (a single-quoted operand has its doubled quotes halved),
a not-written operand takes its default (context ".", dockerfile
"Dockerfile"), and the reader's own join computes the target:

  includes, extends   join(dir(source), path)
  build_dockerfile    join(dir(source), context, dockerfile)
  calls_workflow      path without its leading "./" or "$/"

It prints equal, different and withheld (an operand with no range, so not
compared) per dialect and edge, and exits 1 on any difference.
"""
import collections
import json
import os
import posixpath
import sys

DEFAULTS = {"context": ".", "dockerfile": "Dockerfile"}


def operand_text(src, op):
    r = op["range"]
    text = src[r["start_byte"]:r["end_byte"]].decode("utf-8")
    if r["start_byte"] > 0 and src[r["start_byte"] - 1:r["start_byte"]] == b"'":
        text = text.replace("''", "'")
    return text


def join(link, texts):
    source = link["from"]["path"]
    base = posixpath.dirname(source)
    edge = link["edge"]
    if edge in ("includes", "extends"):
        return posixpath.normpath(posixpath.join(base, texts["path"]))
    if edge == "build_dockerfile":
        return posixpath.normpath(posixpath.join(base, texts["context"], texts["dockerfile"]))
    if edge == "calls_workflow":
        return posixpath.normpath(texts["path"][2:])
    return None


def native_endpoints(dialect, native):
    out = set()
    for edge in native["cross_references"]:
        if dialect == "github-actions" and posixpath.dirname(edge["to_path"]) != ".github/workflows":
            continue
        stem = posixpath.splitext(posixpath.basename(edge["path"]))[0]
        out.add((edge["path"], "%s.%s" % (stem, edge["from"]), edge["to_path"]))
    return out


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    with open(sys.argv[1], encoding="utf-8") as f:
        manifest = json.load(f)
    tally = collections.Counter()
    differences = []
    for subject in manifest:
        with open(subject["links"], encoding="utf-8") as f:
            links = json.load(f)["links"]
        with open(subject["native"], encoding="utf-8") as f:
            endpoints = native_endpoints(subject["dialect"], json.load(f))
        attested = 0
        for link in links:
            if link["status"] != "linked" or link["family"] != subject["dialect"]:
                continue
            key = (link["from"]["path"], link["from"]["key"], link["to"]["path"])
            if key not in endpoints:
                continue
            attested += 1
            group = (subject["dialect"], link["edge"])
            with open(os.path.join(subject["root"], link["from"]["path"]), "rb") as f:
                src = f.read()
            texts = {}
            withheld = False
            for op in link.get("operands") or []:
                if "range" in op:
                    texts[op["role"]] = operand_text(src, op)
                elif op["withheld"] == "not-written":
                    texts[op["role"]] = DEFAULTS[op["role"]]
                else:
                    withheld = True
            if withheld or not texts:
                tally[group + ("withheld",)] += 1
                continue
            got = join(link, texts)
            if got == link["to"]["path"]:
                tally[group + ("equal",)] += 1
            else:
                tally[group + ("different",)] += 1
                differences.append((subject["subject"], key, got))
        tally[(subject["dialect"], "attested", subject["subject"])] += attested
    for key in sorted(tally):
        print("\t".join(key) + "\t%d" % tally[key])
    for d in differences:
        print("DIFFERENT", *d, sep="\t")
    sys.exit(1 if differences else 0)


if __name__ == "__main__":
    main()
