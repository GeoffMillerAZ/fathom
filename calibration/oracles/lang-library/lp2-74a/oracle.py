#!/usr/bin/env python3
"""Grade `fathom-lang commands` against npm, go-task and GNU make.

  python3 -I oracle.py grade -bin <fathom-lang> -work <empty dir> [-pins pins.json]
  python3 -I oracle.py record -work <empty dir> -tree <fixture dir> -out native.json

grade fetches the pinned repositories into the work folder. record writes the native listings of one local tree.
Every native run is confined by sandbox-exec: no network, writes only under the work folder, no reads of the
home folder. make runs $(shell ...) while it parses and task can run dynamic variables, so do not drop it.
Needs npm, task, make and yq. Output holds names and paths only.
"""
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys

TASKFILES = ["Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
             "Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml"]
MAKEFILES = ["GNUmakefile", "makefile", "Makefile"]
SPECIAL = re.compile(r"^\.[A-Z_]+$")
PER_TOOL = 40
# The share measured for the reading. It is a regression floor, not the bar of the row.
FLOOR = 0.8371

WORK = ""


def sandboxed(cmd, cwd, timeout=120):
    home = os.path.realpath(os.path.expanduser("~"))
    profile = ('(version 1)(allow default)(deny network*)(deny file-read* (subpath "%s"))'
               '(deny file-write*)(allow file-write* (subpath "%s")(subpath "/dev"))') % (home, WORK)
    env = {"PATH": os.environ["PATH"], "HOME": WORK + "/home", "TMPDIR": WORK + "/tmp", "LC_ALL": "C",
           "TASK_TEMP_DIR": WORK + "/tmp/task"}
    try:
        return subprocess.run(["sandbox-exec", "-p", profile] + cmd, cwd=cwd, env=env, timeout=timeout,
                              stdin=subprocess.DEVNULL, capture_output=True, text=True, errors="replace")
    except subprocess.TimeoutExpired:
        return subprocess.CompletedProcess(cmd, 124, "", "timeout")


def entries(root):
    """The files each tool is started on, found without the reader."""
    out = []
    for d, dirs, files in os.walk(root):
        dirs[:] = sorted(x for x in dirs if x not in (".git", "node_modules"))
        regular = [f for f in files if not os.path.islink(os.path.join(d, f))]
        found = [("npm", "package.json" if "package.json" in regular else None),
                 ("task", next((n for n in TASKFILES if n in regular), None)),
                 ("make", next((n for n in MAKEFILES if n in regular), None))]
        out += [(tool, os.path.relpath(os.path.join(d, name), root)) for tool, name in found if name]
    return sorted(out, key=lambda e: (e[1], e[0]))


def task_names(root, path):
    p = sandboxed(["task", "--list-all", "--json", "--taskfile", os.path.join(root, path)],
                  os.path.dirname(os.path.join(root, path)))
    if p.returncode:
        return None
    return sorted(t.get("task") or t["name"] for t in json.loads(p.stdout).get("tasks") or [])


def make_names(root, path):
    full = os.path.join(root, path)
    p = sandboxed(["make", "-pnr", "-f", os.path.basename(full), "MAKE=true"], os.path.dirname(full))
    if "# Finished Make data base" not in p.stdout or p.returncode not in (0, 1, 2):
        return None, False, set()
    names, phony, on, previous = set(), set(), False, ""
    for line in p.stdout.split("\n"):
        if line.startswith("# Implicit Rules") or line.startswith("# Files"):
            on = True
        elif line.startswith("# files hash-table stats"):
            on = False
        if on and line and line[0] not in "#\t " and ":" in line and previous != "# Not a target:":
            head, _, rest = line.partition(":")
            if head == ".PHONY":
                phony.update(x[2:] if x.startswith("./") else x for x in rest.split())
            if not re.match(r"\s*:?=", rest) and not re.match(r"^\s*[^\s=]+\s*[:+?]?=", rest):
                for name in head.split():
                    if not SPECIAL.match(name):
                        names.add(name[2:] if name.startswith("./") else name)
        previous = line
    return sorted(names), p.returncode != 0, phony


