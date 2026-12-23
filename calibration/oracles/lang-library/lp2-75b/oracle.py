#!/usr/bin/env python3
"""Grade `fathom-lang agent-config` open_files against native readers.

Devcontainer entries come from `devcontainer read-configuration`, lines and every refusal from jsonc-parser.
The CLI reads past syntax errors, so a file jsonc-parser reports errors for counts as refused.
The reading of tasks and hooks is written here a second time, apart from the Go.

  oracle.py --setup TOOLS                 install the native readers into an empty directory
  oracle.py --tools TOOLS --record ROOT   write the native answers for the hand-written test tree
  oracle.py --tools TOOLS --binary B --work EMPTY_DIRECTORY   grade the pinned public repositories

Fetching needs the network. No fetched file is run: the CLI gets a Docker stub that does nothing.
Only counts, repository pins and positions are printed.
"""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

HERE = Path(__file__).resolve().parent
WANTED = re.compile(r"\.devcontainer\.json|\.devcontainer/([^/]+/)?devcontainer\.json"
                    r"|\.vscode/tasks\.json|\.claude/settings\.json")
LIFECYCLE = ["initializeCommand", "onCreateCommand", "updateContentCommand", "postCreateCommand",
             "postStartCommand", "postAttachCommand"]
SYSTEMS = ["linux", "osx", "windows"]
TOOLS = None


def run(*args, **kw):
    return subprocess.run(args, check=True, capture_output=True, **kw).stdout


def setup(tools):
    tools.mkdir(parents=True, exist_ok=True)
    assert not any(tools.iterdir()), "the tools directory must be empty"
    run("npm", "install", "--ignore-scripts", "--prefix", str(tools), "jsonc-parser@3.3.1",
        "@devcontainers/cli@0.93.0")
    stub = tools / "docker"
    stub.write_text("#!/bin/sh\nexit 0\n")
    stub.chmod(0o755)


def jsonc(text):
    env = dict(os.environ, NODE_PATH=str(TOOLS / "node_modules"))
    return json.loads(run("node", str(HERE / "native.js"), input=json.dumps({"text": text}).encode(), env=env))


def configuration(tree, file):
    """What the devcontainer CLI reads, or None when it refuses the file."""
    done = subprocess.run([str(TOOLS / "node_modules/.bin/devcontainer"), "read-configuration", "--docker-path",
                           str(TOOLS / "docker"), "--workspace-folder", str(tree), "--config", str(file)],
                          capture_output=True)
    if done.returncode:
        return None
    return json.loads(done.stdout)["configuration"]


def keys(node):
    return node.get("keys", {})


def holds(value):
    """How many commands one written lifecycle value holds."""
    forms = value.values() if isinstance(value, dict) else [value]
    return sum(1 for form in forms if isinstance(form, (str, list)) and form)


def devcontainer(tree, file, root):
    read = configuration(tree, file)
    if read is None:
        return None
    return [(keys(root)[k][0], k, holds(read[k]), "host" if k == "initializeCommand" else "container")
            for k in LIFECYCLE if read.get(k) is not None]


def tasks(tree, file, root):
    def written(node):
        return any(k in keys(node) for k in ("command", "script", "task"))

    found = []
    for block in [root] + [keys(root)[s][1] for s in SYSTEMS if s in keys(root)]:
        if "tasks" not in keys(block):
            continue
        listed = keys(block)["tasks"][1]
        if "items" not in listed or any("keys" not in t for t in listed["items"]):
            return None
        for task in listed["items"]:
            options = keys(task).get("runOptions")
            on = keys(options[1]).get("runOn") if options else None
            if not on or on[1].get("value") != "folderOpen":
                continue
            own = written(task) or any(written(keys(task)[s][1]) for s in SYSTEMS if s in keys(task))
            if not own and "type" in keys(task):
                own = keys(task)["type"][1].get("value") not in ("shell", "process")
            if not own:
                own = "dependsOn" not in keys(task) and "command" in keys(root)
            found.append((on[0], "folderOpen", int(own), "host"))
    return found


def hooks(tree, file, root):
    found = []
    if "hooks" not in keys(root):
        return found
    events = keys(root)["hooks"][1]
    if "keys" not in events:
        return None
    for event, (_, groups) in keys(events).items():
        if "items" not in groups:
            return None
        for group in groups["items"]:
            handlers = keys(group).get("hooks")
            if not handlers or "items" not in handlers[1] or any("type" not in keys(h) for h in handlers[1]["items"]):
                return None
            count = sum(1 for h in handlers[1]["items"] if keys(h)["type"][1].get("value") == "command")
            found.append((group["line"], event, count, "host"))
    return found


def kind(path):
    return "tasks" if path.endswith("tasks.json") else "hooks" if path.endswith("settings.json") else "devcontainer"


