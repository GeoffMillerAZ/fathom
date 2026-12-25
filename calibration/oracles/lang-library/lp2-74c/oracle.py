#!/usr/bin/env python3
"""Grade the GitLab CI and Dockerfile calls of `fathom-lang commands -calls` against a YAML parser with GitLab's
merge rules, BuildKit's parser, mvdan/sh and the native command lists.

  python3 -I oracle.py grade -bin <fathom-lang> -scripts <this module's binary> -shwalk <the ../lp2-74b binary> \
      -work <empty dir> [-pins pins.json]
  python3 -I oracle.py record -scripts ... -shwalk ... -work <empty dir> -tree <fixture dir> -out native.json

Build both binaries with `go build -o <file> .`. grade fetches the pinned repositories into the work folder and
saves one JSON per repository, so a second start goes on from there. The native listings are those of
../lp2-74a/oracle.py, run in its sandbox, and the call words are read as ../lp2-74b/oracle.py reads them.
Output holds names, paths, positions and counts only.
"""
import argparse
import hashlib
import importlib.util
import json
import os
import posixpath
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("lp274b", os.path.join(HERE, "..", "lp2-74b", "oracle.py"))
prior = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prior)
base = prior.base

SEEDS = 40
KINDS = {"gitlab": "gitlab-ci", "docker": "dockerfile"}


def entry_of(root, listing, tool, where, file):
    family = tool if tool in ("make", "task") else "npm"
    wanted = {"make": base.MAKEFILES, "task": base.TASKFILES, "npm": ["package.json"]}[family]
    if where is None or not os.path.isdir(os.path.join(root, where)):
        return family, None
    up = where
    while True:
        for name in [file] if file else wanted:
            path = posixpath.normpath(posixpath.join(up, name))
            if (family, path) in listing:
                return family, path
        if family == "make" or up == "." or file:
            return family, None
        up = posixpath.dirname(up) or "."


def native_calls(root, a, listing):
    p = subprocess.run([a.scripts, root], capture_output=True, text=True, check=True)
    found = json.loads(p.stdout)
    for script in found:
        source = open(os.path.join(root, script["file"]), encoding="utf-8", errors="replace").read().replace("\r\n", "\n")
        if script["kind"] == "docker":
            # A word of a flag or of a comment is not a word of the script.
            source = re.sub(r"(?m)^[ \t]*#.*$|(?<![\w-])--[\w-]+=\S+", "", source)
        text, script["lines"], script["starts"] = "", [], []
        for part in script["parts"]:
            at = len(text.encode())
            script["starts"].append((at, part["extends"]))
            script["lines"] += [(at + o, line) for o, line in prior.lines_of(source, part)]
            text += part["text"] + "\n"
        script["text"] = text
    p = subprocess.run([a.shwalk], input=json.dumps([{"text": s["text"], "dir": s["dir"]} for s in found]),
                       capture_output=True, text=True, check=True)
    calls, unparsed = {}, 0
    for script, read in zip(found, json.loads(p.stdout)):
        if read is None:
            unparsed += 1
            continue
        seen = {}
        for command in read:
            hit = prior.called(command["words"])
            if not hit:
                continue
            tool, names, dirs, file = hit
            where = prior.joined(command["dir"], dirs)
            if script["kind"] == "docker":
                where = script.get("folders", {}).get(where)
            family, entry = entry_of(root, listing, tool, where, file)
            line = prior.line_at(script["lines"], command["at"])
            extends = next((e for start, e in reversed(script["starts"]) if start <= command["at"]), False)
            for name in names:
                status, refused = None, bool(name and entry and listing[family, entry] is None)
                if name and entry and listing[family, entry] is not None:
                    status = "linked" if name in listing[family, entry] else "missing"
                key = (script["file"], line, tool, name)
                seen[key] = seen.get(key, 0) + 1
                key += (seen[key],)
                call = {"file": script["file"], "line": line, "tool": tool, "name": name, "dir": where,
                        "status": status, "refused": refused, "kind": script["kind"], "extends": extends}
                old = calls.get(key)
                if old is None:
                    calls[key] = call
                elif not script["leftover"]:
                    old["extends"] = old["extends"] or extends
                    if (old["dir"], old["status"]) != (call["dir"], call["status"]):
                        old["dir"] = old["status"] = None
    return list(calls.values()), unparsed


