"""Grade the TypeScript and JavaScript sites of one `fathom-lang callkeys` report against the native record.

usage: python3 -I grade.py ENGINE.json NATIVE.json

A site matches when path, row and byte span are equal. A matched literal must have the native key
unless the engine withheld it. Sites in a file without a native site are judged too, except files
the native record could not parse, which the oracle names on stderr and this program lists.
"""

import json
import sys


def main(engine, native):
    report = json.load(open(engine))
    want = {(s["path"], s["row"], s["start"], s["end"]): s for s in json.load(open(native))}
    got = {
        (s["path"], s["row"], s["range"]["start_byte"], s["range"]["end_byte"]): s
        for s in report["sites"]
        if s["row"].startswith("js-")
    }
    matched = got.keys() & want.keys()
    wrong_key = [k for k in matched if got[k]["class"] == "literal" and got[k].get("key") != want[k].get("key")]
    false_literal = [k for k, s in got.items() if s["class"] == "literal" and want.get(k, {}).get("class") != "literal"]
    lost_literal = [k for k in matched if want[k]["class"] == "literal" and got[k]["class"] not in ("literal", "withheld")]
    print("native", len(want), "not_literal", sum(s["class"] != "literal" for s in want.values()))
    print("engine", len(got), "matched", len(matched), "false_literal", len(false_literal), "wrong_key", len(wrong_key))
    print("literal_not_read", len(lost_literal))
    for cls in ("computed", "whole", "withheld", "unresolved"):
        print(cls, sum(s["class"] == cls for s in got.values()))
    for title, keys in (("extra", got.keys() - want.keys()), ("missed", want.keys() - got.keys()), ("lost", lost_literal)):
        for key in sorted(keys):
            print(title, *key)
    skips = [s for s in report["skipped"] if s["reason"] != "unmeasured-dialect" and s["path"].endswith((".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"))]
    for skip in skips:
        print("skipped", skip["path"], skip["reason"])


if __name__ == "__main__":
    main(*sys.argv[1:])
