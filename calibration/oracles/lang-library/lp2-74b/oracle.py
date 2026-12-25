#!/usr/bin/env python3
"""Grade `fathom-lang commands -calls` against GitHub's workflow parser, mvdan/sh and the native command lists.

  python3 -I oracle.py grade -bin <fathom-lang> -shwalk <this module's binary> -tools <dir holding node_modules> \
      -work <empty dir> [-pins pins.json]
  python3 -I oracle.py record -shwalk ... -tools ... -work <empty dir> -tree <fixture dir> -out native.json

Build shwalk with `go build -o <file> .` here. tools holds `npm install @actions/workflow-parser`.
grade fetches the pinned repositories into the work folder and saves one JSON per repository, so a second start
goes on from there. The native listings are those of ../lp2-74a/oracle.py, run in its sandbox.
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
spec = importlib.util.spec_from_file_location("lp274a", os.path.join(HERE, "..", "lp2-74a", "oracle.py"))
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)

SEEDS = 40
# The calls no reader could resolve. They are counted apart and left out of the unknown share.
APART = ("shell-not-sh", "computed-word", "catch-all")
# The calls of other sources are counted apart and not graded.
GRADED = ("actions", "npm-script")
TOOLS = ("make", "task", "npm", "pnpm", "yarn")
BUILTIN = {
    "pnpm": "add approve-builds audit bin cache ci config create dedupe deploy dlx doctor env exec fetch i import init "
            "install it link list ln ls outdated pack patch patch-commit prune publish rb rebuild remove rm root "
            "self-update server setup store un uninstall unlink up update version why licenses node".split(),
    "yarn": "add audit autoclean bin cache check config constraints create dedupe dlx exec explain generate-lock-entry "
            "global help import info init install licenses link list login logout node npm outdated owner pack patch "
            "patch-commit plugin policies publish rebuild remove search set stage tag team unlink unplug up upgrade "
            "upgrade-interactive version versions why".split(),
}
# Options that take a value: the directory ones, the file ones and the others.
DIRS = {"make": ["-C", "--directory"], "task": ["-d", "--dir"], "npm": ["-C", "--prefix"], "pnpm": ["-C", "--dir"],
        "yarn": ["--cwd"]}
FILES = {"make": ["-f", "--file", "--makefile"], "task": ["-t", "--taskfile"]}
VALUES = {"make": ["-I", "-o", "-W"], "task": ["-C", "--concurrency", "-o", "--output", "-I", "--interval", "--sort",
                                                "--output-group-begin", "--output-group-end"],
          "npm": ["--loglevel", "--userconfig", "--cache", "--registry", "-w", "--workspace"],
          "pnpm": ["--loglevel", "--reporter", "--filter", "-F", "--filter-prod"], "yarn": []}
NONE = {"make": ["-v", "--version", "-h", "--help"],
        "task": ["-l", "--list", "-a", "--list-all", "--version", "-h", "--help", "-i", "--init", "--summary",
                 "--completion"]}


PACKAGE_FLAGS = ["-s", "--silent", "-q", "--quiet", "-g", "--global", "-y", "--yes", "-f", "--force", "--if-present",
                 "--frozen-lockfile", "--immutable", "--prefer-offline", "--offline", "--ignore-scripts", "--stream",
                 "--parallel"]
SELECTS = {"npm": ["-w", "--workspace", "-ws", "--workspaces"],
           "pnpm": ["-r", "--recursive", "--filter", "-F", "-w", "--workspace-root", "--filter-prod"], "yarn": []}


def unwrap(words):
    while words and words[0] in ("sudo", "env", "time", "nice", "nohup", "exec", "command"):
        wrapper, words = words[0], words[1:]
        while words and words[0] is not None and (words[0].startswith("-") or "=" in words[0]):
            if wrapper == "command" and words[0] in ("-v", "-V"):
                return []
            words = words[2 if (wrapper, words[0]) in (("sudo", "-u"), ("nice", "-n")) else 1:]
    return words


def called(words):
    """Return (tool, names, directory options, file) of one command, or None when it calls no script or target."""
    words = unwrap(words)
    if not words or words[0] not in TOOLS:
        return None
    tool, rest = words[0], list(words[1:])
    packages = tool not in ("make", "task")
    names, dirs, file, computed, i = [], [], None, False, 0
    while i < len(rest):
        w = rest[i]
        i += 1
        if w is None:
            computed = True
            continue
        if w == "--":
            if tool == "make":
                continue
            break
        if len(w) < 2 or w[0] != "-":
            if packages or "=" not in w:
                names.append(w)
                if tool in ("pnpm", "yarn") and w not in ("run", "run-script"):
                    break
            continue
        option, eq, value = w.partition("=")
        if not w.startswith("--") and len(w) > 2 and w != "-ws":
            option, eq, value = w[:2], "=", w[2:]
        if option in NONE.get(tool, NONE["make"]):
            return None
        if option in DIRS[tool] + FILES.get(tool, []) + VALUES[tool] and not (tool == "pnpm" and option == "-w"):
            if not eq and i < len(rest):
                value = rest[i]
                computed = computed or value is None
                i += 1
            if option in DIRS[tool]:
                dirs.append(value)
            elif option in FILES.get(tool, []):
                file = value
        elif packages:
            # An unread option may take the next word, so no name is read after it.
            decided = len(names) > 1 or len(names) == 1 and names[0] not in ("run", "run-script")
            known = option in PACKAGE_FLAGS + SELECTS[tool] or option.startswith("--no-")
            if not (decided or eq or known) and i < len(rest) and (rest[i] is None or not rest[i].startswith("-")):
                return tool, [""], dirs, file
        elif tool == "make" and w in ("-j", "-l") and i < len(rest) and rest[i] and re.fullmatch(r"[0-9.]+", rest[i]):
            i += 1
    if packages:
        if not names:
            return None
        sub = names[0]
        if sub in ("run", "run-script") or tool == "npm" and sub in ("rum", "urn"):
            names = names[1:2] or ([""] if computed else [])
        elif sub in ("test", "start") or tool != "yarn" and (sub == "t" or tool == "npm" and sub == "tst"):
            names = ["test" if sub in ("t", "tst") else sub]
        elif tool == "npm" and sub in ("stop", "restart"):
            names = [sub]
        elif tool == "yarn" and sub in ("workspace", "workspaces"):
            names = [""]
        elif tool != "npm" and sub not in BUILTIN[tool]:
            names = [sub]
        else:
            return None
        if not names:
            return None
    elif not names:
        names = ["default" if tool == "task" and not computed else ""]
    return tool, names, dirs, file


def joined(start, dirs):
    for d in dirs:
        if start is None or d is None or posixpath.isabs(d):
            return None
        start = posixpath.normpath(posixpath.join(start, d))
    if start is None or start == ".." or start.startswith("../"):
        return None
    return start


def checked_out(checkouts):
    """The one folder of the workspace that holds this tree, "." when no path is set, or None."""
    found = set()
    for c in checkouts:
        written = c["path"]
        at = "." if written is None else posixpath.normpath(written)
        if c["repository"] is not None or "$" in at or at.startswith(("/", "~", "../")) or at == "..":
            return None
        found.add(at)
    return None if len(found) > 1 else next(iter(found), ".")


def in_tree(where, at):
    """Map a folder of the workspace to a folder of the tree."""
    if where is None or at == ".":
        return where
    if where == at:
        return "."
    return where[len(at) + 1:] if at is not None and where.startswith(at + "/") else None


def lines_of(source, step):
    """Return (byte offset in the run text, line in the file) of each word, found in order in the source."""
    src = source.encode()
    rows = src.split(b"\n")
    at = sum(len(r) + 1 for r in rows[:step["line"] - 1])
    row = rows[step["line"] - 1]
    head = row.decode(errors="replace")[step["column"] - 1:]
    at = at + len(row) + 1 if head[:1] in ("|", ">") else at + step["column"] - 1
    found = []
    for word in re.finditer(rb"\S+", step["text"].encode()):
        hit = -1 if word[0].startswith(b"${_gha}") else src.find(word[0], at)
        if hit >= 0:
            at = hit + len(word[0])
            found.append((word.start(), src.count(b"\n", 0, hit) + 1))
    return found


def line_at(found, offset):
    return next((line for start, line in reversed(found) if start <= offset), 0)


def scripts(root, tools):
    """Every shell text of the tree: GitHub's parser for the steps, json for the package scripts."""
    p = subprocess.run(["node", os.path.join(HERE, "steps.mjs"), tools, root], capture_output=True, text=True, check=True)
    read = json.loads(p.stdout)
    out = []
    for step in read["steps"]:
        shell = (step["shell"] or "").split()
        if shell and posixpath.basename(shell[0]) not in ("sh", "bash", "pwsh", "powershell", "cmd"):
            continue
        source = open(os.path.join(root, step["file"]), encoding="utf-8", errors="replace").read().replace("\r\n", "\n")
        written = step["dir"]
        start = "."
        if written is not None:
            computed = "$" in written or "`" in written or written.startswith(("/", "~"))
            start = None if computed else posixpath.normpath(written)
        out.append({"file": step["file"], "source": "actions", "text": step["text"], "dir": start, "own": step["own"],
                    "at": checked_out(step["checkout"]), "lines": lines_of(source, step)})
    for d, dirs, files in os.walk(root):
        dirs[:] = sorted(x for x in dirs if x not in (".git", "node_modules"))
        full = os.path.join(d, "package.json")
        if "package.json" not in files or os.path.islink(full):
            continue
        source = open(full, encoding="utf-8-sig", errors="replace").read()
        try:
            declared = json.loads(source)["scripts"].items()
        except (ValueError, KeyError, TypeError, AttributeError):
            continue
        rel = os.path.relpath(full, root)
        from_scripts = source.find('"scripts"')
        for name, text in declared:
            key = re.compile(re.escape(json.dumps(name, ensure_ascii=False)) + r"\s*:").search(source, from_scripts)
            if isinstance(text, str) and key:
                line = source.count("\n", 0, key.start()) + 1
                out.append({"file": rel, "source": "npm-script", "text": text, "dir": posixpath.dirname(rel) or ".",
                            "own": False, "at": ".", "lines": [(0, line)]})
    return out


