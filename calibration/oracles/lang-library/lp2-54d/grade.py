"""Grade one `fathom-lang callkeys -tables` report against one native record.

usage: python3 -I grade.py DIALECT ENGINE.json NATIVE.json

DIALECT is go, py or js, the prefix of the row ids it judges. A site matches when path, row and
byte span are equal. A matched literal must have the native key unless the engine withheld it.
Calls the native record classes omitted are left out on both sides. When the record lists files,
engine sites in other files have no verdict.
"""

import json
import sys

ENDINGS = {"go": (".go",), "py": (".py",), "js": (".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs")}


def main(dialect, engine, native):
    report = json.load(open(engine))
    record = json.load(open(native))
    at = lambda s, r: (s["path"], s["row"], r["start_byte"], r["end_byte"])
    every = {at(s, {"start_byte": s["start"], "end_byte": s["end"]}): s for s in record["sites"]}
    omitted = {k for k, s in every.items() if s["class"] == "omitted"}
    want = {k: s for k, s in every.items() if k not in omitted}
    got = {at(s, s["range"]): s for s in report["sites"] if s["row"].startswith(dialect + "-")}
    outside = set()
    if record["files"] is not None:
        outside = {k for k in got if k[0] not in set(record["files"])}
    for k in omitted | outside:
        got.pop(k, None)
    matched = got.keys() & want.keys()
    false_literal = [
        k for k, s in got.items()
        if s["class"] == "literal" and (want.get(k, {}).get("class") != "literal" or want[k]["key"] != s["key"])
    ]
    lost = [k for k in matched if want[k]["class"] == "literal" and got[k]["class"] not in ("literal", "withheld")]
    print("native", len(want), "not_literal", sum(s["class"] != "literal" for s in want.values()))
    print("engine", len(got), "matched", len(matched), "false_literal", len(false_literal))
    print("omitted", len(omitted), "outside_typed_files", len(outside), "literal_not_read", len(lost))
    for cls in ("computed", "withheld", "unresolved"):
        print(cls, sum(s["class"] == cls for s in got.values()))
    for title, keys in (("extra", got.keys() - want.keys()), ("missed", want.keys() - got.keys()),
                        ("false_literal", false_literal), ("lost", lost)):
        for key in sorted(keys):
            print(title, *key)
    for skip in report["skipped"]:
        if skip["reason"] != "unmeasured-dialect" and skip["path"].endswith(ENDINGS[dialect]):
            print("skipped", skip["path"], skip["reason"])


if __name__ == "__main__":
    main(*sys.argv[1:])
