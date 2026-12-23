#!/usr/bin/env python3
"""Grade `fathom-lang agent-config` instruction_files against commonmark.js and `git ls-tree`.

The rule for what is a path and what it resolves to is written here a second time, apart from the Go.

  oracle.py --setup TOOLS                 install commonmark.js into an empty directory
  oracle.py --tools TOOLS --record ROOT   write the native answers for the hand-written test tree
  oracle.py --tools TOOLS --binary B --work EMPTY_DIRECTORY   grade the pinned public repositories

Fetching needs the network. No fetched file is run. Instruction files are written with their content,
every other path as an empty file. Counts, repository pins and positions are printed. The drawn
missing mentions, with their written text, go to draw.tsv in the work directory for hand labelling.
"""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import posixpath
import re
import shutil
import subprocess
import tempfile
from urllib.parse import unquote

HERE = Path(__file__).resolve().parent
TOOLS = None
DRAW = 2
NAMES = re.compile(r"(.*/)?(AGENTS|CLAUDE|GEMINI)\.md|\.github/copilot-instructions\.md|(.*/)?\.cursor/rules/[^/]+\.mdc")


def run(*args, **kw):
    return subprocess.run(args, check=True, capture_output=True, **kw).stdout


def setup(tools):
    tools.mkdir(parents=True, exist_ok=True)
    assert not any(tools.iterdir()), "the tools directory must be empty"
    run("npm", "install", "--ignore-scripts", "--prefix", str(tools), "commonmark@0.31.2")


def commonmark(text):
    env = dict(os.environ, NODE_PATH=str(TOOLS / "node_modules"))
    return json.loads(run("node", str(HERE / "native.js"), input=json.dumps({"text": text}).encode(), env=env))


class Tree:
    """What `git ls-tree -r -t` lists. Links and submodules are entries whose contents are not listed."""

    def __init__(self, git, commit):
        self.entries, self.dirs, self.files, self.unread, self.bases = [], {"."}, set(), set(), set()
        for row in run(*git, "ls-tree", "-r", "-t", "-z", commit).split(b"\0"):
            if not row:
                continue
            meta, name = row.split(b"\t", 1)
            mode, what, blob = (x.decode() for x in meta.split())
            name = name.decode("utf-8", "surrogateescape")
            self.entries.append((mode, what, blob, name))
            self.bases.add(posixpath.basename(name))
            if what == "tree":
                self.dirs.add(name)
            elif what == "commit":
                self.dirs.add(name)
                self.unread.add(name)
            elif mode == "120000":
                self.unread.add(name)
            else:
                self.files.add(name)

    def under_unread(self, name):
        parts = name.split("/")
        return ".git" in parts or any("/".join(parts[:i]) in self.unread for i in range(1, len(parts) + 1))


def judge(tree, folder, form, written):
    """(status, from, path) for one native find, or None when it does not name a path."""
    target = written
    if form == "link":
        target = unquote(target.split("#")[0].split("?")[0])
    elif re.search(r"\s", re.sub(r"(:\d+(-\d+)?(:\d+)?|#.*)$", "", target)) or form == "code" and target.startswith("@"):
        return None
    target = re.sub(r"(:\d+(-\d+)?(:\d+)?|#.*)$", "", target)
    if not target or re.match(r"[A-Za-z][A-Za-z0-9+.-]+:", target) or target.startswith("//"):
        return None
    slash = "/" in target
    if form == "code" and not slash and target not in tree.bases:
        return None
    absolute = target.startswith(("/", "~")) or bool(re.match(r"[A-Za-z]:/", target))
    inside, rooted, held = False, False, False
    for source, base in (("file", folder), ("root", "")):
        if absolute:
            break
        name = posixpath.normpath(posixpath.join(base, target))
        if name == ".." or name.startswith("../"):
            continue
        inside = True
        if name in tree.dirs or name in tree.files and not target.endswith("/"):
            return "present", source, name
        if tree.under_unread(name):
            return "unknown", "", "skipped-path"
        rooted = rooted or slash and posixpath.normpath(posixpath.join(base, target.split("/")[0])) in tree.dirs
        held = held or (posixpath.dirname(name) or ".") in tree.dirs
    pattern = any(c in target for c in "*?[{<$") or "..." in target
    if re.match(r"[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|org|net|io|dev|in)(/|$)", target):
        return None
    extension = bool(re.search(r"\.[a-z][a-z0-9]{0,7}$", target))
    dotted = target.startswith(("./", "../"))
    if form == "code" and slash and not (absolute or dotted or target.endswith("/") or pattern or rooted or extension):
        return None
    if form == "code" and not absolute and not pattern and any(c in target for c in "()=,;|&\"'\\:"):
        return None
    text_file = bool(re.search(r"\.(md|mdc|mdx|txt|json|ya?ml|toml)$", target))
    if form == "import" and not (absolute or dotted or extension and (slash or text_file)):
        return None
    if absolute or not inside:
        return "outside", "", ""
    if pattern:
        return "pattern", "", ""
    if form == "code" and not slash:
        return "unknown", "", "name-elsewhere"
    if form == "code" and not target.endswith("/") and not extension:
        return "unknown", "", "no-extension"
    if form == "code" and not held:
        return "unknown", "", "folder-not-found"
    return "missing", "", ""


def native(tree, path, text):
    folder = posixpath.dirname(path)
    out = []
    for line, form, written in commonmark(text.removeprefix("\ufeff")):
        verdict = judge(tree, folder, form, written)
        if verdict:
            out.append((line, form, *verdict, written))
    return out


