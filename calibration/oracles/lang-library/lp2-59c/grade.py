"""Grade saved envjoin answers against sheet.tsv. usage: python3 -I grade.py WORK

WORK holds SUBJECT.json, the output of `fathom-lang envjoin -root` for each subject of subjects.json."""

import collections
import importlib.util
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent


def sheet_rows(here):
    spec = importlib.util.spec_from_file_location("pack", pathlib.Path(__file__).resolve().parent / "pack.py")
    packed = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(packed)
    return packed.unpack(here).splitlines()[1:]


def main(work):
    work = pathlib.Path(work)
    pairs, keys = {}, {}
    for line in sheet_rows(HERE):
        f = line.split("\t")
        if f[2] == "pair":
            pairs[f[0], f[3], f[4], int(f[5]), f[6], int(f[7])] = f[8]
        else:
            keys[f[0], f[2], f[3]] = f[8]
    total = collections.Counter()
    yes = {}
    reasons = collections.defaultdict(collections.Counter)
    print("project outcomes pairs:yes/no/unlabelled written:yes/no/unlabelled read:yes/no/unlabelled")
    for s in json.loads((HERE / "subjects.json").read_text()):
        repo = s["repository"]
        saved = work / (s["subject"] + ".json")
        if not saved.exists() or not saved.stat().st_size:
            print(s["subject"], "no answer")
            continue
        doc = json.loads(saved.read_text())
        c = collections.Counter()
        for k in doc["keys"]:
            c[k["outcome"]] += 1
            if k["outcome"] == "unknown":
                side = "written-only" if not k["readers"] else "read-only" if not k["writers"] else "both"
                for reason in k["reasons"]:
                    reasons[side][reason] += 1
                reasons[side]["(keys)"] += 1
            elif k["outcome"] == "matched":
                for pair in k["candidates"]:
                    w, r = k["writers"][pair["writer"]], k["readers"][pair["reader"]]
                    at = (repo, k["key"], w["path"], w.get("line", 0), r["path"], r["range"]["line"])
                    c["candidates"] += 1
                    c["pair:" + pairs.get(at, "none")] += 1
            else:
                kind = k["outcome"].split("-")[0]
                c[kind + ":" + keys.get((repo, kind, k["key"]), "none")] += 1
        total += c
        yes[s["subject"]] = c["pair:yes"]
        show(s["subject"], c)
    show("total", total)
    for name, subject_yes in sorted(yes.items()):
        print("labelled-yes share", name, subject_yes, "of", total["pair:yes"])
    for side, counted in sorted(reasons.items()):
        print("unknown", side, dict(sorted(counted.items())))


def show(name, c):
    outcomes = "/".join(str(c[o]) for o in ("matched", "written-unmatched", "read-unmatched", "unknown"))
    cells = ["/".join(str(c[kind + ":" + v]) for v in ("yes", "no", "none")) for kind in ("pair", "written", "read")]
    print(name, outcomes, "candidates", c["candidates"], *cells)


if __name__ == "__main__":
    main(*sys.argv[1:])
