"""Fixtures for the LX-74f predictor, through the independent oracle. Run: python3 test_lx74f_count.py NODE RUNTIME."""
import base64
import collections
import gzip
import importlib.util
import json
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
NODE, RUNTIME = sys.argv[1], sys.argv[2]
_SPEC = importlib.util.spec_from_file_location("lx74f_count", HERE / "lx74f-count.py")
C = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(C)
P = C.load(HERE / "lx74f_predict.py", "lx74f_predict")
FAILS = []


def oracle(path, before, after):
    req = {"path": path, "before": base64.b64encode(before).decode(), "after": base64.b64encode(after).decode()}
    out = subprocess.run([NODE, str(HERE / "lx74f-oracle.cjs"), RUNTIME, str(HERE.parent / "lx74d-holdout")],
                         input=json.dumps(req) + "\n", capture_output=True, text=True, check=True).stdout
    return json.loads(out)


def native(path, raw):
    req = {"path": path, "source": base64.b64encode(raw).decode()}
    out = subprocess.run([NODE, str(HERE.parent / "lx74d-holdout" / "lx74d-native.cjs"), RUNTIME],
                         input=json.dumps(req) + "\n", capture_output=True, text=True, check=True).stdout
    return json.loads(out)


def run(before, after, path="CHANGELOG.md"):
    raws = [before.encode(), after.encode()]
    res = oracle(path, *raws)
    nat = [native(path, r) for r in raws]
    states, members, _ = P.predict(res["sides"], raws, [n["skip"] for n in nat])
    by = collections.defaultdict(list)
    for i, j, outcome, rule in members:
        by[(i, res["sides"][i]["sections"][j]["name"])].append(outcome)
    return states, members, by, res, nat


def check(name, cond, detail=""):
    print(("PASS " if cond else "FAIL ") + name + (f"  {detail}" if not cond and detail else ""))
    if not cond:
        FAILS.append(name)


# Container-free fixtures: the predictor equals the LX-74d counter.
plain = [
    ("# T\n\n## A\n\na\n\n## B\n\nb\n", "# T\n\n## A\n\nchanged\n\n## C\n\nc\n"),
    ("# T\n\n## 1\n\n### Fixed\n\nx\n\n## 2\n\n### Fixed\n\ny\n", "# T\n\n## 1\n\n### Fixed\n\nx\n\n## 2\n\n### Fixed\n\nz\n"),
    ("", "# New\n\nbody\n"),
]
for k, (b, a) in enumerate(plain):
    states, members, _, _, nat = run(b, a)
    mine = sum(o in P.ANSWERED for _, _, o, _ in members)
    check(f"plain {k}: equals the LX-74d counter", mine == C.lx74d_answered(nat), f"{mine} vs {C.lx74d_answered(nat)}")

# Control 13, as the correction words it: a withheld version heading with two admitted children of one name on each
# side. Rule 5 checks the occurrence before the ancestor, so both children of one path read unknown-occurrence.
c13 = "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n### Fixed\n\nb\n"
states, members, by, res, _ = run(c13, c13.replace("b\n", "b2\n"))
check("control 13: both sides read in part", states == ["partial", "partial"], str(states))
check("control 13: 1.0 meets the heading list", [s["cause"] for s in res["sides"][0]["sections"]][1] == "meets-heading-list")
check("control 13: same-path children read unknown-occurrence, once each",
      by[(0, "Fixed")] == ["unknown-occurrence"] * 2 and by[(1, "Fixed")] == ["unknown-occurrence"] * 2, str(dict(by)))
# The same name under a withheld and an admitted parent: the child under the withheld one fails the ancestor match.
c13b = "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n## 0.9\n\n### Fixed\n\nb\n"
states, members, by, res, _ = run(c13b, c13b)
check("control 13b: the child under the withheld heading reads unknown-identity-ancestor, the other a clean pair",
      sorted(by[(0, "Fixed")]) == ["clean-pair", "unknown-identity-ancestor"], str(dict(by)))
