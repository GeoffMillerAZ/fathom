"""The LX-74f development reading (design note item h, T148-R4 and R5): the product against the oracle and predictor.

A development reading. It passes no row and confirms no claim.

Order (T148-R4, and the foreman's runner review of 14:38:40Z):
1. Record every source digest, the two adapters' included.
2. Reproduce T143-R1 from the two oracles alone (`lx74f-count.py`), stopping on drift (exit 3).
3. The preflight, with no adapter open: every revision of the selection through the oracles and the amended
   predictor. It writes the member receipt, count.json, the T148 reproduction (15,732 answers, the two per-file
   figures, the core floor of 493) and the every-member candidate parity (the predictor's class equals the oracle's
   stratum on every member, and no candidate is answered), with a digest of each revision's inputs (sources,
   oracle answer and both native sides with their skip). Any drift stops
   here (exit 3), before either adapter is started.
4. Only then are both adapters started. Every revision is read again and must match its preflight input digest, in
   order, or the run stops (exit 4).
   - B-admit, both directions and by cause, with each container heading's name and line.
   - B-values on every admitted section.
   - B-delta: the emitted document against the predicted one (the LX-74d B2 grader).
   - B-identical: main's bytes where no side holds a container heading, or a side is skipped.
   - B-replay: the second read's bytes.
   - Candidates: no candidate is answered in the product's document.
5. The same bars on seeded cases, reported apart, and the controls that must fail the grader.

Exit 0 when every bar is zero, every control is rejected and every reproduction holds; otherwise 4, after every output
is written.
"""
import argparse
import base64
import collections
import copy
import gzip
import hashlib
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def load(path, name):
    import importlib.util
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


C = load(HERE / "lx74f-count.py", "lx74f_count")
P = load(HERE / "lx74f_predict.py", "lx74f_predict")
D = load(HERE.parent / "lx74d-holdout" / "lx74d_predict.py", "lx74d_predict")
scrubbed = C.COUNT.scrubbed
REASON = {"no-fingerprint": "no-fingerprint", "unknown-identity": "unknown-identity",
          "unknown-identity-ancestor": "unknown-identity", "unknown-identity-section": "unknown-identity",
          "unknown-identity-tiling": "unknown-identity", "unknown-occurrence": "unknown-occurrence"}
REPRODUCE_T148 = {"answered": 15732, "files": {"S2:CHANGELOG.md": [14628, 14628],
                                                "S3:packages/server/CHANGELOG.md": [1104, 1245]},
                  "core_floor": 493, "core_floor_files": {"S2:CHANGELOG.md": 427, "S3:packages/server/CHANGELOG.md": 66}}


class Adapter:
    def __init__(self, binary):
        self.p = C.subprocess.Popen([str(binary)], stdin=C.subprocess.PIPE, stdout=C.subprocess.PIPE)
        self.n = 0

    def ask(self, path, raws):
        self.n += 1
        req = {"id": self.n, "path": path, "paths": [path, path], "source": [base64.b64encode(x).decode() for x in raws]}
        self.p.stdin.write(json.dumps(req, separators=(",", ":")).encode() + b"\n")
        self.p.stdin.flush()
        line = self.p.stdout.readline()
        if not line:
            raise RuntimeError("adapter ended")
        out = json.loads(line)
        if out["id"] != self.n:
            raise RuntimeError("adapter answered out of order")
        return base64.b64decode(out["document"]), [json.loads(base64.b64decode(x)) if x else {} for x in out["results"]]

    def close(self):
        self.p.stdin.close()
        if self.p.wait():
            raise RuntimeError("adapter failed")


def predicted_document(path, sides, members, emitted, states):
    """The document the rules predict; None when a side is skipped (graded by main's bytes)."""
    if "skipped" in states:
        return None
    owner = Path(path).stem
    doc = {"entries": [], "residuals": [{"record": "<document>", "reason": "outside-exact-scope",
                                         "before": int(sides[0]["present"]), "after": int(sides[1]["present"])}]}
    counts = collections.Counter()
    for i, _, outcome, _ in members:
        if outcome in REASON:
            counts[REASON[outcome], i] += 1
    for kind, name, path_key, b, a in emitted:
        identity = {"dialect": "markdown", "kind": "DocChunk", "name": name, "owner": owner, "occurrence": 1}
        if path_key is not None:
            identity["heading_path"] = list(path_key)
        item = {"kind": kind, "identity": identity}
        if b is not None:
            item["before"] = D.record(sides[0]["sections"][b], owner)
        if a is not None:
            item["after"] = D.record(sides[1]["sections"][a], owner)
        doc["entries"].append(item)
    for reason in sorted({r for r, _ in counts}):
        if counts[reason, 0] or counts[reason, 1]:
            doc["residuals"].append({"record": "symbol", "reason": reason, "before": counts[reason, 0], "after": counts[reason, 1]})
    doc["entries"].sort(key=D.entry_order)
    return doc


