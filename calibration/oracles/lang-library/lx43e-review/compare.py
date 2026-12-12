#!/usr/bin/env python3
"""LX-43e N43e-B2 instrument: E3 equals its source, outside the product.

For every pair it runs the delivered `fathom-lang review OLD NEW`, then runs the delivered `fathom-lang check` on
each side of every changed and added regular file it finds by comparing the two trees itself, applies N43e-D4 and
N43e-D5 to those observations, and compares the list with the review's `syntax` section. From the review's own
output it takes only which sides the review read: a side the review skipped (a file, byte or time limit, or any
other skip), a path the tree delta left residual, and an added file on an old tree the delta did not read whole
are left out of both lists and counted by reason.

It also reads, from the same runs, N43e-B1 (no member of count.py's sealed member list is listed) and N43e-B3 (the
share of corpus pairs with a rejected mutant that E3 lists, and whether the native tool rejects the old side of
each listed pool file).

Populations: every pair of the LX-43a pool (pool.tsv, materialized with git read-tree and checkout-index), and every
LX-3 corpus pair of N43e-B1 and N43e-B3: an original the native tool accepts as OLD and each of its mutants as NEW,
for Go, Python and JavaScript, regenerated at the pins by the replay's code, every identity and digest checked
against the receipt. Python is not admitted (F213-R3): its pairs stay in the populations and E3 lists none.

Usage: compare.py --repo WT --pins PINS --receipt CASES --pool POOL.tsv --repos BARE_DIR --fathom-lang BIN
                  --python PY313 --node NODE --goparse GOPARSE --scratch DIR --out RESULTS.jsonl
                  [--only pool|corpus] [--workers N]
"""
import argparse
import collections
from concurrent.futures import ThreadPoolExecutor
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ADMITTED = ("go", "javascript")  # F213-R3: Python is not admitted
CORPUS = ("go", "javascript", "python")  # Python pairs stay in the B2 and B3 populations (F213-R6 b)
# A side the review left unread: a file, byte, memory or time limit, or a read that did not finish.
UNREAD = {"oversize", "read-deadline", "busy", "time-limit", "memory-limit", "byte-limit", "file-limit",
          "file-byte-limit", "canceled", "unreadable", "read-killed"}


def load(path, name):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


count = load(HERE / "count.py", "lx43e_count")


def decided(obs):
    """N43e-D4 as amended by F213-R5: a Go side that counts an error is decided though it reads incomplete."""
    if obs is None or obs.get("error") or obs["dialect"] not in ADMITTED or obs["check_state"] != "proven" \
            or not obs["checked"]:
        return False
    return not obs["incomplete"] or (obs["dialect"] == "go" and obs["syntax_error_count"] > 0)


def walk(root):
    """Regular files and symlinks of a tree, by slash path: (kind, bytes). The root .git is not tree content."""
    out = {}
    root = Path(root)
    for dirpath, dirnames, filenames in os.walk(root):
        rel = Path(dirpath).relative_to(root)
        if rel == Path("."):
            dirnames[:] = [d for d in dirnames if d != ".git"]
        for name in filenames + [d for d in dirnames if (Path(dirpath) / d).is_symlink()]:
            p = Path(dirpath) / name
            key = (rel / name).as_posix()
            if p.is_symlink():
                out[key] = ("symlink", os.readlink(p).encode())
            elif p.is_file():
                out[key] = ("file", p.read_bytes(), os.access(p, os.X_OK))
    return out


def run_review(bin_, old, new):
    res = subprocess.run([bin_, "review", str(old), str(new)], capture_output=True, timeout=600)
    if res.returncode not in (0, 1):
        raise RuntimeError(f"review exit {res.returncode}: {res.stderr[-400:]!r}")
    return json.loads(res.stdout)


def check_side(bin_, root, paths):
    if not paths:
        return {}
    return count.run_check(bin_, root, sorted(paths))


