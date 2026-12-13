"""The LX-74f development driver's preflight boundary (the foreman's runner review, 2026-12-13T14:38:40Z).

A drift in the oracle reproduction, the T148 reproduction or the every-member candidate parity stops the run (exit 3)
before either adapter is started: both adapter sentinels stay unopened. With no drift, the run goes on to start them,
which shows the control can fail. Run: python3 test_lx74f_evidence.py NODE RUNTIME."""
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
NODE, RUNTIME = sys.argv[1], sys.argv[2]
FAILS = []


def check(name, ok, detail=""):
    print(("PASS " if ok else "FAIL ") + name + ("" if ok else f": {detail}"))
    if not ok:
        FAILS.append(name)


def git(root, *args, data=None):
    return subprocess.run(["git", "-C", str(root), *args], input=data, capture_output=True, check=True).stdout


tmp = Path(tempfile.mkdtemp())
try:
    repo = tmp / "repo"
    repo.mkdir()
    git(repo, "init", "-q")
    blob = lambda text: git(repo, "hash-object", "-w", "--stdin", data=text.encode()).decode().strip()
    pairs = [("# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nold\n", "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nnew\n"),
             ("## A\n\n- item\n  # Big\n\n### Later\n\ntext\n", "## A\n\n- item\n\n### Later\n\ntext changed\n"),
             ("# T\n\n## X\n\na\n\n## X\n\nb\n", "# T\n\n## X\n\na\n\n## X\n\nb2\n")]
    files = [{"path": "CHANGELOG.md", "before": blob(b), "after": blob(a), "commit": "0" * 40, "parent": "0" * 40} for b, a in pairs]
    selection = tmp / "selection.json"
    selection.write_text(json.dumps({"selection": [{"name": "T1", "root": str(repo), "files": files}]}))
    sentinels = {}
    for role in ("candidate", "main"):
        s = tmp / f"adapter-{role}"
        s.write_text('#!/bin/sh\necho opened >> "$0.opened"\nexit 0\n')
        s.chmod(0o755)
        sentinels[role] = s
    # A predictor whose classes are flipped, beside the unchanged LX-74d directory it imports from.
    (tmp / "lx74f-count").mkdir()
    os.symlink(HERE.parent / "lx74d-holdout", tmp / "lx74d-holdout")
    source = (HERE / "lx74f_predict.py").read_text()
    flip = '"candidate" if s["name"] in names or doc != every else "core"'
    assert source.count(flip) == 1
    mutant = tmp / "lx74f-count" / "mutant_predict.py"
    mutant.write_text(source.replace(flip, '"core" if s["name"] in names or doc != every else "candidate"'))

    def run(name, *extra):
        for s in sentinels.values():
            Path(str(s) + ".opened").unlink(missing_ok=True)
        out = tmp / f"out-{name}"
        done = subprocess.run([sys.executable, "-E", "-s", str(HERE / "lx74f-evidence.py"), str(selection), NODE, RUNTIME,
                               str(sentinels["candidate"]), str(sentinels["main"]), str(out), "--expect", '{"excluded_n1": 0}',
                               *extra], capture_output=True, text=True)
        opened = [role for role, s in sentinels.items() if Path(str(s) + ".opened").exists()]
        preflight = json.loads((out / "preflight.json").read_text()) if (out / "preflight.json").exists() else None
        return done.returncode, opened, preflight, out

    rc, opened, pre, out = run("oracle-drift", "--expect", '{"excluded_n1": 5}')
    check("oracle reproduction drift: exit 3, no preflight, both adapters unopened", rc == 3 and not opened and pre is None, (rc, opened))

    rc, opened, pre, out = run("t148-drift", "--expect-t148", '{"answered": -1}')
    check("T148 reproduction drift: exit 3 at the preflight, both adapters unopened",
          rc == 3 and not opened and pre is not None and not pre["held"] and not pre["reproduction_T148"]["equal"], (rc, opened))
    check("the preflight wrote its counts before stopping", (out / "count.json").exists() and (out / "members.jsonl.gz").exists()
          and pre["revisions"] == len(files) and not (out / "evidence.json").exists())
    got = pre["reproduction_T148"]["got"]
    check("the unchanged predictor has candidate parity on every member",
          pre["candidate_parity"]["classified"] > 0 and pre["candidate_parity"]["class_differing"] == 0
          and pre["candidate_parity"]["candidates_answered"] == 0, pre["candidate_parity"])

    rc, opened, pre, out = run("parity-drift", "--expect-t148", json.dumps(got), "--predictor", str(mutant))
    check("candidate parity drift: exit 3 at the preflight, both adapters unopened",
          rc == 3 and not opened and pre["candidate_parity"]["class_differing"] > 0 and not pre["held"], (rc, opened, pre and pre["candidate_parity"]))

    rc, opened, pre, out = run("no-drift", "--expect-t148", json.dumps(got))
    check("with no drift the preflight holds and only then both adapters are started (the control can fail)",
          pre is not None and pre["held"] and sorted(opened) == ["candidate", "main"], (rc, opened))
finally:
    shutil.rmtree(tmp)

# The input binding covers the native sides: a skip change alone changes the digest (runner r2 review, 14:43:19Z).
import importlib.util
spec = importlib.util.spec_from_file_location("lx74f_evidence", HERE / "lx74f-evidence.py")
E = importlib.util.module_from_spec(spec)
spec.loader.exec_module(E)
site = {"path": "CHANGELOG.md", "before": "a" * 40, "after": "b" * 40}
nat = [{"skip": None, "sections": []}, {"skip": None, "sections": []}]
skipped = [{"skip": None, "sections": []}, {"skip": "generated", "sections": []}]
same = E.input_digest("T1", site, [b"x", b"y"], {"sides": []}, nat)
check("a native skip change alone changes the input digest",
      same != E.input_digest("T1", site, [b"x", b"y"], {"sides": []}, skipped)
      and same == E.input_digest("T1", site, [b"x", b"y"], {"sides": []}, [dict(n) for n in nat]))

print("ALL PASSED" if not FAILS else f"{len(FAILS)} FAILED")
sys.exit(1 if FAILS else 0)
