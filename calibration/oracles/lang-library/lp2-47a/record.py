#!/usr/bin/env python3
"""LP2-47a: compare `fathom-lang links -family markdown` with lychee --offline.

usage: python3 -I record.py LYCHEE FATHOM_LANG NAME=DIR@SHA... > record.json

lychee reads image destinations and the row does not, so it runs over a copy of
the tree with images removed. It runs from an empty folder, so no config of the
subject applies. Pairs are (file, repository path), a file's links to itself
left out. Bench only.
"""
import collections, json, os, re, shutil, subprocess, sys, tempfile
from urllib.parse import unquote, urlsplit

IMAGE = re.compile(r"!\[(?:[^\[\]]|\[[^\[\]]*\])*\](?:\([^()]*(?:\([^()]*\)[^()]*)*\)|\[[^\[\]]*\])|<img\b[^>]*>", re.I)


def markdown_files(root):
    out = []
    for d, dirs, files in os.walk(root):
        dirs[:] = sorted(x for x in dirs if x not in (".git", "node_modules"))
        for f in files:
            p = os.path.join(d, f)
            if f.lower().endswith((".md", ".mdx")) and not os.path.islink(p):
                out.append(os.path.relpath(p, root))
    return sorted(out)


def lychee(binary, root, tmp):
    copy, empty = os.path.join(tmp, "tree"), os.path.join(tmp, "empty")
    shutil.copytree(root, copy, symlinks=True, ignore=shutil.ignore_patterns(".git"))
    os.mkdir(empty)
    files = markdown_files(copy)
    for name in files:
        p = os.path.join(copy, name)
        with open(p, encoding="utf-8", errors="surrogateescape", newline="") as f:
            text = f.read()
        with open(p, "w", encoding="utf-8", errors="surrogateescape", newline="") as f:
            f.write(IMAGE.sub(lambda m: "\n" * m.group().count("\n"), text))
    listing = os.path.join(tmp, "list")
    with open(listing, "w") as f:
        f.write("".join(os.path.join(copy, n) + "\n" for n in files))
    run = subprocess.run([binary, "--offline", "--no-progress", "-v", "--format", "json",
                          "--root-dir", copy, "--files-from", listing], cwd=empty, capture_output=True, text=True)
    if run.returncode not in (0, 2):
        sys.exit("lychee failed: " + run.stderr[-500:])
    report = json.loads(run.stdout)
    pairs = {}
    for key, broken in (("success_map", False), ("error_map", True)):
        for source, entries in report.get(key, {}).items():
            source = os.path.relpath(os.path.join(empty, source), copy)
            for e in entries:
                url = urlsplit(e["url"])
                if url.scheme != "file":
                    continue
                path = unquote(url.path)
                target = os.path.relpath(path, copy)
                if target == source:
                    continue
                kind = "broken" if broken else "directory" if os.path.isdir(path) else "file"
                if pairs.get((source, target)) != "broken":
                    pairs[(source, target)] = kind
    return pairs


def fathom(binary, root):
    run = subprocess.run([binary, "links", "-root", root, "-family", "markdown"], capture_output=True, text=True)
    if not run.stdout:
        sys.exit("fathom-lang failed: " + run.stderr[-500:])
    report = json.loads(run.stdout)
    linked = set()
    for link in report["links"]:
        if link["status"] == "linked" and link["to"]["path"] != link["from"]["path"]:
            linked.add((link["from"]["path"], link["to"]["path"]))
    skipped = [s for s in report["skipped"] if s["path"].lower().endswith((".md", ".mdx"))]
    return linked, len(skipped)


def summary(name, sha, skipped, native, linked):
    """What the proof reads: agreeing pairs as counts, the rest by name."""
    counts = collections.Counter({"linked_markdown": 0, "linked_other": 0, "broken": 0, "directory": 0})
    differ = []
    for pair in sorted(set(native) | linked):
        kind = native.get(pair, "absent")
        if (kind == "file") != (pair in linked):
            differ.append([*pair, kind, pair in linked])
        elif kind == "file":
            counts["linked_markdown" if pair[1].lower().endswith((".md", ".mdx")) else "linked_other"] += 1
        else:
            counts[kind] += 1
    return {"subject": name, "sha": sha, "markdown_files_skipped": skipped, **counts, "differ": differ}


def render(subjects):
    return "[\n" + ",\n".join(json.dumps(s) for s in subjects) + "\n]\n"


def main(lychee_bin, fathom_bin, *subjects):
    out = []
    for subject in subjects:
        name, rest = subject.split("=", 1)
        root, sha = rest.rsplit("@", 1)
        root = os.path.realpath(root)
        with tempfile.TemporaryDirectory() as tmp:
            native = lychee(os.path.abspath(lychee_bin), root, os.path.realpath(tmp))
        linked, skipped = fathom(os.path.abspath(fathom_bin), root)
        out.append(summary(name, sha, skipped, native, linked))
    sys.stdout.write(render(out))


if __name__ == "__main__":
    main(*sys.argv[1:])
