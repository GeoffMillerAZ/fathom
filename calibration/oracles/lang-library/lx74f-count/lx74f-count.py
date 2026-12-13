"""The native LX-74f count (T146-R3, R4): what the corrected design would answer, before any product change.

No product run. Two modules: the independent oracle `lx74f-oracle.cjs` and the predictor `lx74f_predict.py`. The
unchanged LX-74d native oracle (`../lx74d-holdout/lx74d-native.cjs`) runs beside them, read only, for the reader's
skip rule and as a check on the extents both oracles compute.

Order, each step complete before the next starts:
1. Record every source digest, before any revision is read (`digests.json`).
2. Reproduce T143-R1 from the two oracles alone, with no predictor loaded or called: 15,873 excluded repeat
   endpoints, 31 revisions and 190 container headings on the three later subjects (`reproduce.json`, with every
   excluded revision). Any difference stops here (exit 3).
3. Load the predictor and count every revision of the selection. Every member's disposition goes to the receipt
   `members.jsonl.gz`, one line per revision. If the predictor raises, `stop.json` names the revision and the error
   (exit 5), and the reproduction stands.
4. Compute `count.json` from the receipt alone. `replay OUT` recomputes it from the receipt and compares.

Exit 4 if a check of step 3 fails, after every output is written: the two oracles disagree on a shared field, or the
predictor differs from the LX-74d counter on a revision with no container heading.
"""
import argparse
import base64
import collections
import gzip
import hashlib
import importlib.util
import json
import subprocess
import sys
import traceback
from pathlib import Path

HERE = Path(__file__).resolve().parent
_SPEC = importlib.util.spec_from_file_location("lx74d_count", HERE.parent / "lx74d-holdout" / "lx74d-count.py")
COUNT = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(COUNT)
REPRODUCE = {"excluded_n1": 15873, "excluded_revisions": 31, "container_headings": 190}
REPRODUCE_SUBJECTS = ("S1", "S2", "S3")
FLOOR_MEMBERS, FLOOR_FILES, FLOOR_PER_FILE = 30, 2, 5
SHARED = ("name", "level", "start", "end", "spanStart", "spanEnd", "body", "rawBody", "heading")
# One member of the receipt, in this order.
MEMBER = ("side", "index", "start", "name", "cause", "stratum", "outcome", "rule", "repeat", "floor", "name_disjunct",
          "class")


def load(path, name):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


class Lines:
    def __init__(self, args):
        self.p = subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def ask(self, obj):
        self.p.stdin.write(json.dumps(obj).encode() + b"\n")
        self.p.stdin.flush()
        line = self.p.stdout.readline()
        if not line:
            raise RuntimeError(f"{Path(self.p.args[1]).name} ended early")
        return json.loads(line)

    def close(self):
        self.p.stdin.close()
        if self.p.wait():
            raise RuntimeError(f"{Path(self.p.args[1]).name} failed")