def unread_sides(doc):
    """What the review's own output says about the sides it read. unread: (path, side) -> reason for a side left
    unread under a limit or a read that did not finish, and the paths the delta left residual (with what lies under
    them). failed: the sides whose second reading failed or was abandoned (header failures, source syntax), which
    are undecided whatever their count (F213-R5 b). old_hidden: the old tree was not read whole, by the rule a move
    applies on the old root: a tree skip other than the root .git, or a residual other than an oversize file."""
    unread, prefixes = {}, []
    entries = set(doc["files"]["changed"]) | set(doc["files"]["removed"]) | set(doc["files"]["added"]) | \
        {m["from"] for m in doc["files"]["moved"]} | {m["to"] for m in doc["files"]["moved"]}
    old_hidden = False
    for s in doc["header"]["skipped"]:
        if s["reason"] in UNREAD:
            unread[(s["path"], s["side"])] = s["reason"]
        if s["path"] not in entries:  # a tree skip or root residual, not a read skip of a listed path
            prefixes.append((s["path"], s["side"], "tree:" + s["reason"]))
            if s["side"] == "old" and s["path"] != ".git" and s["reason"] != "oversize":
                old_hidden = True
    for r in doc["files"]["residuals"]:
        for side in (("old", "new") if r["side"] == "both" else (r["side"],)):
            prefixes.append((r["path"], side, "residual:" + r["reason"]))
            if side == "old" and r["reason"] != "oversize":
                old_hidden = True
    failed = {(f["path"], f["side"]) for f in doc["header"]["failures"] if f["source"] == "syntax"}

    def why(path, side):
        if (path, side) in unread:
            return unread[(path, side)]
        for p, s, reason in prefixes:
            if s == side and p not in (".", "") and (path == p or path.startswith(p + "/")):
                return reason
        return None
    return why, failed, old_hidden


def instrument_pair(bin_, old, new, doc):
    """N43e-D4 and D5 applied to the check binary's observations of each side, the review's unread sides left out.
    Returns (list, left_out, observed) where observed holds every checked file's sides for the B2 minimum."""
    a, b = walk(old), walk(new)
    changed = sorted(p for p in a.keys() & b.keys() if a[p][0] == "file" and b[p][0] == "file" and a[p][1] != b[p][1])
    added = sorted(p for p in b.keys() - a.keys() if b[p][0] == "file")
    old_obs = check_side(bin_, old, changed)
    new_obs = check_side(bin_, new, changed + added)
    old_content = {hashlib.sha256(v[1]).hexdigest() for v in a.values()}
    unread, failed, old_hidden = unread_sides(doc)
    if doc["header"]["refused"]["old"] or doc["header"]["refused"]["new"]:
        return [], [("refused", p, False) for p in changed + added], []
    listed, left, observed = [], [], []
    for p in changed:
        o, n = old_obs[p], new_obs[p]
        observed.append(dict(path=p, case="changed", old=o, new=n))
        why = unread(p, "old") or unread(p, "new")
        would = decided(o) and (p, "old") not in failed and decided(n) and (p, "new") not in failed and o["dialect"] == n["dialect"] and o["syntax_error_count"] == 0 \
            and n["syntax_error_count"] > 0
        if why:
            left.append((why, p, would))
            continue
        if would:
            listed.append(dict(path=p, dialect=n["dialect"], case="changed", syntax_error_count=n["syntax_error_count"]))
    for p in added:
        n = new_obs[p]
        observed.append(dict(path=p, case="added", old=None, new=n))
        would = decided(n) and (p, "new") not in failed and n["syntax_error_count"] > 0 and \
            hashlib.sha256(b[p][1]).hexdigest() not in old_content
        why = unread(p, "new") or ("old-tree-not-read-whole" if old_hidden else None)
        if why:
            left.append((why, p, would))
            continue
        if would:
            listed.append(dict(path=p, dialect=n["dialect"], case="added", syntax_error_count=n["syntax_error_count"]))
    listed.sort(key=lambda e: e["path"].encode())
    return listed, left, observed


def materialize(bare, sha, dest):
    dest.mkdir(parents=True)
    env = dict(os.environ, GIT_INDEX_FILE=str(dest) + ".index")
    subprocess.run(["git", "--git-dir", str(bare), "read-tree", sha], check=True, env=env, capture_output=True)
    subprocess.run(["git", "--git-dir", str(bare), "--work-tree", str(dest), "checkout-index", "-a", "-f"],
                   check=True, env=env, capture_output=True)
    os.unlink(env["GIT_INDEX_FILE"])