def stratum_of(section, strata, i):
    if section["cause"] is None:
        return strata.get(f"{i}:{section['start']}", "unclassified")
    return section["cause"] if section["cause"] in ("container-heading", "meets-heading-list") else "file-withheld"


def grade_sides(sides, strata, results, states):
    """B-admit and B-values: a list of (bar, stratum, issue)."""
    issues = []
    for i, side in enumerate(sides):
        if states[i] in ("absent", "skipped"):
            continue
        chunks = sorted((s for s in (results[i] or {}).get("symbols") or [] if s.get("kind") == "DocChunk"),
                        key=lambda s: s.get("line", 0))
        rows = side["sections"]
        if len(chunks) != len(rows):
            issues.append(("B-admit", "side", "section count differs"))
            continue
        for row, sym in zip(rows, chunks):
            st = row["_stratum"]
            if sym.get("line") != row["start"] or sym.get("name") != scrubbed(row["name"]):
                issues.append(("B-admit", st, "name or line differs"))
                continue
            withheld = sym.get("fingerprint_withheld", "")
            admitted = withheld == "" and sym.get("node") is not None
            cause = row["cause"]
            if cause is None and not admitted:
                issues.append(("B-admit", st, "oracle admits, product withholds"))
            elif cause is not None and admitted:
                issues.append(("B-admit", st, "product admits, oracle withholds"))
            elif cause == "container-heading" and withheld != "container-heading":
                issues.append(("B-admit", st, "container heading not marked container-heading"))
            elif cause is not None and cause != "container-heading" and withheld != "no-exact-node":
                issues.append(("B-admit", st, "withheld section not no-exact-node"))
            if cause is not None and (sym.get("node") is not None or sym.get("signature_fingerprint") or sym.get("body_fingerprint")):
                issues.append(("B-admit", st, "withheld section carries a node or fingerprint"))
            if cause is None and admitted:
                node = sym["node"]
                if (node.get("start_byte"), node.get("end_byte")) != (row["spanStart"], row["spanEnd"]):
                    issues.append(("B-values", st, "span differs"))
                if sym.get("end_line") != row["end"] or sym.get("signature") != f"h{row['level']}":
                    issues.append(("B-values", st, "extent or level differs"))
                if not D.DIGEST.fullmatch(sym.get("signature_fingerprint") or ""):
                    issues.append(("B-values", st, "signature fingerprint is not a digest"))
                body = sym.get("body_fingerprint") or ""
                if bool(row["body"]) != bool(body) or (body and not D.DIGEST.fullmatch(body)):
                    issues.append(("B-values", st, "body fingerprint disagrees with the written body"))
    return issues


def candidate_issues(sides, members, classes, document):
    """T148-R5: every candidate reads residual in the predicted document and in the product's, both directions."""
    issues = []
    spans = [{(s["spanStart"], s["spanEnd"]) for j, s in enumerate(side["sections"]) if classes.get((i, j)) == "candidate"}
             for i, side in enumerate(sides)]
    for i, j, outcome, _ in members:
        if classes.get((i, j)) == "candidate" and outcome in P.ANSWERED:
            issues.append(("candidate", "candidate", "predicted document answers a candidate"))
    for entry in (document or {}).get("entries") or []:
        for i, field in enumerate(("before", "after")):
            node = (entry.get(field) or {}).get("node") or {}
            if (node.get("start_byte"), node.get("end_byte")) in spans[i]:
                issues.append(("candidate", "candidate", "product answers a candidate"))
    return issues


def grade_case(case):
    """Every bar on one case; returns the issues."""
    issues = grade_sides(case["sides"], case["strata"], case["results"], case["states"])
    if case["want"] is not None:
        issues += [("B-delta", case["kind"], x) for x in D.grade_document(case["want"], case["doc"], case["results"], case["sides"])]
    issues += candidate_issues(case["sides"], case["members"], case["classes"], case["doc"])
    return issues


