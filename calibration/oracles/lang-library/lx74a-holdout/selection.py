"""Freeze the T51 Markdown development population from pinned Git objects."""
import argparse
import base64
from collections import defaultdict
import hashlib
import json
from pathlib import Path
import subprocess

PINS = {
    "book": "4717cec4ba387b4925cff394d71e3d95fb36476b",
    "docusaurus": "f37f9035584917a97a260b91fc2842cba4f8b94f",
}
KIT_BASE = "ef3a5b8b5"
MIRRORS = ("third_party/agentic-kit", "third_party/app-kit")
PIN_PATHS = tuple(f"{mirror}/.vendor-commit" for mirror in MIRRORS)

def git(repo, *args):
    return subprocess.check_output(["git", "-C", repo, *args])

def tree(repo, head, *scope):
    for line in git(repo, "ls-tree", "-r", "-z", head, "--", *scope).split(b"\0"):
        if not line:
            continue
        meta, written = line.split(b"\t", 1)
        mode, kind, oid = meta.split()
        if mode in (b"100644", b"100755") and kind == b"blob" and written.endswith(b".md"):
            yield written.decode(), oid.decode()

class Objects:
    def __init__(self, repo):
        self.proc = subprocess.Popen(["git", "-C", repo, "cat-file", "--batch"],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.proc.stdin.close()
        if self.proc.wait():
            raise RuntimeError("Git cat-file batch failed")

    def read(self, oid):
        self.proc.stdin.write(oid.encode() + b"\n")
        self.proc.stdin.flush()
        found, kind, size = self.proc.stdout.readline().split()
        if found.decode() != oid or kind != b"blob":
            raise ValueError(f"missing registered blob {oid}")
        raw = self.proc.stdout.read(int(size))
        if self.proc.stdout.read(1) != b"\n":
            raise ValueError(f"truncated registered blob {oid}")
        return raw

def mirrors(repo, out_meta):
    revisions = git(repo, "log", "--format=%H", KIT_BASE, "--", *PIN_PATHS).decode().splitlines()
    if len(revisions) != 23:
        raise ValueError(f"expected 23 kit history pin commits, found {len(revisions)}")
    sites = defaultdict(set)
    modified = set()
    changed_revisions = 0
    for commit in revisions:
        parents = git(repo, "rev-list", "--parents", "-1", commit).decode().split()
        if len(parents) < 2:
            raise ValueError(f"pin without parent {commit}")
        previous = parents[1]
        old = dict(tree(repo, previous, *MIRRORS))
        new = dict(tree(repo, commit, *MIRRORS))
        for path in old.keys() & new.keys():
            if old[path] != new[path]:
                modified.update((old[path], new[path]))
                changed_revisions += 1
        for snapshot in (old, new):
            for path, oid in snapshot.items():
                sites[oid].add(path)
    out_meta.update(pin_base=git(repo, "rev-parse", KIT_BASE).decode().strip(),
        kit_pin_commits=revisions, modified_mirror_revisions=changed_revisions)
    return [(sorted(paths)[0], oid, sorted(paths), oid in modified) for oid,paths in sorted(sites.items())]

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("main_repo", type=Path)
    parser.add_argument("corpus", type=Path)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    args.out.mkdir(exist_ok=False)
    meta = {"corpus_pins": PINS}
    cohorts = []
    for label, pin in PINS.items():
        repo = args.corpus / label
        seen = git(repo, "rev-parse", pin).decode().strip()
        if seen != pin:
            raise ValueError(f"cannot verify {label}")
        sites = tree(repo, pin)
        if label == "docusaurus":
            sites = ((path, oid) for path, oid in sites
                if "/" not in path or path.startswith(("docs/", "website/docs/")))
        cohorts.append((label, repo, [(path, oid, [path], False) for path, oid in sites]))
    cohorts.append(("kit", args.main_repo, mirrors(args.main_repo, meta)))
    digest = hashlib.sha256()
    with (args.out / "sources.jsonl").open("wb") as file:
        for label, repo, sites in cohorts:
            with Objects(repo) as objects:
                for path, oid, aliases, modified in sites:
                    row = {"subject":label, "path":path, "blob":oid, "paths":aliases,
                           "modified":modified, "src":base64.b64encode(objects.read(oid)).decode()}
                    record = (json.dumps(row, separators=(",",":")) + "\n").encode()
                    digest.update(record)
                    file.write(record)
    meta["source_sha256"] = digest.hexdigest()
    meta["files"] = {label:len(sites) for label,_,sites in cohorts}
    (args.out / "input.json").write_text(json.dumps(meta,indent=2)+"\n")

if __name__ == "__main__":
    main()
