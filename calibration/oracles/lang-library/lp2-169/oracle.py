#!/usr/bin/env python3
"""Grade the `runs` edges of workflows against mvdan.cc/sh and git ls-files.

  python3 -I oracle.py -bin <fathom-lang> -shwalk <this module's binary> -work <scratch dir>

Build shwalk with `go build -o <file> .` here. The pinned repositories are fetched into the work folder, and one
JSON is saved for each, so a second start goes on from there. Output holds names, paths, positions and counts.
"""
import argparse
import collections
import json
import os
import posixpath
import subprocess

HERE = os.path.dirname(os.path.abspath(__file__))


def run(*args, ok=(0,), **kw):
    p = subprocess.run(args, capture_output=True, **kw)
    if p.returncode not in ok:
        raise SystemExit(f"{args[0]} {args[1]}: exit {p.returncode}: {p.stderr[-500:].decode(errors='replace')}")
    return p.stdout


def fetch(root, name, commit):
    if not os.path.isdir(os.path.join(root, ".git")):
        run("git", "init", "-q", root)
        run("git", "-C", root, "fetch", "-q", "--depth", "1", f"https://github.com/{name}", commit)
        run("git", "-C", root, "checkout", "-q", "FETCH_HEAD")


def rename(root, a, links):
    """Renames every linked script at once and counts the links that then read missing."""
    linked = [l for l in links if l["status"] == "linked"]
    targets = sorted({l["to"]["path"] for l in linked})
    for t in targets:
        os.rename(os.path.join(root, t), os.path.join(root, t + ".renamed"))
    try:
        report = json.loads(run(a.bin, "links", "-root", root, "-family", "github-actions", ok=(0, 1, 3)))
    finally:
        for t in targets:
            os.rename(os.path.join(root, t + ".renamed"), os.path.join(root, t))
    at = {(l["from"]["path"], l["line"], l["target"]["path"]) for l in report["links"] if l["status"] == "missing"}
    return {"renamed": len(linked),
            "renamed_read_missing": sum((l["from"]["path"], l["line"], l["to"]["path"]) in at for l in linked)}


def grade(root, a):
    calls = json.loads(run(a.shwalk, root))
    report = json.loads(run(a.bin, "links", "-root", root, "-family", "github-actions", ok=(0, 1, 3)))
    links = [l for l in report["links"] if l["edge"] == "runs"]
    tracked = set(run("git", "-C", root, "ls-files", "-z").decode().split("\0"))
    bases = {posixpath.basename(t) for t in tracked}
    skipped = {s["path"] for s in report["skipped"]}
    want = collections.Counter((c["path"], c["line"]) for c in calls["calls"] if c["path"] not in skipped)
    got = collections.Counter((l["from"]["path"], l["line"]) for l in links)
    missing = [l for l in links if l["status"] == "missing"]
    renamed = rename(root, a, links)
    return {
        **renamed,
        "extra_linked": sum(l["status"] == "linked" and (l["from"]["path"], l["line"]) not in want for l in links),
        "calls": sum(want.values()),
        "in_skipped_files": sum(c["path"] in skipped for c in calls["calls"]),
        "unparsed": calls["unparsed"],
        "once": sum(n for k, n in want.items() if got[k] == n),
        "not_once": sorted([p, n, want[(p, n)], got[(p, n)]] for p, n in want if got[(p, n)] != want[(p, n)]),
        "extra": sorted([l["from"]["path"], l["line"], l["status"], l.get("reason", "")]
                        for l in links if (l["from"]["path"], l["line"]) not in want),
        "links": len(links),
        "status": sorted(collections.Counter(f'{l["status"]} {l.get("reason", "")}'.strip() for l in links).items()),
        "linked_untracked": sorted(l["to"]["path"] for l in links if l["status"] == "linked" and l["to"]["path"] not in tracked),
        "missing": sorted([l["from"]["path"], l["line"], l["target"]["path"]] for l in missing),
        "missing_tracked": sum(l["target"]["path"] in tracked for l in missing),
        "missing_same_base": sum(posixpath.basename(l["target"]["path"]) in bases for l in missing),
    }


def main():
    p = argparse.ArgumentParser()
    for flag in ("-bin", "-shwalk", "-work"):
        p.add_argument(flag, required=True)
    a = p.parse_args()
    with open(os.path.join(HERE, "pins.json")) as f:
        pins = json.load(f)
    totals = collections.Counter()
    for name, commit in pins:
        saved = os.path.join(a.work, name.replace("/", "_") + ".json")
        if not os.path.exists(saved):
            root = os.path.join(a.work, name.replace("/", "_"))
            fetch(root, name, commit)
            # A run that was stopped may have left the clone renamed.
            run("git", "-C", root, "checkout", "-q", ".")
            run("git", "-C", root, "clean", "-qfdx")
            result = grade(root, a)
            with open(saved, "w") as f:
                json.dump(result, f, indent=1)
        with open(saved) as f:
            r = json.load(f)
        row = {k: r[k] for k in ("calls", "in_skipped_files", "once", "links", "extra_linked", "renamed", "renamed_read_missing", "unparsed", "missing_tracked", "missing_same_base")}
        row.update(extra=len(r["extra"]), linked_untracked=len(r["linked_untracked"]), missing=len(r["missing"]))
        totals.update(row)
        print(name, json.dumps(row))
    print("total", json.dumps(totals))


main()
