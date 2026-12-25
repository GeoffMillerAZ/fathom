"""Grade one rollup report against Knip's JSON report of the same commit.

usage: python3 -I grade.py ROLLUP.json KNIP.json CLONE IGNORED_PREFIXES [KNIP_FILES.json]

IGNORED_PREFIXES is the comma list of directories Knip's own configuration
leaves out: Knip has no answer there. KNIP_FILES.json lists unused files when
the first report does not. Names and paths only are printed.
"""
import json, os, re, sys

report = json.load(open(sys.argv[1]))
report = report.get("result", report)
knip = json.load(open(sys.argv[2]))["issues"]
clone = sys.argv[3]
ignored = [p for p in sys.argv[4].split(",") if p]
dead_report = json.load(open(sys.argv[5]))["issues"] if len(sys.argv) > 5 else knip
dead = {i["file"] for i in dead_report if i.get("files")}
units = {u["dir"]: u for u in report["units"] if u.get("drift")}


def owner(path):
    while path:
        path = os.path.dirname(path)
        if path in units:
            return path
    return ""


unlisted, unused = set(), set()
for issue in knip:
    for i in issue.get("unlisted", []) + issue.get("unresolved", []):
        name = i["name"]
        parts = name.split("/")
        name = "/".join(parts[:2]) if name.startswith("@") else parts[0]
        unlisted.add((owner(issue["file"]), name))
    for key in ("dependencies", "devDependencies"):
        for i in issue.get(key, []):
            unused.add((os.path.dirname(issue["file"]), i["name"]))


def importers(dir, name):
    quoted = re.compile("[\"'`]" + re.escape(name) + "(?:[\"'`]|/)")
    for at, dirs, files in os.walk(os.path.join(clone, dir)):
        dirs[:] = [x for x in dirs if x not in ("node_modules", "build", "dist")]
        for f in files:
            full = os.path.join(at, f)
            rel = os.path.relpath(full, clone)
            if re.search(r"\.[cm]?[jt]sx?$", f) and owner(rel) == dir and quoted.search(open(full, errors="replace").read()):
                yield rel


count = {k: 0 for k in ("undeclared", "undeclared_agree", "undeclared_no_answer", "unused", "unused_agree", "unused_no_answer")}
for dir in sorted(units):
    drift = units[dir]["drift"]
    skipped = any(dir == p or dir.startswith(p + "/") for p in ignored)
    for i in drift["undeclared"]:
        if i.get("reason"):
            continue
        files = list(importers(dir, i["name"]))
        if skipped or files and all(f in dead for f in files):
            count["undeclared_no_answer"] += 1
            print("no-answer undeclared", i["name"], i["file"], i["line"])
            continue
        count["undeclared"] += 1
        if (dir, i["name"]) in unlisted:
            count["undeclared_agree"] += 1
        else:
            print("disagree undeclared", i["name"], i["file"], i["line"])
    for e in drift["unused"] or []:
        if e["reasons"] != ["none-found"]:
            continue
        if skipped:
            count["unused_no_answer"] += 1
            print("no-answer unused", e["name"], dir)
            continue
        count["unused"] += 1
        if (dir, e["name"]) in unused:
            count["unused_agree"] += 1
        else:
            print("disagree unused", e["name"], dir)
print(json.dumps(count, sort_keys=True))