def seeded(a, root, scratch, matched):
    """Rewrite linked names to names no list holds and count those that read missing."""
    shutil.rmtree(scratch, ignore_errors=True)
    shutil.copytree(root, scratch, symlinks=True, ignore=shutil.ignore_patterns(".git"))
    linked = sorted({(c["file"], c["line"], c["tool"], c["name"]) for _, c in matched if c["status"] == "linked"},
                    key=lambda k: hashlib.sha256(repr(k).encode()).hexdigest())[:SEEDS]
    wanted = []
    for file, line, tool, name in linked:
        full = os.path.join(scratch, file)
        rows = open(full, encoding="utf-8", errors="surrogateescape").read().split("\n")
        changed, n = re.subn(r"(?<=[ \t])%s(?![\w:./-])" % re.escape(name), name + "-zzseed", rows[line - 1], count=1)
        if n:
            rows[line - 1] = changed
            wanted.append((file, line, tool, name + "-zzseed"))
            open(full, "w", encoding="utf-8", errors="surrogateescape").write("\n".join(rows))
    status = {(c["file"], c["line"], c["tool"], c.get("name", "")): c["status"] for c in ours(a, scratch)[0]}
    shutil.rmtree(scratch, ignore_errors=True)
    if any(status.get(k) == "linked" for k in wanted):
        sys.exit("a seeded name reads linked: " + root)
    return len(wanted), sum(status.get(k) == "missing" for k in wanted)


def ours(a, root):
    report, digest = prior.read(a, root)
    return [c for c in report["calls"] if c["source"] in KINDS.values()], digest


def one(a, repo, host, sha):
    name = repo.replace("/", "__")
    root = os.path.join(base.WORK, "corpus", name)
    if not os.path.isdir(os.path.join(root, ".git")):
        shutil.rmtree(root, ignore_errors=True)
        os.makedirs(root)
        for cmd in (["git", "init", "-q"], ["git", "fetch", "-q", "--depth", "1", "https://%s/%s" % (host, repo), sha],
                    ["git", "checkout", "-q", "FETCH_HEAD"]):
            subprocess.run(cmd, cwd=root, check=True)
    scratch = os.path.join(base.WORK, "scratch", name)
    shutil.rmtree(scratch, ignore_errors=True)
    os.makedirs(scratch)
    native, unparsed = native_calls(root, a, prior.listings(root, scratch))
    report, digest = ours(a, root)
    matched, missing, extra = prior.compare(native, report)
    row = {"unparsed": unparsed, "digest": digest, "wrong": [], "reasons": {}, "ungraded": 0, "extends": 0}
    for kind in KINDS:
        row[kind] = {"calls": 0, "linked": 0, "unknown": 0}
    for n, c in matched:
        if not n["name"]:
            continue
        counts = row[n["kind"]]
        counts["calls"] += 1
        row["extends"] += n["extends"]
        if n["refused"] and c["status"] != "unknown":
            row["ungraded"] += 1
        elif c["status"] == "unknown":
            counts["unknown"] += 1
            key = n["kind"] + " " + c["reason"]
            row["reasons"][key] = row["reasons"].get(key, 0) + 1
        elif c["status"] == n["status"]:
            counts["linked"] += c["status"] == "linked"
        else:
            row["wrong"].append(["status", n["file"], n["line"], n["tool"], n["name"], c["status"], n["status"]])
        if "dir" in c and n["dir"] is not None and c["dir"] != n["dir"]:
            row["wrong"].append(["dir", n["file"], n["line"], n["tool"], n["name"], c["dir"], n["dir"]])
    row["wrong"] += [["missing", n["file"], n["line"], n["tool"], n["name"]] for n in missing]
    row["wrong"] += [["extra", c["file"], c["line"], c["tool"], c.get("name", "")] for c in extra]
    row["seeded"], row["seeded_missing"] = seeded(a, root, os.path.join(base.WORK, "seed", name), matched)
    shutil.rmtree(scratch, ignore_errors=True)
    return row