def native_calls(root, a, listing):
    found = scripts(root, a.tools)
    p = subprocess.run([a.shwalk], input=json.dumps([{"text": s["text"], "dir": s["dir"]} for s in found]),
                       capture_output=True, text=True, check=True)
    calls, unparsed = [], 0
    for script, read in zip(found, json.loads(p.stdout)):
        if read is None:
            unparsed += 1
            continue
        for command in read:
            hit = called(command["words"])
            if not hit:
                continue
            tool, names, dirs, file = hit
            where = joined(command["dir"], dirs)
            where = None if script["at"] is None else in_tree(where, script["at"])
            family = tool if tool in ("make", "task") else "npm"
            wanted = {"make": base.MAKEFILES, "task": base.TASKFILES, "npm": ["package.json"]}[family]
            entry = None
            if where is not None and os.path.isdir(os.path.join(root, where)):
                up = where
                while entry is None:
                    names_here = [file] if file else wanted
                    entry = next((posixpath.normpath(posixpath.join(up, n)) for n in names_here
                                  if (family, posixpath.normpath(posixpath.join(up, n))) in listing), None)
                    if family == "make" or up == "." or file:
                        break
                    up = posixpath.dirname(up) or "."
            for name in names:
                status, refused = None, bool(name and entry and listing[family, entry] is None)
                if name and entry and listing[family, entry] is not None:
                    status = "linked" if name in listing[family, entry] else "missing"
                calls.append({"file": script["file"], "line": line_at(script["lines"], command["at"]), "tool": tool,
                              "name": name, "dir": where, "status": status, "refused": refused, "source": script["source"],
                              "own": script["own"]})
    return calls, unparsed