def build_case(name, path, raws, res, nat, cand):
    sides, strata = res["sides"], res["strata"]
    skips = [x["skip"] for x in nat]
    emitted = []
    states, members, classes = P.predict(sides, raws, skips, emitted)
    for i, side in enumerate(sides):
        for s in side["sections"]:
            s["_stratum"] = stratum_of(s, strata, i)
    raw_doc, results = cand.ask(path, raws)
    containers = any(s["container"] for sd in sides for s in sd["sections"])
    return {"subject": name, "path": path, "raws": raws, "sides": sides, "strata": strata, "states": states,
            "members": members, "classes": classes, "results": results, "raw_doc": raw_doc, "doc": json.loads(raw_doc),
            "want": predicted_document(path, sides, members, emitted, states),
            "kind": "partial" if "partial" in states else "whole", "containers": containers}


SEEDED = [
    ("around-a-list-heading", "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nold\n", "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nnew\n"),
    ("control-11", "# T\n\n## X\n\na\n\n## X\n\nb\n\n## N\n\n- i\n  ## X\n", "# T\n\n## X\n\na\n\n## X\n\nb2\n\n## N\n\n- i\n  ## X\n"),
    ("control-12", "# T\n\n## Y\n\ny\n", "# T\n\n## N\n\n- i\n  ## Y\n"),
    ("control-13", "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n## 0.9\n\n### Fixed\n\nb\n",
     "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na2\n\n## 0.9\n\n### Fixed\n\nb2\n"),
    ("control-13-occurrence", "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n### Fixed\n\nb\n",
     "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n### Fixed\n\nb2\n"),
    ("control-14-setext-in-list", "# Top\n\n- item\n\n  Under\n  ---\n\n# After\n", "# Top\n\n- item\n\n  Under\n  ---\n\n# After\n\nx\n"),
    ("control-15-vt-on-list-heading", "# Top\n\n- item\n  ## With\vcontrol\n\n# After\n", "# Top\n\n- item\n  ## With\vcontrol\n\n# After\n\nx\n"),
    ("control-16", "# T\n\n## X\n\nx body\n\n## Notes\n\n- item\n  ## X\n", "# T\n\n## Y\n\nx body\n\n## Notes\n\n- item\n"),
    ("control-17", "## A\n\n- item\n  # Big\n\n### Later\n\ntext\n", "## A\n\n- item\n  # Big\n\n### Later\n\ntext changed\n"),
    ("control-18", "## A\n\n- item\n  # Big\n\n### Later\n\ntext\n", "## A\n\n- item\n\n### Later\n\ntext changed\n"),
    ("block-quote-file", "# Top\n\n- item\n  ## Listed\n\n> ## Quoted\n", "# Top\n\n- item\n  ## Listed\n\n> ## Quoted\n\nx\n"),
    ("preamble-list", "- item\n  ## Pre\n\n# Doc\n\nbody\n", "- item\n  ## Pre\n\n# Doc\n\nbody changed\n"),
    ("nested-list", "# A\n\n- outer\n  - inner\n    ## Deep\n\n# B\n\nb\n", "# A\n\n- outer\n  - inner\n    ## Deep\n\n# B\n\nb2\n"),
    ("path-tier-candidate", "## A\n\n- item\n  # Big\n\n### Fixed\n\nx\n\n## B\n\n### Fixed\n\ny\n",
     "## A\n\n- item\n  # Big\n\n### Fixed\n\nx2\n\n## B\n\n### Fixed\n\ny2\n"),
    ("path-tier-core", "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\n### Fixed\n\nb\n\n## 0.8\n\n### Fixed\n\nc\n",
     "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\n### Fixed\n\nb2\n\n## 0.8\n\n### Fixed\n\nc\n"),
    ("control-a-equal-length-edit", "# Log\n\n## 1.0\n\n- note one\n  ### Inner\n\nafter text\n\n## 0.9\n\nold\n",
     "# Log\n\n## 1.0\n\n- note one\n  ### Inner\n\nafter test\n\n## 0.9\n\nold\n"),
]


