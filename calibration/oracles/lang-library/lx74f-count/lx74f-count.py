"""The native LX-74f count (T146-R3, R4): what the corrected design would answer, before any product change.

No product run. Two modules: the independent oracle `lx74f-oracle.cjs` and the predictor `lx74f_predict.py`. The
unchanged LX-74d native oracle (`../lx74d-holdout/lx74d-native.cjs`) runs beside them, read only, for the reader's
skip rule and as a check on the extents both oracles compute.

Order:
1. Record every source digest, before any revision is read.
2. Reproduce T143-R1 on the three later subjects: 15,873 excluded repeat endpoints, 31 revisions, 190 container
   headings. Any difference stops the count (exit 3) and is written by cause.
3. Count every revision of the selection.

Exit 4 if a check of step 3 fails, after every output is written: the two oracles disagree on a shared field, or the
predictor differs from the LX-74d counter on a revision with no container heading.
"""
import argparse
import base64
import collections
import hashlib
import importlib.util
import json
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
_SPEC = importlib.util.spec_from_file_location("lx74f_predict", HERE / "lx74f_predict.py")
P = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(P)
COUNT = P.COUNT
REPRODUCE = {"excluded_n1": 15873, "excluded_revisions": 31, "container_headings": 190}
REPRODUCE_SUBJECTS = ("S1", "S2", "S3")
FLOOR_MEMBERS, FLOOR_FILES, FLOOR_PER_FILE = 30, 2, 5
SHARED = ("name", "level", "start", "end", "spanStart", "spanEnd", "body", "rawBody", "heading")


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


def tree():
    return collections.defaultdict(tree)


def plain(d):
    if isinstance(d, collections.Counter):
        return dict(sorted(d.items()))
    if isinstance(d, dict):
        return {str(k): plain(v) for k, v in sorted(d.items(), key=lambda kv: str(kv[0]))}
    return d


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