def listings(root, scratch):
    """The lp2-74a listings. A Makefile that stops make while it is read has no listing."""
    listing = base.native(root, scratch)[0]
    for tool, path in list(listing):
        if tool == "make":
            full = os.path.join(root, path)
            p = base.sandboxed(["make", "-pnr", "-f", os.path.basename(full), "MAKE=true"], os.path.dirname(full))
            if re.search(r"(?m)^[^:\n]+:\d+: \*\*\* .*Stop\.$", p.stderr):
                listing[tool, path] = None
    return listing


def read(a, root):
    runs = [subprocess.run([a.bin, "commands", "-calls", "-root", root], capture_output=True) for _ in range(2)]
    if runs[0].stdout != runs[1].stdout:
        sys.exit("rerun differs: " + root)
    return json.loads(runs[0].stdout), hashlib.sha256(runs[0].stdout).hexdigest()


def compare(native, ours):
    """Match each native call with one of ours by file, line, tool and name."""
    left = {}
    for c in ours:
        left.setdefault((c["file"], c["line"], c["tool"], c.get("name", "")), []).append(c)
    matched, missing = [], []
    for n in native:
        same = left.get((n["file"], n["line"], n["tool"], n["name"]))
        if not same:
            missing.append(n)
            continue
        same.sort(key=lambda c: c.get("dir") != n["dir"])
        matched.append((n, same.pop(0)))
    # A call whose name the shell computes is not a call with literal words.
    extra = [c for rest in left.values() for c in rest if not (c.get("reason") == "computed-word" and "name" not in c)]
    return matched, missing, extra