def mutations(cases):
    """The controls that must fail the grader: (control, mutated case)."""
    by = {c["subject"]: c for c in cases}
    out = []

    def edit_result(case, pick, change):
        m = copy.deepcopy(case)
        for i in (0, 1):
            for sym in (m["results"][i] or {}).get("symbols") or []:
                if pick(sym):
                    change(sym, i)
                    return m
        return None

    exact = lambda case: next(s for s in (case["results"][1].get("symbols") or []) if s.get("node"))
    c = by["around-a-list-heading"]
    give = lambda sym, i: sym.update(node=copy.deepcopy(exact(c)["node"]), signature_fingerprint=exact(c)["signature_fingerprint"],
                                     fingerprint_withheld="")
    out.append(("1-meets-list-admitted", edit_result(c, lambda s: s.get("fingerprint_withheld") == "no-exact-node", give)))
    out.append(("2-container-admitted", edit_result(c, lambda s: s.get("fingerprint_withheld") == "container-heading", give)))
    m = copy.deepcopy(by["path-tier-core"])
    for e in m["doc"]["entries"]:
        if e["identity"].get("heading_path"):
            e["identity"]["heading_path"] = e["identity"]["heading_path"][:1] + ["Inner"] + e["identity"]["heading_path"][1:]
    out.append(("3-container-in-path-stack", m))
    m = copy.deepcopy(c)
    for e in m["doc"]["entries"]:
        e["identity"]["heading_path"] = ["Log", e["identity"]["name"]]
    out.append(("4-container-in-name-group", m))
    out.append(("5-span-over-container-line", edit_result(c, lambda s: s.get("node") and s.get("name") == "Log",
                                                          lambda sym, i: sym["node"].update(end_byte=sym["node"]["end_byte"] + 9))))
    m = copy.deepcopy(by["control-a-equal-length-edit"])
    m["doc"]["entries"].append({"kind": "changed", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": "0.9",
                                                                 "owner": "CHANGELOG", "occurrence": 1}})
    out.append(("6-control-a-absorbed", m))
    m = copy.deepcopy(by["control-16"])
    m["doc"]["entries"].append({"kind": "removed", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": "Notes",
                                                                 "owner": "CHANGELOG", "occurrence": 1}})
    out.append(("7-withheld-reported-removed", m))
    bq = by["block-quote-file"]
    out.append(("8-block-quote-read-in-part", edit_result(bq, lambda s: s.get("name") == "Top",
                                                          lambda sym, i: sym.update(node=copy.deepcopy(exact(c)["node"]), fingerprint_withheld=""))))
    out.append(("9-block-quote-marked", edit_result(bq, lambda s: s.get("name") == "Listed",
                                                    lambda sym, i: sym.update(fingerprint_withheld="container-heading"))))
    for control, subject, entry in (("11-shared-name-answered", "control-11", "changed"), ("12-opposite-side-answered", "control-12", "removed"),
                                    ("16-renamed-namesake-answered", "control-16", "removed"), ("18-candidate-answered", "control-18", "changed")):
        m = copy.deepcopy(by[subject])
        name = {"control-11": "X", "control-12": "Y", "control-16": "X", "control-18": "Later"}[subject]
        m["doc"]["entries"].append({"kind": entry, "identity": {"dialect": "markdown", "kind": "DocChunk", "name": name,
                                                                 "owner": "CHANGELOG", "occurrence": 1}})
        out.append((control, m))
    # Control 18 again, with the candidate's own door records: the candidate bar alone must reject it.
    m = copy.deepcopy(by["control-18"])
    later = [next(x for x in m["results"][i]["symbols"] if x.get("name") == "Later") for i in (0, 1)]
    m["doc"]["entries"].append({"kind": "changed", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": "Later",
                                                                 "owner": "CHANGELOG", "occurrence": 1},
                                "before": later[0], "after": later[1]})
    out.append(("18-candidate-answered-with-records", m))
    m = copy.deepcopy(by["control-17"])
    m["doc"]["residuals"] = [r for r in m["doc"]["residuals"] if r["reason"] != "unknown-identity"]
    out.append(("17-candidate-dropped", m))
    m = copy.deepcopy(by["control-13"])
    m["doc"]["residuals"] = [dict(r, before=r["before"] + 1) if r["reason"] == "no-fingerprint" else r for r in m["doc"]["residuals"]]
    out.append(("13-member-counted-twice", m))
    return out