def summarize(listed, left, observed, doc, label):
    review = doc["syntax"]
    pairs_equal = review == listed
    return dict(label=label, review_syntax=review, instrument_syntax=listed, equal=pairs_equal,
                left_out=[dict(reason=r, path=p, would_list=w) for r, p, w in left],
                new_syntax_error=doc["properties"]["new_syntax_error"],
                syntax_failures=[f for f in doc["header"]["failures"] if f["source"] == "syntax"],
                error_files={d: sum(1 for o in observed if any(
                    s is not None and decided(s) and s["dialect"] == d and s["syntax_error_count"] > 0
                    for s in (o["old"], o["new"]))) for d in ADMITTED},
                decided_sides={d: sum(1 for o in observed for s in (o["old"], o["new"])
                                      if s is not None and decided(s) and s["dialect"] == d) for d in ADMITTED},
                limits_hit=doc["header"]["limits_hit"])


def pool_pairs(a, out):
    rows = [l.split("\t") for l in Path(a.pool).read_text().splitlines() if l and not l.startswith("#")]
    scratch = Path(a.scratch) / "pool"

    def one(item):
        n, (repo, _url, _pin, old, new) = item
        bare = Path(a.repos) / f"{repo}.git"
        d = scratch / f"p{n:03d}"
        shutil.rmtree(d, ignore_errors=True)
        materialize(bare, old, d / "old")
        materialize(bare, new, d / "new")
        doc = run_review(a.fathom_lang, d / "old", d / "new")
        listed, left, observed = instrument_pair(a.fathom_lang, d / "old", d / "new", doc)
        rec = summarize(listed, left, observed, doc, f"pool\t{n}\t{repo}\t{old}\t{new}")
        # B3: for every listed pool file, whether the native tool rejects its old side (changed files only).
        rec["listed_old_native"] = {}
        # R6 c: every listed Go file's new side graded by go/parser.
        rec["listed_go_new_native"] = {e["path"]: {0: True, 2: False}.get(subprocess.run(
            [a.goparse], input=(d / "new" / e["path"]).read_bytes(), capture_output=True).returncode)
            for e in doc["syntax"] if e["dialect"] == "go"}
        for e in doc["syntax"]:
            if e["case"] == "changed" and e["dialect"] == "go":
                res = subprocess.run([a.goparse], input=(d / "old" / e["path"]).read_bytes(), capture_output=True)
                rec["listed_old_native"][e["path"]] = {0: True, 2: False}.get(res.returncode)
            elif e["case"] == "changed" and e["dialect"] in ("python", "javascript"):
                src = (d / "old" / e["path"]).read_bytes()
                mode = None
                if e["dialect"] == "javascript":
                    mode = a.replay.javascript_mode(e["path"], lambda name: a.replay.pinned_file(bare, old, name))
                item = dict(dialect=e["dialect"], content=src, mode=mode, name=PurePosixPath(e["path"]).name)
                a.native_lock_grade([item])
                rec["listed_old_native"][e["path"]] = item["native"]
        shutil.rmtree(d)
        return rec

    with ThreadPoolExecutor(max_workers=a.workers) as pool:
        for rec in pool.map(one, enumerate(rows)):
            out.write(json.dumps(rec, sort_keys=True) + "\n")
            out.flush()