def fetch(repo, commit, work):
    clone, root = work / "git" / repo.replace("/", "__"), work / "tree" / repo.replace("/", "__")
    clone.mkdir(parents=True)
    root.mkdir(parents=True)
    git = ("git", "-C", str(clone), "-c", "core.hooksPath=/dev/null")
    run(*git, "init", "-q")
    run(*git, "remote", "add", "origin", f"https://github.com/{repo}")
    run(*git, "fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", commit)
    tree = Tree(git, commit)
    texts, links = {}, []
    for mode, what, blob, name in tree.entries:
        assert ".." not in name.split("/") and ".git" not in name.split("/"), name
        target = root / name
        if what in ("tree", "commit"):
            target.mkdir(parents=True, exist_ok=True)
        elif mode == "120000":
            links.append((target, run(*git, "cat-file", "blob", blob), name))
        else:
            data = run(*git, "cat-file", "blob", blob) if NAMES.fullmatch(name) else b""
            target.write_bytes(data)
            if NAMES.fullmatch(name):
                texts[name] = data.decode("utf-8", "replace")
    # Links come last, so no file is written through one. A link that leaves the tree stays unread.
    for target, to, name in links:
        os.symlink(to, target)
        if NAMES.fullmatch(name) and target.resolve().is_relative_to(root.resolve()) and target.is_file():
            texts[name] = target.read_bytes().decode("utf-8", "replace")
    return tree, root, texts


def grade(binary, work):
    work.mkdir(parents=True, exist_ok=True)
    assert not any(work.iterdir()), "the work directory must be empty"
    total, failures, repos, missing = Counter(), 0, 0, []
    digest = hashlib.sha256()
    pins = json.loads((HERE / "pins.json").read_bytes())
    with ThreadPoolExecutor(8) as pool:
        fetched = list(pool.map(lambda pin: fetch(*pin, work), pins))
    for (repo, _), (tree, root, texts) in zip(pins, fetched):
        args = (str(binary), "agent-config", "-root", str(root))
        out = subprocess.run(args, capture_output=True).stdout
        assert subprocess.run(args, capture_output=True).stdout == out, "rerun differs"
        digest.update(out)
        mine = {f["path"]: f for f in json.loads(out)["instruction_files"]}
        repos += bool(texts)
        for path in sorted(mine.keys() | texts.keys()):
            file = mine.get(path, {"status": "absent"})
            if file["status"] == "unknown" and path not in texts:
                total["files_unknown"] += 1
                continue
            if file["status"] != "read" or path not in texts:
                failures += 1
                print("FAIL file", repo, path, file["status"], file.get("reason", ""))
                continue
            total["files_read"] += 1
            theirs = native(tree, path, texts[path])
            have = Counter((m["form"], m["status"], m.get("from", ""), m.get("path", m.get("reason", ""))) for m in file["mentions"])
            want = Counter(t[1:5] for t in theirs)
            for sign, rows in (("ours only", have - want), ("native only", want - have)):
                for row in sorted(rows.elements()):
                    failures += 1
                    print("FAIL", sign, repo, path, row,
                          [m["line"] for m in file["mentions"] if (m["form"], m["status"]) == row[:2]][:8])
            lines = Counter((m["line"], m["form"], m["status"]) for m in file["mentions"])
            total["line_differs"] += sum((lines - Counter((t[0], t[1], t[2]) for t in theirs)).values())
            total["mentions"] += len(file["mentions"])
            for m in file["mentions"]:
                total[m["form"]] += 1
                total[m["status"]] += 1
            for i, t in enumerate(theirs):
                if t[2] == "missing":
                    key = f"{repo}\t{path}\t{i}"
                    order = hashlib.sha256(f"{DRAW}\t{key}".encode()).hexdigest()
                    missing.append((order, repo, path, t[0], t[1], t[5]))
    labelled = {tuple(x) for x in json.loads((HERE / "first-draw.json").read_bytes())}
    drawn = sorted(m for m in missing if (m[1], m[2], m[3]) not in labelled)[:100]
    (work / "draw.tsv").write_text("".join("\t".join(map(str, d[1:])) + "\n" for d in drawn))
    print("repositories", repos)
    for name, n in sorted(total.items()):
        print(name, n)
    print("drawn", len(drawn), "of", len(missing))
    print("failures", failures)
    print("output_sha256", digest.hexdigest())


def record(root):
    with tempfile.TemporaryDirectory() as tmp:
        copy = Path(tmp) / "tree"
        shutil.copytree(root, copy, symlinks=True)
        git = ("git", "-C", str(copy), "-c", "core.hooksPath=/dev/null", "-c", "core.excludesFile=/dev/null")
        run(*git, "init", "-q")
        run(*git, "add", "-A")
        tree = Tree(git, run(*git, "write-tree").decode().strip())
        lines = []
        for _, _, _, path in tree.entries:
            if not NAMES.fullmatch(path):
                continue
            lines.append(f"{path} read")
            for line, form, status, source, found, _ in native(tree, path, (copy / path).read_text()):
                lines.append(f"{path}:{line} {form} {status} {source} {found}".strip())
    body = ",\n".join("    " + json.dumps(s) for s in sorted(lines))
    (root.parent / "instructions-native.json").write_text(
        f'{{\n  "Parsers": "commonmark.js 0.31.2, git ls-tree",\n  "Entries": [\n{body}\n  ]\n}}\n')
    print(len(lines), "lines")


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