def input_digest(name, site, raws, res, nat):
    """One revision's inputs as the preflight read them: subject, site, both sources, the oracle's answer and both
    native sides, their skip included, since the predictor's side states read it."""
    blob = json.dumps({"subject": name, "path": site["path"], "before": site["before"], "after": site["after"],
                       "raw": [hashlib.sha256(r).hexdigest() for r in raws], "oracle": res, "native": nat},
                      sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(blob).hexdigest()


def main():
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    for a in ("selection", "node", "runtime", "candidate", "main", "out"):
        p.add_argument(a, type=Path)
    # Test hooks only; the development run passes none of them.
    p.add_argument("--expect", type=json.loads, default=C.REPRODUCE)
    p.add_argument("--expect-t148", type=json.loads, default=REPRODUCE_T148)
    p.add_argument("--predictor", type=Path, default=HERE / "lx74f_predict.py")
    a = p.parse_args()
    a.out.mkdir()
    oracle, native = HERE / "lx74f-oracle.cjs", HERE.parent / "lx74d-holdout" / "lx74d-native.cjs"
    sources = {"lx74f-oracle.cjs": oracle, "predictor": a.predictor, "lx74f-count.py": HERE / "lx74f-count.py",
               "lx74f-evidence.py": Path(__file__), "lx74d-native.cjs": native, "lx74d_predict.py": HERE.parent / "lx74d-holdout" / "lx74d_predict.py",
               "lx74d-count.py": HERE.parent / "lx74d-holdout" / "lx74d-count.py", "t53-native.cjs": a.runtime / "t53-native.cjs",
               "skip.cjs": a.runtime / "skip.cjs", "node": a.node, "selection": a.selection, "candidate-adapter": a.candidate,
               "main-adapter": a.main}
    digests = {k: C.sha(v) for k, v in sorted(sources.items())}
    (a.out / "digests.json").write_text(json.dumps(digests, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"digests": digests}, sort_keys=True), flush=True)
    selection = json.loads(a.selection.read_bytes())["selection"]
    PR = load(a.predictor, "lx74f_predict_run")

    def procs():
        return (C.Lines([str(a.node), str(oracle), str(a.runtime), str(HERE.parent / "lx74d-holdout")]),
                C.Lines([str(a.node), str(native), str(a.runtime)]))

    # Step 2: the oracles alone.
    ora_p, nat_p = procs()
    try:
        ok, excluded_ids = C.reproduce(selection, ora_p, nat_p, a.out, a.expect)
    finally:
        ora_p.close(); nat_p.close()
    if not ok:
        return 3

    # Step 3: the preflight. No adapter is started before it has written its counts and passed.
    bound = []
    ora_p, nat_p = procs()
    try:
        with gzip.GzipFile(a.out / "members.jsonl.gz", "xb", mtime=0) as f:
            for k, (name, site, raws, res, nat) in enumerate(C.revisions(selection, ora_p, nat_p), 1):
                bound.append(input_digest(name, site, raws, res, nat))
                row = C.receipt_row(PR, k, name, site, raws, copy.deepcopy(res), nat, excluded_ids)
                f.write((json.dumps(row, sort_keys=True, separators=(",", ":")) + "\n").encode())
    finally:
        ora_p.close(); nat_p.close()
    (a.out / "inputs.txt").write_text("".join(d + "\n" for d in bound))
    count = C.aggregate(C.read_receipt(a.out), PR.ANSWERED)
    (a.out / "count.json").write_text(json.dumps(count, indent=1, sort_keys=True) + "\n")
    line = count["line_T146_R4"]
    got = {"answered": line["pooled"]["answered"],
           "files": {f: [v["answered"], v["endpoints"]] for f, v in line["files"].items()},
           "core_floor": count["floors"]["core"]["members"], "core_floor_files": count["floors"]["core"]["files"]}
    checks = count["checks"]
    parity = {"classified": checks.get("classified-members", 0), "class_differing": checks.get("class-differing-members", 0),
              "candidates_answered": checks.get("candidate-answered-members", 0),
              "oracle_disagreement_sides": checks.get("oracle-disagreement-sides", 0),
              "lx74d_differing_revisions": checks.get("lx74d-differing-revisions", 0)}
    preflight = {"revisions": len(bound), "inputs_sha256": hashlib.sha256("".join(bound).encode()).hexdigest(),
                 "reproduction_T148": {"expected": a.expect_t148, "got": got, "equal": got == a.expect_t148},
                 "candidate_parity": parity,
                 "held": got == a.expect_t148 and not any(v for k, v in parity.items() if k != "classified")}
    (a.out / "preflight.json").write_text(json.dumps(preflight, indent=1, sort_keys=True) + "\n")
    print(json.dumps({"preflight": preflight["held"], "reproduction_T148": got, "candidate_parity": parity}, sort_keys=True), flush=True)
    if not preflight["held"]:
        return 3

    # Step 4: the product, on the same inputs.
    bars = collections.Counter(); examples = []; replay = collections.Counter(); identical = collections.Counter()
    ora_p, nat_p = procs()
    cand, base = Adapter(a.candidate), Adapter(a.main)
    k = 0
    try:
        for name, site, raws, res, nat in C.revisions(selection, ora_p, nat_p):
            k += 1
            if k > len(bound) or input_digest(name, site, raws, res, nat) != bound[k - 1]:
                (a.out / "stop.json").write_text(json.dumps({"k": k, "stop": "inputs differ from the preflight"}) + "\n")
                print(json.dumps({"stop": "inputs differ from the preflight", "k": k}), flush=True)
                return 4
            case = build_case(name, site["path"], raws, res, nat, cand)
            for bar, st, issue in grade_case(case):
                bars[("natural", bar, st)] += 1
                if len(examples) < 200:
                    examples.append({"k": k, "subject": name, "path": site["path"], "bar": bar, "stratum": st, "issue": issue})
            again, _ = cand.ask(site["path"], raws)
            replay["documents"] += 1
            replay["differing"] += again != case["raw_doc"]
            if not case["containers"] or "skipped" in case["states"]:
                main_doc, _ = base.ask(site["path"], raws)
                identical["documents"] += 1
                if main_doc != case["raw_doc"]:
                    identical["differing"] += 1
                    if len(examples) < 200:
                        examples.append({"k": k, "subject": name, "path": site["path"], "bar": "B-identical"})
        if k != len(bound):
            (a.out / "stop.json").write_text(json.dumps({"k": k, "stop": "fewer revisions than the preflight"}) + "\n")
            return 4
        seeded = []
        for subject, before, after in SEEDED:
            raws = [before.encode(), after.encode()]
            b64 = [base64.b64encode(r).decode() for r in raws]
            res = ora_p.ask({"path": "CHANGELOG.md", "before": b64[0], "after": b64[1]})
            nat = [nat_p.ask({"path": "CHANGELOG.md", "source": x}) for x in b64]
            case = build_case(subject, "CHANGELOG.md", raws, res, nat, cand)
            seeded.append(case)
            for bar, st, issue in grade_case(case):
                bars[("seeded", bar, st)] += 1
                examples.append({"seeded": subject, "bar": bar, "stratum": st, "issue": issue})
        controls = {}
        for control, m in mutations(seeded):
            controls[control] = ["missing"] if m is None else sorted({bar for bar, _, _ in grade_case(m)})
        seeded_summary = {c["subject"]: {"states": c["states"],
                                         "classes": sorted({v for v in c["classes"].values()}),
                                         "entries": [e["kind"] + " " + e["identity"]["name"] for e in c["doc"].get("entries") or []],
                                         "residuals": {r["reason"]: [r["before"], r["after"]] for r in c["doc"].get("residuals") or [] if r["record"] == "symbol"}}
                          for c in seeded}
    finally:
        ora_p.close(); nat_p.close(); cand.close(); base.close()

    evidence = {"revisions": k, "preflight_inputs_sha256": preflight["inputs_sha256"],
                "bars": {"/".join(key): v for key, v in sorted(bars.items())},
                "b_replay": dict(replay), "b_identical": dict(identical), "controls": controls,
                "seeded": seeded_summary, "examples": examples}
    (a.out / "evidence.json").write_text(json.dumps(evidence, indent=1, sort_keys=True) + "\n")
    failed = (sum(bars.values()) or replay["differing"] or identical["differing"]
              or any(not v or v == ["missing"] for v in controls.values())
              or "candidate" not in controls.get("18-candidate-answered-with-records", []))
    print(json.dumps({"revisions": k, "bar_mismatches": sum(bars.values()), "replay_differing": replay["differing"],
                      "identical_differing": identical["differing"],
                      "controls_rejected": sum(bool(v) and v != ["missing"] for v in controls.values()),
                      "controls": len(controls)}, sort_keys=True), flush=True)
    return 4 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