check("control 13b: the container heading counts once, under no-fingerprint", by[(0, "Inner")] == ["no-fingerprint"])
check("control 13b: every member counted once", len(members) == sum(len(s["sections"]) for s in res["sides"]))

# Control 16: a container heading on one side only, the document heading of that name renamed on the other.
b16 = "# T\n\n## X\n\nx body\n\n## Notes\n\n- item\n  ## X\n"
a16 = "# T\n\n## Y\n\nx body\n\n## Notes\n\n- item\n"
states, members, by, res, _ = run(b16, a16)
check("control 16: before in part, after whole", states == ["partial", "whole"], str(states))
check("control 16: X suppressed on the before side, document and container",
      by[(0, "X")] == ["no-fingerprint", "no-fingerprint"], str(by[(0, "X")]))
check("control 16: Y reads added", by[(1, "Y")] == ["added"], str(by[(1, "Y")]))
check("control 16: Notes, withheld on one side, takes the unit to no-fingerprint (rule 2)",
      by[(0, "Notes")] == ["no-fingerprint"] and by[(1, "Notes")] == ["no-fingerprint"])
check("control 16: T is an unchanged match", by[(0, "T")] == ["equal"] and by[(1, "T")] == ["equal"])

# A side withheld whole: today's rejection, both sides to no-fingerprint.
states, members, by, _, _ = run("# A\n\n> ## Q\n", "# A\n\nx\n")
check("block quote: rejected, every member no-fingerprint",
      states[0] == "rejected" and all(o == "no-fingerprint" for _, _, o, _ in members), str(states))
# A side with container headings and no exact section is rejected.
states, _, _, _, _ = run("- a\n  ## In\n", "- a\n  ## In\n")
check("no exact section: rejected", states == ["rejected", "rejected"], str(states))


# The reproduction boundary (foreman FIX 13:00:02Z): the oracles' reproduction stands whatever the predictor does.
def git(repo, *args, data=None):
    return subprocess.run(["git", "-C", repo, *args], input=data, capture_output=True, check=True).stdout.decode().strip()


def driver(sel, out, *extra):
    return subprocess.run([sys.executable, "-E", "-s", str(HERE / "lx74f-count.py"), str(sel), NODE, RUNTIME, str(out),
                           *extra], capture_output=True, text=True)