def native(tree):
    """(path, status, entries) for every file in the tree. An entry is (line, event, commands, where)."""
    paths = sorted(p.relative_to(tree).as_posix() for p in tree.rglob("*.json") if p.is_file())
    for path in filter(WANTED.fullmatch, paths):
        file = tree / path
        parsed = jsonc(file.read_bytes().decode("utf-8-sig", errors="replace"))
        found = None
        if not parsed.get("error") and "keys" in parsed["root"]:
            found = {"devcontainer": devcontainer, "tasks": tasks, "hooks": hooks}[kind(path)](
                tree, file, parsed["root"])
        status = "unknown" if found is None else "read"
        yield path, status, sorted(found or []), bool(parsed.get("duplicate"))


def record(root):
    lines = []
    for path, status, found, _ in native(root):
        lines.append(f"{path} {status}")
        lines += [f"{path}:{line} {event} {count} {where}" for line, event, count, where in found]
    body = ",\n".join("    " + json.dumps(s) for s in sorted(lines))
    out = root.parent / "opencommands-native.json"
    out.write_text('{\n  "Parsers": "jsonc-parser 3.3.1, @devcontainers/cli 0.93.0",\n'
                   f'  "Entries": [\n{body}\n  ]\n}}\n')
    print(len(lines), "lines")


def fetch(repo, commit, work):
    clone, tree = work / "git" / repo.replace("/", "__"), work / "tree" / repo.replace("/", "__")
    clone.mkdir(parents=True)
    tree.mkdir(parents=True)
    git = ("git", "-C", str(clone), "-c", "core.hooksPath=/dev/null")
    run(*git, "init", "-q")
    run(*git, "remote", "add", "origin", f"https://github.com/{repo}")
    run(*git, "fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", commit)
    for row in run(*git, "ls-tree", "-r", "-z", commit).split(b"\0"):
        if not row:
            continue
        meta, name = row.split(b"\t", 1)
        mode, what, blob = meta.split()
        name = name.decode("utf-8", "surrogateescape")
        if what != b"blob" or mode == b"120000" or ".." in name.split("/") or not WANTED.fullmatch(name):
            continue
        target = tree / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(run(*git, "cat-file", "blob", blob.decode()))
    return tree


def grade(binary, work):
    work.mkdir(parents=True, exist_ok=True)
    assert not any(work.iterdir()), "the work directory must be empty"
    total, repos, failures = Counter(), 0, 0
    digest = hashlib.sha256()
    for repo, commit in json.loads((HERE / "pins.json").read_bytes()):
        tree = fetch(repo, commit, work)
        args = (str(binary), "agent-config", "-root", str(tree))
        out = subprocess.run(args, capture_output=True).stdout
        assert subprocess.run(args, capture_output=True).stdout == out, "rerun differs"
        digest.update(out)
        mine = {f["path"]: f for f in json.loads(out)["open_files"]}
        theirs = {path: rest for path, *rest in native(tree)}
        repos += bool(theirs)
        for path in sorted(mine.keys() | theirs.keys()):
            status, found, duplicate = theirs.get(path, ("absent", [], False))
            file = mine.get(path, {"status": "absent"})
            what = kind(path)
            if file["status"] == "unknown" and status == "read" and duplicate:
                total["unknown_duplicate_key_native_reads"] += 1
                continue
            if file["status"] != status:
                failures += 1
                print("FAIL status", repo, path, file["status"], file.get("reason", ""), "native", status)
                continue
            if status != "read":
                total[what + "_files_unknown"] += 1
                continue
            total[what + "_files_read"] += 1
            total["inherited_unknown"] += "inherited_unknown" in file
            total["hooks_disabled"] += file.get("hooks_disabled", False)
            have = Counter((c["line"], c.get("event", "?"), c["commands"], c["where"]) for c in file["commands"])
            want = Counter(found)
            for entry in sorted((have - want).elements()):
                failures += 1
                print("FAIL ours only", repo, path, entry)
            for entry in sorted((want - have).elements()):
                failures += 1
                print("FAIL native only", repo, path, entry)
            for c in file["commands"]:
                total[what + "_entries"] += 1
                total["initializeCommand"] += c.get("event") == "initializeCommand"
                total["depends_on"] += c.get("commands_unknown") == "depends-on"
                total["bad_shape_values"] += c.get("commands_unknown") == "bad-shape"
                total["other_handlers"] += c.get("other_handlers", 0)
    print("repositories with a file", repos)
    print("totals", json.dumps(dict(sorted(total.items()))))
    print("output sha256", digest.hexdigest())
    short = (total["devcontainer_files_read"] + total["devcontainer_files_unknown"] < 100
             or total["devcontainer_entries"] < 200 or total["initializeCommand"] < 20
             or total["tasks_entries"] < 40 or total["hooks_entries"] < 40)
    print("failures", failures, "SHORT" if short else "")
    sys.exit(1 if failures or short else 0)


def main():
    global TOOLS
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--setup", type=Path)
    parser.add_argument("--tools", type=Path)
    parser.add_argument("--record", type=Path)
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--work", type=Path)
    args = parser.parse_args()
    if args.setup:
        return setup(args.setup.resolve())
    TOOLS = args.tools.resolve()
    if args.record:
        return record(args.record.resolve())
    grade(args.binary.resolve(), args.work.resolve())


if __name__ == "__main__":
    main()