def main():
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    for a in ("selection", "node", "runtime", "out"):
        p.add_argument(a, type=Path)
    a = p.parse_args()
    a.out.mkdir()
    oracle, native = HERE / "lx74f-oracle.cjs", HERE.parent / "lx74d-holdout" / "lx74d-native.cjs"
    sources = {"lx74f-oracle.cjs": oracle, "lx74f_predict.py": HERE / "lx74f_predict.py", "lx74f-count.py": Path(__file__),
               "lx74d-native.cjs": native, "lx74d-count.py": HERE.parent / "lx74d-holdout" / "lx74d-count.py",
               "t53-native.cjs": a.runtime / "t53-native.cjs", "skip.cjs": a.runtime / "skip.cjs",
               "node": a.node, "selection": a.selection}
    digests = {k: sha(v) for k, v in sorted(sources.items())}
    (a.out / "digests.json").write_text(json.dumps(digests, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"digests": digests}, sort_keys=True), flush=True)

    plan = json.loads(a.selection.read_bytes())
    subjects = sorted(plan["selection"], key=lambda s: (s["name"] not in REPRODUCE_SUBJECTS, plan["selection"].index(s)))
    ora_p = Lines([str(a.node), str(oracle), str(a.runtime), str(HERE.parent / "lx74d-holdout")])
    nat_p = Lines([str(a.node), str(native), str(a.runtime)])

    repro = collections.Counter(); repro_files = collections.Counter(); excluded_ids = set()
    census = tree(); admission = tree(); outcomes = tree(); suppressed = tree(); statuses = tree()
    checks = collections.Counter(); disagreements = []
    ex = tree(); ex_revisions = []
    floors = {"core": collections.defaultdict(set), "candidate": collections.defaultdict(set)}
    r6_disjunct = collections.Counter()
    rows_f = (a.out / "rows.jsonl").open("x")
    reproduced = False

    def reproduce():
        got = {k: repro[k] for k in REPRODUCE}
        diff = {k: [REPRODUCE[k], got[k]] for k in REPRODUCE if REPRODUCE[k] != got[k]}
        doc = {"expected": REPRODUCE, "got": got, "differences": diff,
               "files": [[s, f, n] for (s, f), n in sorted(repro_files.items())]}
        (a.out / "reproduce.json").write_text(json.dumps(doc, indent=1, sort_keys=True) + "\n")
        print(json.dumps({"reproduce": got, "differences": diff}, sort_keys=True), flush=True)
        return not diff

    try:
        for subject in subjects:
            if subject["name"] not in REPRODUCE_SUBJECTS and not reproduced:
                if not reproduce():
                    return 3
                reproduced = True
            name = subject["name"]
            blobs = Blobs(subject["root"])
            try:
                for site in subject["files"]:
                    path = site["path"]
                    raws = [blobs.blob(site[k]) for k in ("before", "after")]
                    b64 = [base64.b64encode(r).decode() for r in raws]
                    res = ora_p.ask({"path": path, "before": b64[0], "after": b64[1]})
                    sides, strata = res["sides"], res["strata"]
                    nat = [nat_p.ask({"path": path, "source": s}) for s in b64]
                    skips = [n["skip"] for n in nat]
                    for i in (0, 1):
                        causes = agreement(sides[i], nat[i])
                        checks["sides"] += 1
                        if causes:
                            checks["oracle-disagreement-sides"] += 1
                            disagreements.append({"subject": name, "path": path, "side": i, "causes": causes,
                                                  "blob": site[("before", "after")[i]]})
                    # N1 as LX-74d counts it: raw names over every section, containers included.
                    names = [collections.Counter(s["name"] for s in sd["sections"]) for sd in sides]
                    rep = {n for g in names for n, k in g.items() if k >= 2}
                    n1 = sum(g.get(n, 0) for g in names for n in rep)
                    usable = all(native_usable(sides[i], skips[i]) for i in (0, 1))
                    census[name]["n1_all"] = census[name].get("n1_all", 0) + n1
                    census[name]["n1_usable"] = census[name].get("n1_usable", 0) + (n1 if usable else 0)
                    census[name]["revisions"] = census[name].get("revisions", 0) + 1
                    rid = (name, path, site["before"], site["after"])
                    excluded = (not usable) and n1 > 0 and name in REPRODUCE_SUBJECTS
                    if excluded:
                        repro["excluded_revisions"] += 1
                        repro["excluded_n1"] += n1
                        repro["container_headings"] += sum(s["container"] for sd in sides for s in sd["sections"])
                        repro_files[(name, path)] += n1
                        excluded_ids.add(rid)
                    states, members = P.predict(sides, raws, skips)
                    containers_any = any(s["container"] for sd in sides for s in sd["sections"])
                    for st in states:
                        statuses[name][st] = statuses[name].get(st, 0) + 1
                    if not containers_any and all(n["usable"] for n in nat):
                        mine = sum(o in P.ANSWERED for _, _, o, _ in members)
                        theirs = lx74d_answered(nat)
                        checks["lx74d-compared-revisions"] += 1
                        if mine != theirs:
                            checks["lx74d-differing-revisions"] += 1
                            disagreements.append({"subject": name, "path": path, "predictor": mine, "lx74d": theirs,
                                                  "before": site["before"], "after": site["after"]})
                    partial_rev = "partial" in states
                    answered_rev = answered_ex = 0
                    first_container = [min((s["start"] for s in sd["sections"] if s["container"]), default=None) for sd in sides]
                    container_names = [{P.key(s) for s in sd["sections"] if s["container"]} for sd in sides]
                    for i, j, outcome, rule in members:
                        s = sides[i]["sections"][j]
                        cause = s["cause"]
                        stratum = strata.get(f"{i}:{s['start']}") if cause is None else (
                            "container-heading" if cause == "container-heading" else
                            "meets-heading-list" if cause == "meets-heading-list" else "file-withheld")
                        if cause is None and stratum is None:
                            raise ValueError("an admitted section with no stratum")
                        is_rep = s["name"] in rep
                        answered = outcome in P.ANSWERED
                        answered_rev += answered
                        for scope in (name, "pooled"):
                            o = outcomes[scope][stratum]
                            o[outcome] = o.get(outcome, 0) + 1
                            if is_rep:
                                r = outcomes[scope + ":repeat"][stratum]
                                r[outcome] = r.get(outcome, 0) + 1
                                ad = admission[scope]
                                ad["repeat_endpoints"] = ad.get("repeat_endpoints", 0) + 1
                                if cause is None and states[i] in ("whole", "partial"):
                                    ad["admitted"] = ad.get("admitted", 0) + 1
                                    ad["admitted:" + stratum] = ad.get("admitted:" + stratum, 0) + 1
                            if partial_rev:
                                su = suppressed[scope][stratum]
                                su["members_in_partial_revisions"] = su.get("members_in_partial_revisions", 0) + 1
                                if rule == "rule1-suppressed":
                                    su["suppressed"] = su.get("suppressed", 0) + 1
                        if rid in excluded_ids and is_rep:
                            answered_ex += answered
                            for scope in ("pooled", f"{name}:{path}"):
                                e = ex[scope]
                                e[outcome] = e.get(outcome, 0) + 1
                                e["endpoints"] = e.get("endpoints", 0) + 1
                                e["answered"] = e.get("answered", 0) + answered
                        # Floors of item e as T146-R6 words them: document order alone.
                        if cause is None and states[i] == "partial" and s["body"]:
                            if P.key(s) in container_names[i]:
                                r6_disjunct[stratum] += 1
                            if first_container[i] is not None and s["start"] > first_container[i] and answered:
                                body = hashlib.sha256("\n".join(s["body"]).encode()).hexdigest()
                                triple = (name, path, s["_path"], body)
                                floors[stratum][(name, path)].add(triple)
                    if rid in excluded_ids:
                        ex_revisions.append({"subject": name, "path": path, "answered_members": answered_rev,
                                             "answered_excluded": answered_ex, "states": states})
                    rows_f.write(json.dumps({"subject": name, "path": path, "before": site["before"],
                                             "after": site["after"], "states": states, "n1": n1, "usable": usable,
                                             "excluded": rid in excluded_ids,
                                             "outcomes": plain(collections.Counter(o for _, _, o, _ in members))},
                                            sort_keys=True) + "\n")
            finally:
                blobs.close()
    finally:
        rows_f.close()
        for s in (ora_p, nat_p):
            s.close()
    if not reproduced and not reproduce():
        return 3

    def floor_doc(by_file):
        per = {f"{s}:{f}": len(t) for (s, f), t in sorted(by_file.items())}
        members = sum(per.values())
        files5 = sum(1 for n in per.values() if n >= FLOOR_PER_FILE)
        return {"members": members, "files": per, "files_with_5": files5,
                "met": members >= FLOOR_MEMBERS and files5 >= FLOOR_FILES}

    line = {}
    pooled = ex["pooled"]
    line["pooled"] = {"endpoints": pooled.get("endpoints", 0), "answered": pooled.get("answered", 0)}
    line["files"] = {k: {"endpoints": v["endpoints"], "answered": v["answered"]} for k, v in sorted(ex.items()) if k != "pooled"}
    halves = [line["pooled"]] + list(line["files"].values())
    line["met"] = all(2 * h["answered"] >= h["endpoints"] for h in halves) and all(floor_doc(floors[k])["met"] for k in floors)
    summary = {
        "reproduce": {k: repro[k] for k in REPRODUCE},
        "census": plain(census), "statuses": plain(statuses), "admission": plain(admission),
        "outcomes": plain(outcomes), "suppressed": plain(suppressed),
        "excluded_endpoints": plain(ex),
        "excluded_revisions": {"count": len(ex_revisions),
                               "no_answered_member": sum(r["answered_members"] == 0 for r in ex_revisions),
                               "no_answered_excluded_endpoint": sum(r["answered_excluded"] == 0 for r in ex_revisions),
                               "rows": ex_revisions},
        "floors": {k: floor_doc(v) for k, v in floors.items()},
        "r6_name_disjunct_admitted_members": plain(r6_disjunct),
        "line_T146_R4": line,
        "checks": plain(checks), "disagreements": disagreements[:200],
    }
    (a.out / "count.json").write_text(json.dumps(summary, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"checks": plain(checks), "line": {"pooled": line["pooled"], "met": line["met"]},
                      "floors": {k: v["members"] for k, v in summary["floors"].items()}}, sort_keys=True), flush=True)
    failed = checks["oracle-disagreement-sides"] or checks["lx74d-differing-revisions"]
    return 4 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
