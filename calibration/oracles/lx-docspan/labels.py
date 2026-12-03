#!/usr/bin/env python3
"""Join one native doc-span oracle output with the library's symbols into the
LX-6 label file of a fixture.

  labels.py ORACLE.json EXTRACT.json SHAPES.json > shapes.go.docspan.json

ORACLE.json: goast's output. EXTRACT.json: `fathom-lang extract FIXTURE`.
SHAPES.json: {symbol key: shape name}, hand written. Every symbol of the
extract must have one oracle declaration (same kind, identifier and line) and
one shape, or this fails. The label record is
{key, line, doc_line, doc_end_line, shape, truth}; truth is
native:<tool>@<version>.
"""
import json
import sys

KIND = {"GoFunc": "func", "GoMethod": "method", "GoType": "type", "GoInterface": "type",
        "GoField": "field", "GoConst": "const", "GoVar": "var"}

oracle = json.load(open(sys.argv[1]))
symbols = json.load(open(sys.argv[2]))["files"][0]["result"]["symbols"]
shapes = json.load(open(sys.argv[3]))
truth = "native:%s@%s" % (oracle["tool"], oracle["version"])
by = {}
for d in oracle["decls"]:
    by.setdefault((d["kind"], d["name"], d["line"]), []).append(d)
out = []
for s in symbols:
    k = (KIND[s["kind"]], s["name"].split(".")[-1], s["line"])
    m = by.get(k, [])
    if len(m) != 1:
        sys.exit("symbol %s %s: %d oracle declarations" % (s["key"], k, len(m)))
    if s["key"] not in shapes:
        sys.exit("symbol %s has no shape" % s["key"])
    out.append({"key": s["key"], "line": s["line"], "doc_line": m[0]["doc_line"],
                "doc_end_line": m[0]["doc_end_line"], "shape": shapes[s["key"]], "truth": truth})
out.sort(key=lambda r: (r["line"], r["key"]))
json.dump(out, sys.stdout, indent=1)
print()
