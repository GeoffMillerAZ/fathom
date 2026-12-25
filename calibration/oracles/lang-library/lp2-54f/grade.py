"""Grade one `fathom-lang callkeys -table crypto` report against the native record.

usage: python3 -I grade.py go|py ENGINE.json NATIVE.json [FILES]

A site matches when path, row and byte span are equal, and is exact when class, algorithm and key
size are equal too. FILES limits the judged engine sites to the files the native record loaded.
"""

import json
import pathlib
import sys


def main(dialect, engine, native, files=None):
    report = json.load(open(engine))
    judged = set(pathlib.Path(files).read_text().split("\n")) if files else None
    table = json.loads((pathlib.Path(__file__).resolve().parents[4] / "pkg/lang/view/calltables/crypto.json").read_text())
    closed = set(table["algorithms"])
    want = {(s["path"], s["row"], s["start"], s["end"]): s for s in json.load(open(native))}
    all_got = {
        (s["path"], s["row"], s["range"]["start_byte"], s["range"]["end_byte"]): s
        for s in report["sites"]
        if s["row"].startswith(dialect + "-")
    }
    got = {k: s for k, s in all_got.items() if judged is None or k[0] in judged}
    matched = got.keys() & want.keys()

    def value(s):
        return s["class"], s.get("algorithm"), s.get("key_size")

    wrong = [k for k in matched if value(got[k]) != value(want[k])]
    outside = [k for k, s in all_got.items() if "key" in s or s.get("algorithm") not in closed | {None}]
    argument_rows = {r["id"] for r in table["rows"] if r["form"] != "fixed"}
    print("native", len(want), "with_argument", sum(k[1] in argument_rows for k in want))
    print("engine", len(got), "outside_judged_files", len(all_got) - len(got))
    print("matched", len(matched), "exact", len(matched) - len(wrong), "printed_outside_list", len(outside))
    print("precision", round((len(matched) - len(wrong)) / max(len(got), 1), 4),
          "recall", round((len(matched) - len(wrong)) / max(len(want), 1), 4))
    for cls in ("literal", "computed", "withheld", "unresolved"):
        print(cls, sum(s["class"] == cls for s in got.values()))
    for title, keys in (("extra", got.keys() - want.keys()), ("missed", want.keys() - got.keys()), ("wrong", wrong)):
        for key in sorted(keys):
            print(title, *key)


if __name__ == "__main__":
    main(*sys.argv[1:])