def seeded(a, root, scratch, matched):
    """Rewrite linked names to names no list holds and count those that read missing."""
    shutil.rmtree(scratch, ignore_errors=True)
    shutil.copytree(root, scratch, symlinks=True, ignore=shutil.ignore_patterns(".git"))
    linked = sorted({(c["file"], c["line"], c["tool"], c["name"]) for _, c in matched
                     if c["status"] == "linked" and c["source"] == "actions"},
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
    report, _ = read(a, scratch)
    status = {(c["file"], c["line"], c["tool"], c.get("name", "")): c["status"] for c in report["calls"]}
    shutil.rmtree(scratch, ignore_errors=True)
    if any(status.get(k) == "linked" for k in wanted):
        sys.exit("a seeded name reads linked: " + root)
    return len(wanted), sum(status.get(k) == "missing" for k in wanted)


def one(a, repo, sha):
    name = repo.replace("/", "__")
    root = os.path.join(base.WORK, "corpus", name)
    if not os.path.isdir(os.path.join(root, ".git")):
        shutil.rmtree(root, ignore_errors=True)
        os.makedirs(root)
        for cmd in (["git", "init", "-q"], ["git", "fetch", "-q", "--depth", "1", "https://github.com/" + repo, sha],
                    ["git", "checkout", "-q", "FETCH_HEAD"]):
            subprocess.run(cmd, cwd=root, check=True)
    scratch = os.path.join(base.WORK, "scratch", name)
    shutil.rmtree(scratch, ignore_errors=True)
    os.makedirs(scratch)
    listing = listings(root, scratch)
    native, unparsed = native_calls(root, a, listing)
    report, digest = read(a, root)
    matched, missing, extra = compare(native, [c for c in report["calls"] if c["source"] in GRADED])
    family = lambda tool: tool if tool in ("make", "task") else "npm"
    row = {"calls": {t: 0 for t in ("make", "task", "npm")}, "own_dir": 0, "linked": {t: 0 for t in ("make", "task", "npm")},
           "literal": 0, "unknown": 0, "ungraded": 0, "reasons": {}, "unparsed": unparsed, "wrong": [], "digest": digest, "apart": 0, "other_sources": {}}
    for c in report["calls"]:
        if c["source"] not in GRADED:
            row["other_sources"][c["source"]] = row["other_sources"].get(c["source"], 0) + 1
    for n, c in matched:
        if not n["name"]:
            continue
        row["literal"] += 1
        row["calls"][family(n["tool"])] += 1
        row["own_dir"] += n["own"]
        if n["refused"] and c["status"] != "unknown":
            row["ungraded"] += 1
        elif c["status"] == "unknown":
            row["unknown"] += 1
            row["apart"] += c["reason"] in APART
            row["reasons"][c["reason"]] = row["reasons"].get(c["reason"], 0) + 1
        elif c["status"] == n["status"]:
            row["linked"][family(n["tool"])] += c["status"] == "linked"
        else:
            row["wrong"].append(["status", n["file"], n["line"], n["tool"], n["name"], c["status"], n["status"]])
        if "dir" in c and c["dir"] != n["dir"]:
            row["wrong"].append(["dir", n["file"], n["line"], n["tool"], n["name"], c["dir"], n["dir"]])
    row["wrong"] += [["missing", n["file"], n["line"], n["tool"], n["name"]] for n in missing]
    row["wrong"] += [["extra", c["file"], c["line"], c["tool"], c.get("name", "")] for c in extra]
    row["seeded"], row["seeded_missing"] = seeded(a, root, os.path.join(base.WORK, "seed", name), matched)
    shutil.rmtree(scratch, ignore_errors=True)
    return row


def grade(a):
    rows = []
    for repo, sha in json.load(open(a.pins)):
        saved = os.path.join(base.WORK, "rows", repo.replace("/", "__") + "@" + sha[:12] + ".json")
        if not os.path.exists(saved):
            os.makedirs(os.path.dirname(saved), exist_ok=True)
            row = one(a, repo, sha)
            json.dump(row, open(saved + ".part", "w"))
            os.replace(saved + ".part", saved)
        rows.append([repo, sha, json.load(open(saved))])
    total = {k: sum(r[k] for _, _, r in rows) for k in ("literal", "own_dir", "unknown", "apart", "ungraded", "seeded", "seeded_missing", "unparsed")}
    for key in ("calls", "linked"):
        total[key] = {t: sum(r[key][t] for _, _, r in rows) for t in ("make", "task", "npm")}
    for key in ("reasons", "other_sources"):
        total[key] = {}
        for _, _, r in rows:
            for k, n in r[key].items():
                total[key][k] = total[key].get(k, 0) + n
    total["unknown_share"] = round((total["unknown"] - total["apart"]) / max(total["literal"] - total["apart"], 1), 4)
    total["wrong"] = sum(len(r["wrong"]) for _, _, r in rows)
    print(json.dumps({"total": total, "repositories": rows}, indent=1, sort_keys=True))
    bar = (len(rows) >= 5 and total["literal"] >= 200 and min(total["calls"].values()) >= 40 and total["own_dir"] >= 30
           and total["wrong"] == 0 and sum(total["linked"].values()) >= 120 and min(total["linked"].values()) >= 25
           and total["unknown_share"] <= 0.10 and total["seeded_missing"] >= 20)
    sys.exit(0 if bar else 1)


def record(a):
    scratch = os.path.join(base.WORK, "scratch", "record")
    shutil.rmtree(scratch, ignore_errors=True)
    os.makedirs(scratch)
    # The sandbox cannot read the home folder, so the tools run on a copy.
    tree = os.path.join(scratch, "tree")
    shutil.copytree(a.tree, tree, symlinks=True)
    calls, _ = native_calls(tree, a, listings(tree, scratch))
    calls.sort(key=lambda c: (c["file"], c["line"], c["tool"], c["name"]))
    with open(a.out, "w") as out:
        out.write("[\n" + ",\n".join(json.dumps(c, sort_keys=True) for c in calls) + "\n]\n")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("mode", choices=["grade", "record"])
    for flag in ("bin", "shwalk", "tools", "work", "tree", "out"):
        p.add_argument("-" + flag)
    p.add_argument("-pins", default=os.path.join(HERE, "pins.json"))
    a = p.parse_args()
    for flag in ("bin", "shwalk", "tools", "tree"):
        if getattr(a, flag):
            setattr(a, flag, os.path.realpath(getattr(a, flag)))
    base.WORK = os.path.realpath(a.work)
    for d in ("home", "tmp"):
        os.makedirs(os.path.join(base.WORK, d), exist_ok=True)
    grade(a) if a.mode == "grade" else record(a)


if __name__ == "__main__":
    main()