with tempfile.TemporaryDirectory() as tmp:
    tmp = Path(tmp); repo = tmp / "repo"
    subprocess.run(["git", "init", "-q", str(repo)], check=True)
    blob = lambda text: git(str(repo), "hash-object", "-w", "--stdin", data=text.encode())
    cb = "# T\n\n## A\n\nx\n\n## A\n\ny\n\n## N\n\n- i\n  ## In\n"
    sel = tmp / "selection.json"
    sel.write_text(json.dumps({"selection": [
        {"name": "book", "root": str(repo), "files": [{"path": "a.md", "before": blob("# A\n\nx\n"), "after": blob("# A\n\ny\n")}]},
        {"name": "S2", "root": str(repo), "files": [{"path": "CHANGELOG.md", "before": blob(cb), "after": blob(cb + "\nmore\n")}]}]}))
    fail = tmp / "fail_predict.py"
    fail.write_text("ANSWERED = frozenset()\n\ndef predict(*args):\n    raise RuntimeError('intentional')\n")
    right = json.dumps({"excluded_n1": 4, "excluded_revisions": 1, "container_headings": 2})
    wrong = json.dumps({"excluded_n1": 5, "excluded_revisions": 1, "container_headings": 2})

    r = driver(sel, tmp / "o1", "--predictor", str(fail), "--expect", wrong)
    rep = json.loads((tmp / "o1" / "reproduce.json").read_text())
    check("drift: exit 3 before the predictor, the difference written",
          r.returncode == 3 and rep["differences"] == {"excluded_n1": [5, 4]} and not (tmp / "o1" / "members.jsonl.gz").exists()
          and not (tmp / "o1" / "stop.json").exists(), r.stderr[-300:])

    r = driver(sel, tmp / "o2", "--predictor", str(fail), "--expect", right)
    rep = json.loads((tmp / "o2" / "reproduce.json").read_text())
    stop = json.loads((tmp / "o2" / "stop.json").read_text()) if (tmp / "o2" / "stop.json").exists() else {}
    check("failing predictor: the reproduction stands and a reasoned STOP names the revision",
          r.returncode == 5 and rep["differences"] == {} and rep["got"]["container_headings"] == 2
          and "intentional" in stop.get("error", "") and stop.get("k") == 1, r.stderr[-300:])

    r = driver(sel, tmp / "o3", "--expect", right)
    check("real predictor: exit 0", r.returncode == 0, r.stderr[-300:])
    rows = [json.loads(x) for x in gzip.open(tmp / "o3" / "members.jsonl.gz", "rt")]
    count = json.loads((tmp / "o3" / "count.json").read_text())
    ex = [m for row in rows if row["excluded"] for m in row["members"] if m[8]]
    check("receipt: one line per revision, every member with side, section, stratum, outcome and rule",
          len(rows) == 2 and all(len(m) == len(C.MEMBER) for row in rows for m in row["members"]))
    check("receipt: the excluded endpoints rejoin to their class",
          len(ex) == 4 and count["excluded_endpoints"]["pooled"]["endpoints"] == 4
          and count["reproduce_from_receipt"] == {"excluded_revisions": 1, "excluded_n1": 4, "container_headings": 2})
    r = subprocess.run([sys.executable, "-E", "-s", str(HERE / "lx74f-count.py"), "replay", str(tmp / "o3")],
                       capture_output=True, text=True)
    check("replay: count.json recomputes from the receipt alone", r.returncode == 0 and '"replay_equal": true' in r.stdout,
          r.stdout + r.stderr[-300:])

# T148: controls 17 and 18, a candidate in the name tier, then a candidate against its core counterpart.
c17 = "## A\n\n- item\n  # Big\n\n### Later\n\ntext\n"
states, members, by, res, _ = run(c17, c17)
classes = P.classify(res["sides"])
check("control 17: Later is a candidate on both sides, as the oracle says",
      [classes[(i, j)] for i in (0, 1) for j, s in enumerate(res["sides"][i]["sections"]) if s["name"] == "Later"] == ["candidate"] * 2
      and res["strata"] == {"0:6": "candidate", "1:6": "candidate"}, str(classes))
check("control 17: the candidate reads unknown-identity, not equal", by[(0, "Later")] == ["unknown-identity"] and by[(1, "Later")] == ["unknown-identity"], str(dict(by)))
states, members, by, res, _ = run(c17, "## A\n\n- item\n\n### Later\n\ntext changed\n")
check("control 18: candidate before, core after, both unknown-identity and nothing answered",
      by[(0, "Later")] == ["unknown-identity"] and by[(1, "Later")] == ["unknown-identity"]
      and not any(o in P.ANSWERED for _, _, o, _ in members), str(dict(by)))
check("control 18: A, withheld on one side, keeps no-fingerprint under rule 2", by[(0, "A")] == ["no-fingerprint"] and by[(1, "A")] == ["no-fingerprint"])
# Phase one: a document heading whose name a container heading on the other side holds is a candidate, consumed by rule 1.
states, members, by, res, _ = run("# T\n\n## Y\n\ny\n", "# T\n\n## N\n\n- i\n  ## Y\n")
check("phase one: Y on the side with no container heading is a candidate, as the oracle says, and reads no-fingerprint",
      P.classify(res["sides"])[(0, 1)] == "candidate" and res["strata"].get("0:3") == "candidate" and by[(0, "Y")] == ["no-fingerprint"],
      str(P.classify(res["sides"])) + str(res["strata"]))

print("ALL PASSED" if not FAILS else f"{len(FAILS)} FAILED")
sys.exit(1 if FAILS else 0)