def corpus_pairs(a, out):
    """Every corpus pair of B1, B3 and F213-R6 c: an accepted original as OLD and each mutant, graded by the native
    tool (go/parser through goparse for Go), as NEW."""
    replay = a.replay
    cases = json.loads(Path(a.receipt).read_text())
    want = [(replay.frozen_key(c), c["sha256"], c) for c in cases if "unavailable" not in c and c["dialect"] in CORPUS]
    got = []
    sparse = Path(a.scratch) / "sparse"
    sparse.mkdir(parents=True, exist_ok=True)
    for dialect in [d for d in replay.DIALECTS if d in CORPUS]:
        for origin, authored, path, siblings, source, clone in replay.entries(
                Path(a.repo), Path(a.pins), dialect, replay.PINNED_SAMPLE, sparse):
            mode = None
            if dialect == "javascript":
                def package_bytes(name, clone=clone, origin=origin):
                    if clone is not None:
                        return replay.pinned_file(clone, origin, name)
                    p = Path(a.repo) / name
                    return p.read_bytes() if p.is_file() else None
                mode = replay.javascript_mode(authored, package_bytes)
            for mutation, content, applies in replay.variants(source, f"{dialect}/{origin}/{authored}", 2):
                if not applies:
                    continue
                ident = (dialect, origin, authored, path, mutation)
                i = len(got)
                if i >= len(want) or want[i][0] != ident or want[i][1] != hashlib.sha256(content).hexdigest():
                    raise SystemExit(f"case {i} {ident}: not the receipt's identity and digest")
                got.append(dict(dialect=dialect, ident=ident, path=path, content=content, mode=mode,
                                name=PurePosixPath(path).name, receipt_native=want[i][2]["door"].get("native")))
    if len(got) != len(want):
        raise SystemExit(f"{len(got)} cases regenerated, the receipt holds {len(want)}")
    a.native.grade([g for g in got if g["dialect"] != "go"])
    # Go's native tool is go/parser of the pinned toolchain: goparse (built with it) exits 0 to accept, 2 to reject.
    for g in got:
        if g["dialect"] == "go":
            res = subprocess.run([a.goparse], input=g["content"], capture_output=True)
            g["native"] = {0: True, 2: False}.get(res.returncode)
    a.native_disagreements = [list(g["ident"]) for g in got if g["native"] != g["receipt_native"]]
    out.write(json.dumps(dict(label="corpus-native", disagreements_with_receipt=a.native_disagreements,
                              cases=len(got))) + "\n")
    originals = {g["ident"][:4]: g for g in got if g["ident"][4] == "original"}
    scratch = Path(a.scratch) / "corpus"
    shutil.rmtree(scratch, ignore_errors=True)
    jobs = [(i, originals[g["ident"][:4]], g) for i, g in enumerate(got)
            if g["ident"][4] != "original" and originals[g["ident"][:4]]["native"] is True and g["native"] is not None]

    def one(job):
        i, o, g = job
        d = scratch / f"c{i:05d}"
        for side, item in (("old", o), ("new", g)):
            f = d / side / item["path"]
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_bytes(item["content"])
        doc = run_review(a.fathom_lang, d / "old", d / "new")
        listed, left, observed = instrument_pair(a.fathom_lang, d / "old", d / "new", doc)
        rec = summarize(listed, left, observed, doc, "corpus\t" + "\t".join(g["ident"]))
        rec["native_new"] = g["native"]
        shutil.rmtree(d)
        return rec

    with ThreadPoolExecutor(max_workers=a.workers) as pool:
        for rec in pool.map(one, jobs):
            out.write(json.dumps(rec, sort_keys=True) + "\n")
            out.flush()


def main():
    p = argparse.ArgumentParser()
    for f in ("repo", "pins", "receipt", "pool", "repos", "fathom-lang", "python", "node", "goparse", "scratch", "out"):
        p.add_argument("--" + f, required=True)
    p.add_argument("--only", choices=("pool", "corpus"))
    p.add_argument("--workers", type=int, default=2)
    a = p.parse_args()
    here = Path(a.repo) / "calibration/oracles/lang-library/lx3-check"
    a.replay = count.load(here / "replay.py", "lx3_replay")
    Path(a.scratch).mkdir(parents=True, exist_ok=True)
    a.native = count.Native(a.replay, a.python, a.node, Path(a.scratch) / "native", here)
    import threading
    lock = threading.Lock()

    def native_lock_grade(items):
        with lock:
            a.native.grade(items)
    a.native_lock_grade = native_lock_grade
    with open(a.out, "a") as out:
        if a.only in (None, "pool"):
            pool_pairs(a, out)
        if a.only in (None, "corpus"):
            corpus_pairs(a, out)


if __name__ == "__main__":
    main()
