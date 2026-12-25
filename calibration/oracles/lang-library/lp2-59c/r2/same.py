"""Keep the pairs a reader takes as matched, and count every pair by its program answer.

usage: python3 -I same.py WORK OUT

A matched pair is a candidate of a matched key whose program is `same`. OUT holds the answers with the other
candidates removed, for grade.py."""

import collections
import importlib.util
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent


def sheet_rows(here):
    spec = importlib.util.spec_from_file_location("pack", pathlib.Path(__file__).resolve().parent.parent / "pack.py")
    packed = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(packed)
    return packed.unpack(here).splitlines()[1:]


def main(work, out):
    work, out = pathlib.Path(work), pathlib.Path(out)
    out.mkdir(exist_ok=True)
    labels = {}
    for line in sheet_rows(HERE):
        f = line.split("\t")
        if f[2] == "pair":
            labels[f[0], f[3], f[4], int(f[5]), f[6], int(f[7])] = f[8]
    counts, keys = collections.Counter(), collections.Counter()
    for s in json.loads((HERE / "subjects.json").read_text()):
        doc = json.loads((work / (s["subject"] + ".json")).read_text())
        for k in doc["keys"]:
            keys["all"] += 1
            keys["unknown"] += k["outcome"] == "unknown"
            for pair in k["candidates"]:
                w, r = k["writers"][pair["writer"]], k["readers"][pair["reader"]]
                at = (s["repository"], k["key"], w["path"], w.get("line", 0), r["path"], r["range"]["line"])
                counts[pair["program"], labels.get(at, "none")] += 1
            k["candidates"] = [p for p in k["candidates"] if p["program"] == "same"]
        (out / (s["subject"] + ".json")).write_text(json.dumps(doc))
    for at, count in sorted(counts.items()):
        print("pair", *at, count)
    print("keys", dict(keys))


if __name__ == "__main__":
    main(*sys.argv[1:])
