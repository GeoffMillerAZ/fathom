#!/usr/bin/env python3
"""Measure the LP2-62a bar: python3 -I measure.py FATHOM_LANG_BINARY EMPTY_FOLDER

Fetches each repository of corpus.tsv at its commit into the folder, unpacks a
git archive of it without export-ignore twice and compares dossier with git
ls-tree at one worker on one copy and four workers on the other.
Prints one line per repository and a total. Needs git, tar and the network.
"""
import json, os, pathlib, subprocess, sys

binary = str(pathlib.Path(sys.argv[1]).resolve())
work = pathlib.Path(sys.argv[2]).resolve()
corpus = (pathlib.Path(__file__).resolve().parent / "corpus.tsv").read_text().split("\n")


def git(repo, *args):
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True).stdout


def lang(workers, *args):
    env = dict(os.environ, GOMAXPROCS=str(workers))
    return subprocess.run([binary, *args], capture_output=True, env=env).stdout


def report_bytes(document, index):
    """The bytes of section index's report: its line starts the section, the report ends it."""
    start = 0
    for _ in range(index + 1):
        start = document.index(b'\n{"name":', start) + 1
    start = document.index(b',"report":', start) + len(b',"report":')
    end = document.find(b'},\n{"name":', start)
    return document[start:end if end >= 0 else document.rindex(b"}\n]}")]


totals = dict(repositories=0, files=0, skipped=0, failures=0)
for line in filter(None, corpus):
    name, commit = line.split("\t")
    base = work / name.replace("/", "_")
    repo, tree, other = base / "git", base / "tree", base / "elsewhere" / "copy"
    repo.mkdir(parents=True)
    tree.mkdir()
    other.mkdir(parents=True)
    git(repo, "init", "-q")
    git(repo, "fetch", "-q", "--depth", "1", "https://github.com/" + name, commit)
    (repo / ".git/info/attributes").write_text("* -export-ignore -export-subst -text -eol -ident -filter\n")
    tracked = sorted(p.decode() for p in git(repo, "ls-tree", "-r", "-z", "--name-only", commit).split(b"\0") if p)
    git(repo, "archive", "--format=tar", "-o", str(base / "tree.tar"), commit)
    subprocess.run(["tar", "-xf", str(base / "tree.tar"), "-C", str(tree)], check=True)
    subprocess.run(["tar", "-xf", str(base / "tree.tar"), "-C", str(other)], check=True)

    one = lang(1, "dossier", "-root", str(tree))
    four = lang(4, "dossier", "-root", str(other))
    failures = [] if one == four else ["copies-differ"]
    doc = json.loads(one)
    regular = [p for p in tracked if (tree / p).is_file() and not (tree / p).is_symlink()]
    skipped = set()
    for index, section in enumerate(doc["sections"]):
        counted = section["read"] + section["not_applicable"] + [s["path"] for s in section["skipped"]]
        # A withheld path is counted with an empty name.
        named = [p for p in counted if p]
        if len(counted) != len(tracked) or len(set(named)) != len(named) or not set(named) <= set(tracked):
            failures.append(section["name"] + "-count")
        skipped |= {s["path"] for s in section["skipped"]}
        if section.get("unknown"):
            failures.append(section["name"] + "-unknown:" + section["unknown"])
            continue
        args = [section["name"], "-root", str(tree)]
        if section["name"] == "check":
            args += ["--", *regular]
        if report_bytes(one, index) + b"\n" != lang(4, *args):
            failures.append(section["name"] + "-bytes")

    removed = tree / regular[0]
    removed.unlink()
    less = json.loads(lang(4, "dossier", "-root", str(tree)))
    digest = lambda d: d["provenance"]["trees"][0].get("tree_digest")
    if digest(doc) is None:
        failures.append("tree-digest-unknown")
    elif digest(less) == digest(doc):
        failures.append("digest-unchanged")
    if less["sections"] == doc["sections"]:
        failures.append("sections-unchanged")

    totals["repositories"] += 1
    totals["files"] += len(tracked)
    totals["skipped"] += len(skipped)
    totals["failures"] += bool(failures)
    print(name, commit, "files=%d skipped=%d" % (len(tracked), len(skipped)), " ".join(failures) or "ok", flush=True)
print(" ".join("%s=%d" % item for item in totals.items()))