def native(root, scratch):
    """Return {(tool, entry): names or None}, the callable task names and the kinds of the Make targets."""
    listing, callable_tasks, kinds = {}, {}, {}
    blank = os.path.join(scratch, "blank")
    shutil.copytree(root, blank, symlinks=True, ignore=shutil.ignore_patterns(".git"))
    for d, _, files in os.walk(blank):
        for f in files:
            full = os.path.join(d, f)
            if f.endswith((".yml", ".yaml")) and not os.path.islink(full):
                src = open(full, "rb").read()
                cut = re.sub(rb"(?m)^([ \t]+)internal:[ \t]*true[ \t]*(#[^\n]*)?$", b"", src)
                cut = re.sub(rb"([{,][ \t]*)internal:[ \t]*true", rb"\1internal: false", cut)
                if cut != src:
                    open(full, "wb").write(cut)
    for tool, path in entries(root):
        if tool == "npm":
            p = sandboxed(["npm", "pkg", "get", "scripts", "--workspaces=false"],
                          os.path.dirname(os.path.join(root, path)))
            value = None
            if not p.returncode:
                value = json.loads(p.stdout or "{}")
                value = sorted(k for k, v in value.items() if isinstance(v, str)) if isinstance(value, dict) else []
            listing[tool, path] = value
        elif tool == "task":
            listing[tool, path] = task_names(blank, path)
            callable_tasks[path] = task_names(root, path)
        else:
            names, _, phony = make_names(root, path)
            listing[tool, path] = names
            if names is not None:
                kinds[path] = {"phony": [n for n in names if "%" not in n and n in phony],
                               "file": [n for n in names if "%" not in n and n not in phony]}
    return listing, callable_tasks, kinds


def printed(tool, scratch, command):
    """Run one command in the rewritten tree. Return the directory it printed, or None."""
    entry = os.path.join(scratch, command["entry"])
    cwd = os.path.dirname(entry)
    if tool == "npm":
        cmd = ["npm", "run", "--silent", "--ignore-scripts", "--workspaces=false", command["name"]]
    elif tool == "task":
        cmd = ["task", "--silent", "--taskfile", entry, command["name"]]
    else:
        cmd = ["make", "-s", "-r", "-f", os.path.basename(entry), command["name"]]
    p = sandboxed(cmd, cwd, 30)
    lines = [x for x in p.stdout.split("\n") if x.startswith(scratch)]
    if p.returncode or not lines:
        return None
    return os.path.relpath(lines[-1], scratch)


def rewrite(root, scratch):
    """Copy the tree and make every command print its directory."""
    shutil.copytree(root, scratch, symlinks=True, ignore=shutil.ignore_patterns(".git"))
    for d, _, files in os.walk(scratch):
        for f in files:
            full = os.path.join(d, f)
            if os.path.islink(full):
                continue
            if f == "package.json":
                try:
                    manifest = json.load(open(full, encoding="utf-8-sig"))
                    manifest["scripts"] = {k: "pwd -P" for k in manifest["scripts"]}
                except (ValueError, KeyError, TypeError, AttributeError):
                    continue
                for key in ("devEngines", "packageManager"):
                    manifest.pop(key, None)
                json.dump(manifest, open(full, "w"))
            elif f.endswith((".yml", ".yaml")):
                if "tasks:" not in open(full, errors="replace").read():
                    continue
                sandboxed(["yq", "-i", 'del(.dotenv) | del(.env) | del(.method) | del(.run) | .tasks[] |= '
                           '({"cmds": ["pwd -P"]} + (select(tag == "!!map") | pick(["dir", "internal", "aliases"])) '
                           '// {"cmds": ["pwd -P"]})', full], d)
            elif f in MAKEFILES or f.endswith((".mk", ".make")):
                out, recipe, continued = [], False, False
                for line in open(full, errors="surrogateescape").read().split("\n"):
                    if continued or (recipe and line.startswith("\t")):
                        continued = line.endswith("\\")
                        continue
                    recipe = False
                    out.append(line)
                    rule = re.match(r"^(?![.\t# ])[^=]*?::?(?![:=])(.*)$", line)
                    if rule and not re.search(r"^[^;#]*=", rule.group(1)) and not line.endswith("\\"):
                        out.append("\t@pwd -P")
                        recipe = True
                open(full, "w", errors="surrogateescape").write("\n".join(out))


def pick(commands):
    """Commands to run, those outside the root or through an include first, spread by digest."""
    def key(c):
        plain = c["dir"] == "." and "namespace" not in c and c["file"] == c["entry"]
        return plain, hashlib.sha256((c["entry"] + "\0" + c["name"]).encode()).hexdigest()
    return sorted(commands, key=key)


