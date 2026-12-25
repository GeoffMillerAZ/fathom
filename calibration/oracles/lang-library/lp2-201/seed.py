"""Delete linked files from a copy of a project and count which are reported.

Usage: seed.py FATHOM_LANG PROJECT SCRATCH. The rule: the task and variable
files and playbooks that a written path links, sorted, every k-th, at most 20.
"""

import json
import os
import shutil
import subprocess
import sys

fathom, project, scratch = [os.path.abspath(p) for p in sys.argv[1:4]]


def links(root):
    done = subprocess.run(
        [fathom, "links", "-root", root, "-family", "ansible"],
        capture_output=True, text=True, timeout=600,
    )
    return json.loads(done.stdout)["links"]


before = [l for l in links(project) if l["strategy"] == "repo-path" and l["status"] == "linked"]
targets = sorted({l["to"]["path"] for l in before})
chosen = set(targets[:: max(1, len(targets) // 20)][:20])
copy = os.path.join(scratch, os.path.basename(project))
shutil.copytree(project, copy, symlinks=True)
for name in chosen:
    os.remove(os.path.join(copy, name))
after = {(l["from"]["path"], l["line"], l["edge"]): l for l in links(copy) if l["strategy"] == "repo-path"}
sites = [
    (l["from"]["path"], l["line"], l["edge"])
    for l in before
    if l["to"]["path"] in chosen and l["from"]["path"] not in chosen
]
other = [
    [*s, after[s]["status"], after[s].get("reason", "")]
    for s in sites
    if s in after and after[s]["status"] != "missing"
]
print(json.dumps({
    "deleted": len(chosen), "sites": len(sites),
    "missing": sum(s in after and after[s]["status"] == "missing" for s in sites),
    "other": other, "gone": sum(s not in after for s in sites),
}))
shutil.rmtree(copy)
