"""Fixtures for the LX-74f predictor, through the independent oracle. Run: python3 test_lx74f_count.py NODE RUNTIME."""
import base64
import collections
import importlib.util
import json
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
NODE, RUNTIME = sys.argv[1], sys.argv[2]
_SPEC = importlib.util.spec_from_file_location("lx74f_count", HERE / "lx74f-count.py")
C = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(C)
P = C.P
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
    states, members = P.predict(res["sides"], raws, [n["skip"] for n in nat])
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

print("ALL PASSED" if not FAILS else f"{len(FAILS)} FAILED")
sys.exit(1 if FAILS else 0)
