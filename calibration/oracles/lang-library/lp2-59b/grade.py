"""Grade envjoin against a join of native records.

usage: python3 -I grade.py WORK TOOLS

WORK holds one checkout per subject of subjects.json. TOOLS holds the built writers program
(writers), copies.go built (copies), fathom-lang, and node_modules with typescript, @types/node and @sourcegraph/scip-python. Each
subject's result is saved in WORK/SUBJECT.json and is not computed again.
"""

import json
import os
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
NAME = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")


def run(args, **kw):
    return subprocess.run(args, capture_output=True, text=True, timeout=600, **kw)


def engine(tools, root):
    out = run([str(tools / "fathom-lang"), "envjoin", "-root", str(root)])
    return json.loads(out.stdout)


def native(tools, root, index):
    env = dict(os.environ, NODE_PATH=str(tools / "node_modules"))
    records = [json.loads(line) for line in run([str(tools / "writers"), str(root)]).stdout.splitlines()]
    scripts = run(["node", str(HERE.parent / "lp2-54c" / "oracle.js"), str(root)], env=env)
    run([str(tools / "node_modules" / ".bin" / "scip-python"), "index", ".", "--project-name", "subject",
         "--output", str(index)], cwd=root, env=env)
    python = run([sys.executable, "-I", str(HERE.parent / "lp2-54b" / "oracle.py"), str(root), str(index)])
    failed = []
    for name, out in (("script", scripts), ("python", python)):
        if out.returncode:
            failed.append(name)
            continue
        records += [{"side": "read", "path": s["path"], "key": s["key"]} for s in json.loads(out.stdout) if "key" in s]
    return [r for r in records if NAME.match(r["key"])], failed


def join(records):
    written = {r["key"] for r in records if r["side"] == "write"}
    read = {r["key"] for r in records if r["side"] == "read"}
    out = {k: "matched" for k in written & read}
    out.update({k: "written-unmatched" for k in written - read})
    out.update({k: "read-unmatched" for k in read - written})
    return out


def grade(tools, root, work, subject):
    doc = engine(tools, root)
    records, failed = native(tools, root, work / (subject + ".scip"))
    want = join(records)
    counts = {o: sum(v == o for v in want.values()) for o in ("matched", "read-unmatched", "written-unmatched")}
    definite = [k for k in doc["keys"] if k["outcome"] != "unknown"]
    wrong = sorted((k["key"], k["outcome"], want.get(k["key"], "absent")) for k in definite if want.get(k["key"]) != k["outcome"])
    gaps = {}
    for g in doc["gaps"]:
        gaps[g["reason"]] = gaps.get(g["reason"], 0) + 1
    return {
        "native": counts,
        "native_records": len(records),
        "oracle_failed": failed,
        "definite": {o: sum(k["outcome"] == o for k in definite) for o in counts},
        "unknown": len(doc["keys"]) - len(definite),
        "wrong": wrong,
        "native_keys_absent": len(set(want) - {k["key"] for k in doc["keys"]}),
        "gaps": gaps,
        **json.loads(run([str(tools / "copies"), str(root)]).stdout),
    }


def main(work, tools):
    work, tools = pathlib.Path(work).resolve(), pathlib.Path(tools).resolve()
    for s in json.loads((HERE / "subjects.json").read_text()):
        saved = work / (s["subject"] + ".json")
        if not saved.exists():
            saved.write_text(json.dumps(grade(tools, work / s["subject"], work, s["subject"]), indent=1))
        print(s["subject"], saved.read_text())


if __name__ == "__main__":
    main(*sys.argv[1:])