def grade(a):
    rows = []
    for repo, host, sha in json.load(open(a.pins)):
        saved = os.path.join(base.WORK, "rows", repo.replace("/", "__") + "@" + sha[:12] + ".json")
        if not os.path.exists(saved):
            os.makedirs(os.path.dirname(saved), exist_ok=True)
            row = one(a, repo, host, sha)
            json.dump(row, open(saved + ".part", "w"))
            os.replace(saved + ".part", saved)
        rows.append([repo, sha, json.load(open(saved))])
    total = {k: sum(r[k] for _, _, r in rows) for k in ("extends", "ungraded", "seeded", "seeded_missing", "unparsed")}
    for kind in KINDS:
        total[kind] = {k: sum(r[kind][k] for _, _, r in rows) for k in ("calls", "linked", "unknown")}
        total[kind]["unknown_share"] = round(total[kind]["unknown"] / max(total[kind]["calls"], 1), 4)
    total["reasons"] = {}
    for _, _, r in rows:
        for reason, n in r["reasons"].items():
            total["reasons"][reason] = total["reasons"].get(reason, 0) + n
    total["wrong"] = sum(len(r["wrong"]) for _, _, r in rows)
    total["digest"] = hashlib.sha256("".join(r["digest"] + "\n" for _, _, r in rows).encode()).hexdigest()
    print(json.dumps({"total": total, "repositories": rows}, indent=1, sort_keys=True))
    bar = (len(rows) >= 5 and total["gitlab"]["calls"] + total["docker"]["calls"] >= 150 and total["gitlab"]["calls"] >= 60
           and total["docker"]["calls"] >= 60 and total["extends"] >= 15 and total["wrong"] == 0
           and total["gitlab"]["linked"] >= 40 and total["docker"]["linked"] >= 20 and total["seeded_missing"] >= 20
           and max(total[k]["unknown_share"] for k in KINDS) <= 0.30)
    sys.exit(0 if bar else 1)


def record(a):
    scratch = os.path.join(base.WORK, "scratch", "record")
    shutil.rmtree(scratch, ignore_errors=True)
    os.makedirs(scratch)
    # The sandbox cannot read the home folder, so the tools run on a copy.
    tree = os.path.join(scratch, "tree")
    shutil.copytree(a.tree, tree, symlinks=True)
    calls, _ = native_calls(tree, a, prior.listings(tree, scratch))
    calls.sort(key=lambda c: (c["file"], c["line"], c["tool"], c["name"]))
    with open(a.out, "w") as out:
        out.write("[\n" + ",\n".join(json.dumps(c, sort_keys=True) for c in calls) + "\n]\n")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("mode", choices=["grade", "record"])
    for flag in ("bin", "scripts", "shwalk", "work", "tree", "out"):
        p.add_argument("-" + flag)
    p.add_argument("-pins", default=os.path.join(HERE, "pins.json"))
    a = p.parse_args()
    for flag in ("bin", "scripts", "shwalk", "tree"):
        if getattr(a, flag):
            setattr(a, flag, os.path.realpath(getattr(a, flag)))
    base.WORK = os.path.realpath(a.work)
    for d in ("home", "tmp"):
        os.makedirs(os.path.join(base.WORK, d), exist_ok=True)
    grade(a) if a.mode == "grade" else record(a)


if __name__ == "__main__":
    main()
