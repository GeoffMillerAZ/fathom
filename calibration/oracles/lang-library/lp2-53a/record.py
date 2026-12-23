#!/usr/bin/env python3
"""Compare `fathom-lang review -base -diff` with `git apply` on recorded commits.

--checkouts holds one full Git clone per subject in subjects.json, named for the
subject. The script checks out and cleans them, so give it clones of its own.
record.json holds counts only.
"""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
import tempfile

ENV = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
PER_SUBJECT, PER_KIND, CHANGED_PER_SUBJECT = 110, 15, 40
KINDS = ("added", "deleted", "renamed", "no_final_newline")


def git(root, *args, check=True):
    return subprocess.run(["git", "-C", str(root), "-c", "core.autocrlf=false", *args],
                          check=check, capture_output=True, env=ENV)


def tree_digest(root):
    """lang.DigestTree, written again from its documented framing."""
    entries = []
    for directory, dirs, files in os.walk(root):
        if Path(directory) == root and ".git" in dirs:
            dirs.remove(".git")
        for name in files + [d for d in dirs if os.path.islink(os.path.join(directory, d))]:
            path = os.path.join(directory, name)
            info = os.lstat(path)
            if stat.S_ISLNK(info.st_mode):
                mode, data = "symlink", os.fsencode(os.readlink(path))
            else:
                mode = "executable" if info.st_mode & 0o100 else "regular"
                data = Path(path).read_bytes()
            entries.append((os.fsencode(os.path.relpath(path, root)), mode.encode(), hashlib.sha256(data).digest()))
    out = hashlib.sha256(b"fathom-lang tree digest v1\n")
    for entry in sorted(entries):
        for field in entry:
            out.update(len(field).to_bytes(8, "big") + field)
    return "sha256:" + out.hexdigest()


def review(binary, root, patch):
    proc = subprocess.run([binary, "review", "-base", str(root), "-diff", str(patch)], capture_output=True)
    if not proc.stdout:
        raise RuntimeError(f"review exit {proc.returncode}: {proc.stderr.decode()}")
    doc = json.loads(proc.stdout)
    refused = doc["header"]["refused"]["new"]
    trees = {t["name"]: t for t in doc["provenance"]["trees"]}
    return refused.removeprefix("patch-"), trees["new"].get("tree_digest")


def kinds(diff):
    marks = {"added": b"\nnew file mode ", "deleted": b"\ndeleted file mode ", "renamed": b"\nrename from ",
             "no_final_newline": b"\n\\ No newline at end of file"}
    return [kind for kind, mark in marks.items() if mark in b"\n" + diff]


def change_context(diff):
    """Change the first context line of the first hunk that has one."""
    lines = diff.split(b"\n")
    in_hunk = False
    for i, line in enumerate(lines):
        if line.startswith(b"diff --git "):
            in_hunk = False
        elif line.startswith(b"@@ "):
            in_hunk = True
        elif in_hunk and line.startswith(b" "):
            lines[i] = line + b"~changed"
            return b"\n".join(lines)
    return None


def reset(root, revision):
    git(root, "checkout", "-q", "-f", "--detach", revision)
    git(root, "clean", "-q", "-f", "-d", "-x")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fathom-lang", required=True)
    parser.add_argument("--checkouts", required=True, type=Path)
    args = parser.parse_args()
    here = Path(__file__).parent
    total, refused, subjects = Counter(), Counter(), []
    scratch = tempfile.TemporaryDirectory()
    patch = Path(scratch.name) / "patch.diff"
    for subject in json.loads((here / "subjects.json").read_bytes()):
        root = (args.checkouts / subject["subject"]).resolve()
        (root / ".git/info").mkdir(exist_ok=True)
        (root / ".git/info/attributes").write_text("* -text -eol -filter -ident -working-tree-encoding\n")
        count, seen, changed = 0, Counter(), 0
        log = git(root, "log", "--no-merges", "--min-parents=1", "--format=%H %P", subject["revision"])
        for line in log.stdout.decode().splitlines():
            if count >= PER_SUBJECT and all(seen[k] >= PER_KIND for k in KINDS):
                break
            commit, parent = line.split()
            diff = git(root, "diff", "-M", "--binary", "--full-index", "--no-ext-diff", "--no-textconv",
                       "--no-color", "--src-prefix=a/", "--dst-prefix=b/", parent, commit).stdout
            if not diff or len(diff) > 4 << 20:
                continue
            has = kinds(diff)
            if count >= PER_SUBJECT and not any(seen[k] < PER_KIND for k in has):
                continue
            reset(root, parent)
            patch.write_bytes(diff)
            reason, digest = review(args.fathom_lang, root, patch)
            if git(root, "apply", "--whitespace=nowarn", str(patch), check=False).returncode:
                total["git_failed"] += 1
                print("git failed", subject["subject"], commit, reason)
                continue
            count += 1
            seen.update(has)
            if reason:
                refused[reason] += 1
                print("refused", subject["subject"], commit, reason)
            elif digest == tree_digest(root):
                total["agree"] += 1
            else:
                print("differs", subject["subject"], commit)
            wrong = change_context(diff) if changed < CHANGED_PER_SUBJECT and not reason else None
            if wrong:
                reset(root, parent)
                patch.write_bytes(wrong)
                changed += 1
                reason, _ = review(args.fathom_lang, root, patch)
                applied = git(root, "apply", "--whitespace=nowarn", str(patch), check=False).returncode == 0
                total["changed"] += 1
                if reason == "context-mismatch" and not applied:
                    total["both"] += 1
                else:
                    print("changed context", subject["subject"], commit, reason, applied)
        total["patches"] += count
        total.update(seen)
        subjects.append({**subject, "patches": count})
        print(subject["subject"], count, dict(seen), flush=True)
    record = {"git": git(".", "version").stdout.decode().split()[2], "subjects": subjects,
              "patches": total["patches"], "agree": total["agree"], "refused": dict(sorted(refused.items())),
              **{k: total[k] for k in KINDS}, "changed_context": total["changed"],
              "changed_context_both_refused": total["both"], "git_failed": total["git_failed"]}
    (here / "record.json").write_text(json.dumps(record, indent=2) + "\n")
    print(json.dumps(record))


if __name__ == "__main__":
    main()
