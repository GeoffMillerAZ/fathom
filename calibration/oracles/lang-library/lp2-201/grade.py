"""Grade the ansible links of one project against trace.py.

Usage: grade.py FATHOM_LANG PROJECT PYTHON OUT. Each playbook's trace is saved
under OUT as it ends, so a second start goes on from there.
"""

import json
import os
import re
import subprocess
import sys

fathom, project, python, out = [os.path.abspath(p) for p in sys.argv[1:5]]
trace = os.path.join(os.path.dirname(os.path.abspath(__file__)), "trace.py")
os.makedirs(out, exist_ok=True)


def links(*args):
    done = subprocess.run(
        [fathom, "links", "-root", project, "-family", "ansible", *args],
        capture_output=True, text=True, timeout=600,
    )
    return json.loads(done.stdout)["links"]


playbooks = []
for folder, dirs, names in os.walk(project):
    dirs.sort()
    parts = os.path.relpath(folder, project).split(os.sep)
    if {".git", "roles", "tests"} & set(parts):
        continue
    for name in sorted(names):
        path = os.path.join(folder, name)
        if name.endswith((".yml", ".yaml")):
            with open(path, errors="replace") as handle:
                text = handle.read()
            if re.search(r"(?m)^(- |  )(hosts|import_playbook|ansible\.builtin\.import_playbook):", text):
                playbooks.append(os.path.relpath(path, project))

rows, failed = [], []
for book in playbooks:
    saved = os.path.join(out, book.replace("/", "__") + ".json")
    if not os.path.exists(saved):
        done = subprocess.run(
            [python, trace, book], cwd=project, capture_output=True, text=True, timeout=300,
            env={**os.environ, "ANSIBLE_LOCALHOST_WARNING": "False"},
        )
        got = [json.loads(line[6:]) for line in done.stderr.splitlines() if line.startswith("TRACE ")]
        with open(saved, "w") as handle:
            json.dump({"ok": done.returncode == 0, "rows": got, "error": done.stderr[-600:]}, handle)
    with open(saved) as handle:
        result = json.load(handle)
    if not result["ok"]:
        failed.append(book)
    rows += result["rows"]

loaded = {r["loaded"] for r in rows if "loaded" in r} | set(playbooks)
loaded -= set(failed)
native = {(r["edge"], r["source"], r["target"]) for r in rows if "edge" in r and not r["target"].startswith("..")}


def key(link):
    edge, target = link["edge"], link["to"]["path"]
    if edge in ("roles", "dependencies", "import_role"):
        return "role", link["from"]["path"], re.sub(r"/(defaults|handlers|meta|tasks|vars)/.*$", "", target)
    return {"import_playbook": "playbook", "import_tasks": "tasks"}.get(edge), link["from"]["path"], target


got = links()
static = {key(l) for l in got if l["status"] == "linked" and key(l)[0]}
confirmed = static & native
invented = sorted(k for k in static - native if k[1] in loaded)
missed = sorted(native - static)
status = {}
for link in got:
    name = " ".join([link["edge"], link["status"], link.get("reason", "")]).strip()
    status[name] = status.get(name, 0) + 1
print(json.dumps({
    "playbooks": len(playbooks), "failed": failed, "links": len(got), "status": dict(sorted(status.items())),
    "static_pairs": len(static), "confirmed": len(confirmed), "invented": invented,
    "unexercised": len(static - native) - len(invented), "native_pairs": len(native), "missed": missed,
}, indent=1))