class Blobs:
    def __init__(self, root):
        self.p = subprocess.Popen(["git", "-C", root, "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def blob(self, oid):
        self.p.stdin.write(oid.encode() + b"\n")
        self.p.stdin.flush()
        row = self.p.stdout.readline().split()
        if len(row) != 3 or row[0].decode() != oid or row[1] != b"blob":
            raise ValueError("unverified blob")
        n = int(row[2])
        data = self.p.stdout.read(n)
        if len(data) != n or self.p.stdout.read(1) != b"\n":
            raise ValueError("short blob")
        return data

    def close(self):
        self.p.stdin.close()
        self.p.wait()


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def native_usable(side, skip):
    """LX-74d's whole-file usability, from the new oracle (a container heading withholds the file)."""
    if not side["present"]:
        return True
    return bool(side["sections"]) and not side["file_causes"] and not skip and not any(s["container"] for s in side["sections"])


def agreement(ora, nat):
    """Fields both oracles compute; returns a sorted list of disagreement causes."""
    causes = set()
    if ora["present"] != nat["present"]:
        causes.add("present")
    if len(ora["sections"]) != len(nat["sections"]):
        return sorted(causes | {"section-count"})
    for a, b in zip(ora["sections"], nat["sections"]):
        for f in SHARED:
            if a[f] != b[f]:
                causes.add(f)
        if not a["container"] and a["outline_all"] != b["outline"]:
            causes.add("outline_all")
    if native_usable(ora, nat["skip"]) != nat["usable"]:
        causes.add("usable")
    return sorted(causes)


def lx74d_answered(nat):
    """The LX-74d counter's answered endpoints on a revision, as its grade_revision computes them."""
    _, _, _, _, basebyname = COUNT.baseline(nat)
    pathc, _, _, tier_names = COUNT.path_grade(nat)
    labels = ("added", "removed", "clean-pair-no-entry", "changed:both", "changed:level", "changed:body")
    path_answer = sum(v for k, v in pathc.items() if k.endswith(":endpoints") and k[: -len(":endpoints")] in labels)
    return path_answer + sum(v for n, v in basebyname.items() if COUNT.scrubbed(n) not in tier_names)


def revisions(subjects, ora_p, nat_p):
    """Read every revision through both oracles; yields (subject, site, raws, oracle result, native sides)."""
    for subject in subjects:
        blobs = Blobs(subject["root"])
        try:
            for site in subject["files"]:
                raws = [blobs.blob(site[k]) for k in ("before", "after")]
                b64 = [base64.b64encode(r).decode() for r in raws]
                res = ora_p.ask({"path": site["path"], "before": b64[0], "after": b64[1]})
                nat = [nat_p.ask({"path": site["path"], "source": x}) for x in b64]
                yield subject["name"], site, raws, res, nat
        finally:
            blobs.close()


def n1_of(sides, skips):
    """N1 as LX-74d counts it: raw names over every section, containers included; and LX-74d's usability."""
    names = [collections.Counter(x["name"] for x in sd["sections"]) for sd in sides]
    rep = {n for g in names for n, k in g.items() if k >= 2}
    n1 = sum(g.get(n, 0) for g in names for n in rep)
    return rep, n1, all(native_usable(sides[i], skips[i]) for i in (0, 1))


def reproduce(selection, ora_p, nat_p, out, expect):
    """Step 2: the two oracles alone. No predictor is loaded or called here."""
    got = collections.Counter(); rows = []; agree = collections.Counter()
    subjects = [x for x in selection if x["name"] in REPRODUCE_SUBJECTS]
    for name, site, _, res, nat in revisions(subjects, ora_p, nat_p):
        sides = res["sides"]
        for i in (0, 1):
            agree["sides"] += 1
            agree["disagreeing-sides"] += bool(agreement(sides[i], nat[i]))
        _, n1, usable = n1_of(sides, [x["skip"] for x in nat])
        got["revisions"] += 1
        if not usable and n1 > 0:
            containers = sum(x["container"] for sd in sides for x in sd["sections"])
            got["excluded_revisions"] += 1; got["excluded_n1"] += n1; got["container_headings"] += containers
            rows.append({"subject": name, "path": site["path"], "before": site["before"], "after": site["after"],
                         "n1": n1, "container_headings": containers,
                         "file_causes": [sd["file_causes"] for sd in sides]})
    numbers = {k: got[k] for k in expect}
    diff = {k: [expect[k], numbers[k]] for k in expect if expect[k] != numbers[k]}
    doc = {"expected": expect, "got": numbers, "differences": diff, "revisions_read": got["revisions"],
           "oracle_agreement": dict(agree), "excluded": rows}
    (out / "reproduce.json").write_text(json.dumps(doc, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"reproduce": numbers, "differences": diff}, sort_keys=True), flush=True)
    return not diff, {(r["subject"], r["path"], r["before"], r["after"]) for r in rows}


def receipt_row(P, k, name, site, raws, res, nat, excluded_ids):
    """Step 3 for one revision: every member's predicted disposition."""
    sides, strata = res["sides"], res["strata"]
    skips = [x["skip"] for x in nat]
    agree = [agreement(sides[i], nat[i]) for i in (0, 1)]
    rep, n1, usable = n1_of(sides, skips)
    states, members, classes = P.predict(sides, raws, skips)
    containers_any = any(x["container"] for sd in sides for x in sd["sections"])
    lx74d = None
    if not containers_any and all(x["usable"] for x in nat):
        lx74d = [sum(o in P.ANSWERED for _, _, o, _ in members), lx74d_answered(nat)]
    first = [min((x["start"] for x in sd["sections"] if x["container"]), default=None) for sd in sides]
    cnames = [{COUNT.scrubbed(x["name"]) for x in sd["sections"] if x["container"]} for sd in sides]
    rows = []
    for i, j, outcome, rule in members:
        x = sides[i]["sections"][j]
        cause = x["cause"]
        if cause is None:
            stratum = strata.get(f"{i}:{x['start']}")
            if stratum is None:
                raise ValueError("an admitted section with no stratum")
        else:
            stratum = cause if cause in ("container-heading", "meets-heading-list") else "file-withheld"
        floor, disjunct = None, False
        # Floors of item e as T146-R6 words them: document order alone.
        if cause is None and states[i] == "partial" and x["body"]:
            disjunct = COUNT.scrubbed(x["name"]) in cnames[i]
            if first[i] is not None and x["start"] > first[i] and outcome in P.ANSWERED:
                floor = ["\x1f".join(x["_path"]), hashlib.sha256("\n".join(x["body"]).encode()).hexdigest()]
        rows.append([i, j, x["start"], x["name"], cause, stratum, outcome, rule, int(x["name"] in rep), floor, disjunct,
                     classes.get((i, j))])
    rid = (name, site["path"], site["before"], site["after"])
    return {"k": k, "subject": name, "path": site["path"], "before": site["before"], "after": site["after"],
            "states": states, "n1": n1, "usable": usable, "excluded": rid in excluded_ids,
            "agreement": agree, "lx74d": lx74d, "members": rows}


def bump(d, *keys, by=1):
    for k in keys[:-1]:
        d = d.setdefault(k, {})
    d[keys[-1]] = d.get(keys[-1], 0) + by


def aggregate(rows, answered):
    """Step 4: count.json from the receipt alone."""
    census, admission, outcomes, suppressed, statuses, ex, checks = {}, {}, {}, {}, {}, {}, collections.Counter()
    floors = {"core": collections.defaultdict(set), "candidate": collections.defaultdict(set)}
    disjunct = collections.Counter(); ex_revisions = []; disagreements = []; reproduced = collections.Counter()
    for r in rows:
        name = r["subject"]
        bump(census, name, "revisions"); bump(census, name, "n1_all", by=r["n1"])
        bump(census, name, "n1_usable", by=r["n1"] if r["usable"] else 0)
        for st in r["states"]:
            bump(statuses, name, st)
        for i, causes in enumerate(r["agreement"]):
            checks["sides"] += 1
            if causes:
                checks["oracle-disagreement-sides"] += 1
                disagreements.append({"k": r["k"], "side": i, "causes": causes})
        if r["lx74d"] is not None:
            checks["lx74d-compared-revisions"] += 1
            if r["lx74d"][0] != r["lx74d"][1]:
                checks["lx74d-differing-revisions"] += 1
                disagreements.append({"k": r["k"], "predictor": r["lx74d"][0], "lx74d": r["lx74d"][1]})
        partial = "partial" in r["states"]
        got_answer = got_answer_ex = 0
        if r["excluded"]:
            reproduced["excluded_revisions"] += 1; reproduced["excluded_n1"] += r["n1"]
        for m in (dict(zip(MEMBER, row)) for row in r["members"]):
            ok = m["outcome"] in answered
            got_answer += ok
            st = m["stratum"]
            if r["excluded"] and m["cause"] == "container-heading":
                reproduced["container_headings"] += 1
            for scope in (name, "pooled"):
                bump(outcomes, scope, st, m["outcome"])
                if m["repeat"]:
                    bump(outcomes, scope + ":repeat", st, m["outcome"])
                    bump(admission, scope, "repeat_endpoints")
                    if m["cause"] is None and r["states"][m["side"]] in ("whole", "partial"):
                        bump(admission, scope, "admitted"); bump(admission, scope, "admitted:" + st)
                if partial:
                    bump(suppressed, scope, st, "members_in_partial_revisions")
                    if m["rule"] == "rule1-suppressed":
                        bump(suppressed, scope, st, "suppressed")
            if r["excluded"] and m["repeat"]:
                got_answer_ex += ok
                for scope in ("pooled", f"{name}:{r['path']}"):
                    bump(ex, scope, m["outcome"]); bump(ex, scope, "endpoints"); bump(ex, scope, "answered", by=int(ok))
            if m["name_disjunct"]:
                disjunct[st] += 1
            # T148-R4: the predictor's class equals the oracle's stratum on every member, and no candidate is answered.
            if m["cause"] is None:
                checks["classified-members"] += 1
                if m["class"] != st:
                    checks["class-differing-members"] += 1
                    disagreements.append({"k": r["k"], "side": m["side"], "start": m["start"], "class": m["class"], "stratum": st})
                if st == "candidate" and ok:
                    checks["candidate-answered-members"] += 1
            if m["floor"] is not None:
                floors[st][(name, r["path"])].add((name, r["path"], m["floor"][0], m["floor"][1]))
        if r["excluded"]:
            ex_revisions.append({"k": r["k"], "subject": name, "path": r["path"], "states": r["states"],
                                 "answered_members": got_answer, "answered_excluded": got_answer_ex})

    def floor_doc(by_file):
        per = {f"{x}:{f}": len(t) for (x, f), t in sorted(by_file.items())}
        n = sum(per.values()); files5 = sum(1 for v in per.values() if v >= FLOOR_PER_FILE)
        return {"members": n, "files": per, "files_with_5": files5, "met": n >= FLOOR_MEMBERS and files5 >= FLOOR_FILES}

    pooled = ex.get("pooled", {})
    line = {"pooled": {"endpoints": pooled.get("endpoints", 0), "answered": pooled.get("answered", 0)},
            "files": {k: {"endpoints": v["endpoints"], "answered": v["answered"]} for k, v in sorted(ex.items()) if k != "pooled"}}
    halves = [line["pooled"]] + list(line["files"].values())
    line["half_met"] = all(2 * h["answered"] >= h["endpoints"] for h in halves)
    floor_docs = {k: floor_doc(v) for k, v in floors.items()}
    line["floors_met"] = all(d["met"] for d in floor_docs.values())
    line["met"] = line["half_met"] and line["floors_met"]
    return {"reproduce_from_receipt": dict(reproduced), "census": census, "statuses": statuses, "admission": admission,
            "outcomes": outcomes, "suppressed": suppressed, "excluded_endpoints": ex,
            "excluded_revisions": {"count": len(ex_revisions),
                                   "no_answered_member": sum(x["answered_members"] == 0 for x in ex_revisions),
                                   "no_answered_excluded_endpoint": sum(x["answered_excluded"] == 0 for x in ex_revisions),
                                   "rows": ex_revisions},
            "floors": floor_docs, "r6_name_disjunct_admitted_members": dict(sorted(disjunct.items())),
            "line_T146_R4": line, "checks": dict(sorted(checks.items())), "disagreements": disagreements}


def read_receipt(out):
    with gzip.open(out / "members.jsonl.gz", "rt") as f:
        for line in f:
            yield json.loads(line)


def replay(out, predictor):
    P = load(predictor, "lx74f_predict")
    again = aggregate(read_receipt(out), P.ANSWERED)
    stored = json.loads((out / "count.json").read_text())
    same = json.loads(json.dumps(again, sort_keys=True)) == stored
    print(json.dumps({"replay_equal": same}), flush=True)
    return 0 if same else 6


def main():
    if sys.argv[1:2] == ["replay"]:
        return replay(Path(sys.argv[2]), Path(sys.argv[3]) if len(sys.argv) > 3 else HERE / "lx74f_predict.py")
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    for a in ("selection", "node", "runtime", "out"):
        p.add_argument(a, type=Path)
    # Test hooks only; the sealed run passes neither.
    p.add_argument("--predictor", type=Path, default=HERE / "lx74f_predict.py")
    p.add_argument("--expect", type=json.loads, default=REPRODUCE)
    a = p.parse_args()
    a.out.mkdir()
    oracle, native = HERE / "lx74f-oracle.cjs", HERE.parent / "lx74d-holdout" / "lx74d-native.cjs"
    sources = {"lx74f-oracle.cjs": oracle, "predictor": a.predictor, "lx74f-count.py": Path(__file__),
               "lx74d-native.cjs": native, "lx74d-count.py": HERE.parent / "lx74d-holdout" / "lx74d-count.py",
               "t53-native.cjs": a.runtime / "t53-native.cjs", "skip.cjs": a.runtime / "skip.cjs",
               "node": a.node, "selection": a.selection}
    digests = {k: sha(v) for k, v in sorted(sources.items())}
    (a.out / "digests.json").write_text(json.dumps(digests, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"digests": digests}, sort_keys=True), flush=True)
    selection = json.loads(a.selection.read_bytes())["selection"]

    def procs():
        return (Lines([str(a.node), str(oracle), str(a.runtime), str(HERE.parent / "lx74d-holdout")]),
                Lines([str(a.node), str(native), str(a.runtime)]))

    ora_p, nat_p = procs()
    try:
        ok, excluded_ids = reproduce(selection, ora_p, nat_p, a.out, a.expect)
    finally:
        ora_p.close(); nat_p.close()
    if not ok:
        return 3

    P = load(a.predictor, "lx74f_predict")
    ora_p, nat_p = procs()
    k = 0
    try:
        with gzip.GzipFile(a.out / "members.jsonl.gz", "xb", mtime=0) as f:
            for name, site, raws, res, nat in revisions(selection, ora_p, nat_p):
                k += 1
                try:
                    row = receipt_row(P, k, name, site, raws, res, nat, excluded_ids)
                except Exception as e:
                    stop = {"k": k, "subject": name, "path": site["path"], "before": site["before"],
                            "after": site["after"], "error": repr(e), "trace": traceback.format_exc().splitlines()[-6:]}
                    (a.out / "stop.json").write_text(json.dumps(stop, indent=1, sort_keys=True) + "\n")
                    print(json.dumps({"stop": stop["error"], "k": k}), flush=True)
                    return 5
                f.write((json.dumps(row, sort_keys=True, separators=(",", ":")) + "\n").encode())
    finally:
        ora_p.close(); nat_p.close()

    summary = aggregate(read_receipt(a.out), P.ANSWERED)
    (a.out / "count.json").write_text(json.dumps(summary, indent=1, sort_keys=True) + "\n")
    line = summary["line_T146_R4"]
    print(json.dumps({"revisions": k, "checks": summary["checks"], "line": {"pooled": line["pooled"], "met": line["met"]},
                      "floors": {x: v["members"] for x, v in summary["floors"].items()}}, sort_keys=True), flush=True)
    c = summary["checks"]
    failed = ("oracle-disagreement-sides", "lx74d-differing-revisions", "class-differing-members", "candidate-answered-members")
    return 4 if any(c.get(k) for k in failed) else 0


if __name__ == "__main__":
    sys.exit(main())
