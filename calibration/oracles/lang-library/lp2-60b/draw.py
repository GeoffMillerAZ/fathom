#!/usr/bin/env python3
"""Rank the LP2-60b classes and draw the sites. Run with python3 -I.

usage: draw.py PAIRS.tsv COLLECT_DIR OUT_DIR

Rank, per language: pairs blocked, then seed verdicts blocked, then distinct
files, all descending, then class name. A site is (repository, path, line) and
keeps the first NEW commit of PAIRS.tsv that holds it. Draw: the 100 smallest
sha256("lp2-60b\\tLANGUAGE\\tCLASS\\tREPO\\tPATH\\tLINE") of the top three
classes. Writes rank.json, sites.tsv (every site of the top three) and
drawn.tsv. A sites row: language, class, repo, commit, path, line, drawn.
"""
import collections
import hashlib
import json
import os
import sys

pairs_file, collected, out = sys.argv[1:4]
rank = {}
rows = []
drawn_rows = []
records = []
for line in open(pairs_file):
    repo, _, _, child = line.rstrip("\n").split("\t")
    with open(os.path.join(collected, f"{repo}-{child[:12]}.json")) as f:
        records.append(json.load(f))
for lang in ("typescript", "javascript", "python"):
    pairs, seeds = collections.Counter(), collections.Counter()
    sites = collections.defaultdict(dict)
    status = collections.Counter()
    eligible = []
    for r in records:
        x = r["languages"].get(lang)
        if x is None:
            continue
        status[x["status"]] += 1
        if x["status"] != "eligible":
            continue
        classes = x["classes"] or {}
        eligible.append((set(classes), x["unread_seeds"]))
        for name, c in classes.items():
            pairs[name] += 1
            seeds[name] += c["seeds"]
            for s in c["sites"]:
                sites[name].setdefault((r["repo"], s["path"], s["line"]), r["child"])
    files = {k: len({(a, b) for a, b, _ in v}) for k, v in sites.items()}
    order = sorted(pairs, key=lambda k: (-pairs[k], -seeds[k], -files[k], k))
    left = sorted(len(c) for c, _ in eligible)
    rank[lang] = {
        "status": dict(sorted(status.items())),
        "eligible": len(eligible),
        "complete": sum(1 for c, unread in eligible if not c and not unread),
        "classes_per_pair_min": left[0] if left else 0,
        "classes": [
            {"class": k, "pairs": pairs[k], "seeds": seeds[k], "files": files[k], "sites": len(sites[k]),
             "complete_if_closed": sum(1 for c, unread in eligible if not c - {k} and not unread)}
            for k in order
        ],
    }
    for name in order[:3]:
        keys = sorted(sites[name])
        digest = {k: hashlib.sha256("\t".join(["lp2-60b", lang, name, k[0], k[1], str(k[2])]).encode()).hexdigest() for k in keys}
        drawn = set(sorted(keys, key=digest.get)[:100])
        for k in keys:
            row = [lang, name, k[0], sites[name][k], k[1], str(k[2]), "1" if k in drawn else "0"]
            rows.append(row)
            if k in drawn:
                drawn_rows.append(row)
os.makedirs(out, exist_ok=True)
with open(os.path.join(out, "rank.json"), "w") as f:
    json.dump(rank, f, indent=1, sort_keys=True)
    f.write("\n")
for name, data in (("sites.tsv", rows), ("drawn.tsv", drawn_rows)):
    with open(os.path.join(out, name), "w") as f:
        f.writelines("\t".join(r) + "\n" for r in data)