def grade(a):
    pins = json.load(open(a.pins))
    totals = {t: {"native": 0, "clean": 0, "include": 0, "below_root": 0, "files": 0, "partial": 0, "unlisted": 0,
                  "missing": 0, "extra": 0, "internal_wrong": 0, "dir_checked": 0, "dir_wrong": 0,
                  "dir_unrun": 0, "vendored": 0, "vendored_wrong": 0} for t in ("npm", "task", "make")}
    differences, rows, digest = [], [], hashlib.sha256()
    for repo, sha in pins:
        name = repo.replace("/", "__")
        root = os.path.join(WORK, "corpus", name)
        if not os.path.isdir(root):
            os.makedirs(root)
            for cmd in (["git", "init", "-q"], ["git", "fetch", "-q", "--depth", "1", "https://github.com/" + repo, sha],
                        ["git", "checkout", "-q", "FETCH_HEAD"]):
                subprocess.run(cmd, cwd=root, check=True)
        runs = [subprocess.run([a.bin, "commands", "-root", root], capture_output=True) for _ in range(2)]
        if runs[0].stdout != runs[1].stdout:
            sys.exit("rerun differs: " + repo)
        digest.update(runs[0].stdout)
        report = json.loads(runs[0].stdout)
        scratch = os.path.join(WORK, "scratch", name)
        shutil.rmtree(scratch, ignore_errors=True)
        os.makedirs(scratch)
        listing, callable_tasks, _ = native(root, scratch)
        status = {(f["tool"], f["path"]): f["status"] for f in report["files"]}
        row = {t: 0 for t in totals}
        for f in report["files"]:
            if f.get("vendored", False) != ("vendor" in f["path"].split("/")[:-1]):
                totals[f["tool"]]["vendored_wrong"] += 1
                differences.append([repo, "vendored", f["path"]])
        for (tool, path), names in sorted(listing.items()):
            total = totals[tool]
            total["files"] += 1
            # A vendored file is checked like any other and left out of the counts and the share.
            vendored = "vendor" in path.split("/")[:-1]
            if names is None:
                total["unlisted"] += 1
                continue
            ours = [c for c in report["commands"] if c["tool"] == tool and c["entry"] == path]
            if vendored:
                total["vendored"] += len(names)
            else:
                total["native"] += len(names)
                row[tool] += len(names)
                total["include"] += sum(1 for c in ours if "namespace" in c and c.get("name") in names)
                total["below_root"] += len(names) if os.path.dirname(path) else 0
            if status.get((tool, path)) != "read":
                total["partial"] += 1
                continue
            total["clean"] += 0 if vendored else len(names)
            got = {c["name"] for c in ours if "name" in c}
            missing, extra = sorted(set(names) - got), sorted(got - set(names))
            total["missing"] += len(missing)
            total["extra"] += len(extra)
            if missing or extra:
                differences.append([repo, tool, path, missing[:5], extra[:5]])
            if tool == "task" and callable_tasks.get(path) is not None:
                want = set(callable_tasks[path])
                wrong = sorted(c["name"] for c in ours if "name" in c and c["callable"] != (c["name"] in want))
                total["internal_wrong"] += len(wrong)
                if wrong:
                    differences.append([repo, "internal", path, wrong[:5]])
        run = os.path.join(scratch, "run")
        rewrite(root, run)
        for tool, total in totals.items():
            done = 0
            usable = [c for c in report["commands"] if c["tool"] == tool and c["callable"] and "name" in c
                      and "dir" in c and status.get((tool, c["entry"])) == "read"
                      and "vendor" not in c["entry"].split("/")[:-1]]
            for command in pick(usable)[:PER_TOOL * 3]:
                if done >= PER_TOOL // 2:
                    break
                got = printed(tool, run, command)
                if got is None:
                    total["dir_unrun"] += 1
                    continue
                done += 1
                total["dir_checked"] += 1
                if got != command["dir"]:
                    total["dir_wrong"] += 1
                    differences.append([repo, "dir", command["entry"], command["name"], command["dir"], got])
        rows.append([repo, sha, row])
    native_total = sum(t["native"] for t in totals.values())
    share = round(sum(t["clean"] for t in totals.values()) / native_total, 4)
    print(json.dumps({"repositories": rows, "totals": totals, "native": native_total, "clean_share": share,
                      "output_sha256": digest.hexdigest(), "differences": differences}, indent=1))
    if differences or share < FLOOR:
        sys.exit(1)


def record(a):
    scratch = os.path.join(WORK, "scratch", "record")
    shutil.rmtree(scratch, ignore_errors=True)
    os.makedirs(scratch)
    tree = os.path.join(scratch, "tree")
    shutil.copytree(a.tree, tree)
    listing, callable_tasks, kinds = native(tree, scratch)
    report = [{"tool": t, "entry": p, "names": n, "callable": callable_tasks.get(p) if t == "task" else n}
              for (t, p), n in sorted(listing.items())]
    run = os.path.join(scratch, "run")
    rewrite(tree, run)
    for item in report:
        item.update(kinds.get(item["entry"], {}) if item["tool"] == "make" else {})
        item["dirs"] = {}
        for name in item["callable"]:
            got = printed(item["tool"], run, {"entry": item["entry"], "name": name})
            if got is not None:
                item["dirs"][name] = got
    with open(a.out, "w") as out:
        json.dump(report, out, indent=1, sort_keys=True)
        out.write("\n")


def main():
    global WORK
    ap = argparse.ArgumentParser()
    ap.add_argument("mode", choices=["grade", "record"])
    ap.add_argument("-work", required=True)
    ap.add_argument("-bin")
    ap.add_argument("-pins", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "pins.json"))
    ap.add_argument("-tree")
    ap.add_argument("-out")
    a = ap.parse_args()
    WORK = os.path.realpath(a.work)
    os.makedirs(WORK + "/home", exist_ok=True)
    os.makedirs(WORK + "/tmp", exist_ok=True)
    grade(a) if a.mode == "grade" else record(a)


if __name__ == "__main__":
    main()
