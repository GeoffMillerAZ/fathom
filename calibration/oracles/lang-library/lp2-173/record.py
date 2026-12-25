#!/usr/bin/env python3
"""Write the offline record of the refused renames.

usage: record.py OUT.json REPO COMMIT CASES.jsonl [REPO COMMIT CASES.jsonl ...]

Module outputs are left out: the record states no call name. To keep the file
small, every second rename of each subject is kept, in file and address order.
"""

import json, sys

subjects = []
for repo, commit, cases in zip(*[iter(sys.argv[2:])] * 3):
    renames = []
    for line in open(cases):
        case = json.loads(line)
        if case["case"].startswith("rename ") and case["sites"] and not case["address"].startswith("output."):
            renames.append({"file": case["case"].split()[1].rsplit(":", 1)[0], "address": case["address"], "sites": case["sites"]})
    subjects.append({"repo": repo, "commit": commit, "renames": sorted(renames, key=lambda r: (r["file"], r["address"]))[::2]})
with open(sys.argv[1], "w") as out:
    out.write("[\n" + ",\n".join(
        '{"repo":%s,"commit":%s,"renames":[\n%s\n]}' % (json.dumps(s["repo"]), json.dumps(s["commit"]),
        ",\n".join(json.dumps(r, separators=(",", ":")) for r in s["renames"])) for s in subjects) + "\n]\n")
