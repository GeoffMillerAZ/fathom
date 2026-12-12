#!/usr/bin/env python3
"""LX-43e N43e-B1 member count, before any review output exists (F180-R3, F183-R2).

Reads no review output. Uses the native tools of LX-3a (CPython 3.13 ast.parse through the replay's
native-python.py, Node 26.10.0 --check in the authored mode) and the delivered `check` binary.

Usage: count.py --repo WT --pins PINS --receipt CASES --pool POOL.tsv --repos BARE_DIR --check BIN
                --python PY313 --node NODE --scratch DIR --out MEMBERS.jsonl
"""
import argparse
import collections
import hashlib
import importlib.util
import json
import os
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path, PurePosixPath
import shutil
import subprocess
import sys

ADMITTED_COUNTED = ("python", "javascript")


def load(path, name):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def git(repo, *args):
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True).stdout


def decided(obs, dialect_set=("go", "python", "javascript")):
    """N43e-D4 applied to one check row."""
    return (obs is not None and not obs.get("error") and obs["dialect"] in dialect_set and obs["check_state"] == "proven"
            and obs["checked"] and not obs["incomplete"])


def run_check(check, root, paths, batch=200):
    rows = {}
    for i in range(0, len(paths), batch):
        chunk = paths[i:i + batch]
        res = subprocess.run([check, "check", "-root", str(root), *chunk], capture_output=True)
        doc = json.loads(res.stdout)
        if len(doc["files"]) != len(chunk):
            raise SystemExit("check returned another number of rows")
        for p, row in zip(chunk, doc["files"], strict=True):
            if row["path"] != p:
                raise SystemExit(f"check row {row['path']} for {p}")
            rows[p] = row
    return rows


class Native:
    def __init__(self, replay, python, node, scratch, here):
        self.replay, self.python, self.node, self.scratch, self.here = replay, python, node, Path(scratch), here
        self.auto = self.scratch / "javascript-auto"
        self.auto.mkdir(parents=True, exist_ok=True)
        (self.auto / "package.json").write_text("{}\n")

    def python_batch(self, files):
        out = []
        for i in range(0, len(files), 96):
            chunk = [str(f) for f in files[i:i + 96]]
            reply = subprocess.run([self.python, str(self.here / "native-python.py"), "python", *chunk],
                                   check=True, capture_output=True).stdout
            out.extend(self.replay.decode_batch_reply(reply, len(chunk)))
        return out

    def javascript(self, content, mode, name, slot):
        try:
            if mode == "auto":
                d = self.auto / f"s{slot}"
                d.mkdir(exist_ok=True)
                f = d / name
                f.write_bytes(content)
                try:
                    return self.replay.read_acceptance([self.node, "--check", str(f)], dialect="javascript")
                finally:
                    f.unlink()
            return self.replay.read_acceptance([self.node, "--check", f"--input-type={mode}", "-"], content,
                                               dialect="javascript")
        except self.replay.NativeOperationalError:
            return None

    def grade(self, items):
        """items: dicts with dialect, content, name, mode. Sets item['native'] (True, False or None)."""
        py = [it for it in items if it["dialect"] == "python"]
        pdir = self.scratch / "python-native"
        shutil.rmtree(pdir, ignore_errors=True)
        pdir.mkdir(parents=True)
        files = []
        for i, it in enumerate(py):
            f = pdir / f"{i:06d}-{it['name']}"
            f.write_bytes(it["content"])
            files.append(f)
        for it, g in zip(py, self.python_batch(files), strict=True):
            it["native"] = g
        js = [it for it in items if it["dialect"] == "javascript"]
        with ThreadPoolExecutor(max_workers=4) as pool:
            res = list(pool.map(lambda p: self.javascript(p[1]["content"], p[1]["mode"], p[1]["name"], p[0] % 4096),
                                enumerate(js)))
        for it, g in zip(js, res, strict=True):
            it["native"] = g


def corpus(a, replay, native, enrolled):
    """Source (i): LX-3 corpus pairs regenerated at the pins, checked by identity and digest against the receipt."""
    cases = json.loads(Path(a.receipt).read_text())
    want = [(replay.frozen_key(c), c["sha256"], c) for c in cases
            if "unavailable" not in c and c["dialect"] in ADMITTED_COUNTED]
    got = []
    for dialect in ADMITTED_COUNTED:
        for origin, authored, path, siblings, source, clone in replay.entries(
                Path(a.repo), Path(a.pins), dialect, replay.PINNED_SAMPLE, Path(a.scratch) / "sparse"):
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
                if mode is not None and want[i][2].get("javascript_mode") != mode:
                    raise SystemExit(f"case {i}: javascript mode differs from the receipt")
                got.append(dict(dialect=dialect, ident=ident, path=path, content=content, mode=mode,
                                name=PurePosixPath(path).name, receipt_native=want[i][2]["door"].get("native")))
    if len(got) != len(want):
        raise SystemExit(f"{len(got)} cases regenerated, the receipt holds {len(want)}")
    native.grade(got)
    disagree = [g["ident"] for g in got if g["native"] != g["receipt_native"]]
    # Lay out each case alone under its own directory, at its path, and run the check on every one.
    root = Path(a.scratch) / "corpus-root"
    shutil.rmtree(root, ignore_errors=True)
    for i, g in enumerate(got):
        g["rel"] = f"c{i:05d}/{g['path']}"
        f = root / g["rel"]
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_bytes(g["content"])
    rows = run_check(a.check, root, [g["rel"] for g in got])
    by_original = {}
    for g in got:
        g["obs"] = rows[g["rel"]]
        if g["ident"][4] == "original":
            by_original[g["ident"][:4]] = g
    out, tally = [], collections.Counter()
    for g in got:
        d = g["dialect"]
        if g["ident"][4] == "original":
            continue
        o = by_original[g["ident"][:4]]
        if o["native"] is not True:
            tally[(d, "skip: original not accepted")] += 1
            continue
        if g["native"] is not True:
            tally[(d, "mutant rejected or ungraded (B3 population)")] += 1
            continue
        tally[(d, "pair: accepted original, accepted mutant")] += 1
        reason = member_reason(o["obs"], g["obs"], g["content"], enrolled)
        tally[(d, reason)] += 1
        if reason == "member":
            out.append(dict(source="corpus", dialect=d, old=list(o["ident"]), new=list(g["ident"]), path=g["path"],
                            new_sha256=hashlib.sha256(g["content"]).hexdigest(),
                            new_count=g["obs"]["syntax_error_count"], old_count=o["obs"]["syntax_error_count"]))
    return out, tally, disagree, len(got)


def member_reason(old_obs, new_obs, new_content, enrolled):
    if hashlib.sha256(new_content).hexdigest() in enrolled:
        return "excluded: new side identical to an enrolled original"
    if not decided(new_obs, ADMITTED_COUNTED):
        return "excluded: new side undecided"
    if old_obs is not None:
        if not decided(old_obs, ADMITTED_COUNTED):
            return "excluded: old side undecided"
        if old_obs["syntax_error_count"] != 0:
            return "excluded: old side counts an error"
    return "member"


def pool(a, replay, native, enrolled):
    """Source (ii): the changed (M, T) and added (A) files of the LX-43a pool, each side written alone at its
    path, as `git diff --no-renames --name-status` names them, new side graded by the native tool."""
    rows = [l.split("\t") for l in Path(a.pool).read_text().splitlines() if l and not l.startswith("#")]
    root = Path(a.scratch) / "pool-root"
    shutil.rmtree(root, ignore_errors=True)
    files, tally = [], collections.Counter()
    for n, (repo, _url, _pin, old, new) in enumerate(rows):
        bare = Path(a.repos) / f"{repo}.git"
        diff = git(bare, "diff", "--no-renames", "--name-status", "-z", old, new).split(b"\0")
        it = iter([x for x in diff if x])
        for status in it:
            path = next(it).decode()
            status = status.decode()
            if status[0] not in "AMT":
                continue
            entry = dict(pair=n, repo=repo, old=old, new=new, path=path, status=status[0])
            for side, rev in (("new", new), ("old", old)):
                if side == "old" and status[0] == "A":
                    continue
                ls = git(bare, "ls-tree", rev, "--", path).decode().split()
                if not ls or ls[0] not in ("100644", "100755"):
                    entry[side + "_regular"] = False
                    continue
                entry[side + "_regular"] = True
                content = git(bare, "cat-file", "blob", ls[2])
                rel = f"p{n:03d}/{side}/{path}"
                f = root / rel
                f.parent.mkdir(parents=True, exist_ok=True)
                f.write_bytes(content)
                entry[side + "_rel"], entry[side + "_sha256"] = rel, hashlib.sha256(content).hexdigest()
                if side == "new":
                    entry["content"] = content
            files.append(entry)
    rels = [e[k] for e in files for k in ("new_rel", "old_rel") if k in e]
    obs = run_check(a.check, root, rels)
    grade = []
    for e in files:
        e["new_obs"] = obs.get(e.get("new_rel"))
        e["old_obs"] = obs.get(e.get("old_rel"))
        if e["new_obs"] is not None and e["new_obs"]["dialect"] in ADMITTED_COUNTED:
            d = e["new_obs"]["dialect"]
            e["dialect"] = d
            mode = None
            if d == "javascript":
                bare = Path(a.repos) / f"{e['repo']}.git"
                def package_bytes(name, bare=bare, rev=e["new"]):
                    return replay.pinned_file(bare, rev, name)
                mode = replay.javascript_mode(e["path"], package_bytes)
            grade.append(dict(dialect=d, content=e["content"], mode=mode, name=PurePosixPath(e["path"]).name, entry=e))
    native.grade(grade)
    out = []
    for g in grade:
        e, d = g["entry"], g["dialect"]
        kind = "added" if e["status"] == "A" else "changed"
        tally[(d, f"{kind}: new side reads {d}")] += 1
        if g["native"] is not True:
            tally[(d, f"{kind}: new side native " + {False: "rejected", None: "ungraded"}[g["native"]])] += 1
            continue
        reason = member_reason(e["old_obs"] if kind == "changed" else None, e["new_obs"], e["content"], enrolled)
        if kind == "changed" and e["old_obs"] is None:
            reason = "excluded: old side not a regular file"
        tally[(d, f"{kind}: {reason}")] += 1
        if reason == "member":
            out.append(dict(source="pool", dialect=d, kind=kind, repo=e["repo"], old=e["old"], new=e["new"],
                            path=e["path"], new_sha256=e["new_sha256"], new_count=e["new_obs"]["syntax_error_count"],
                            old_count=None if e["old_obs"] is None else e["old_obs"]["syntax_error_count"]))
    return out, tally, len(rows), len(files)


def main():
    p = argparse.ArgumentParser()
    for f in ("repo", "pins", "receipt", "pool", "repos", "check", "python", "node", "scratch", "out"):
        p.add_argument("--" + f, required=True)
    a = p.parse_args()
    here = Path(a.repo) / "calibration/oracles/lang-library/lx3-check"
    replay = load(here / "replay.py", "lx3_replay")
    (Path(a.scratch) / "sparse").mkdir(parents=True, exist_ok=True)
    native = Native(replay, a.python, a.node, a.scratch, here)
    receipt = json.loads(Path(a.receipt).read_text())
    enrolled = {c["sha256"] for c in receipt if c["mutation"] == "original" and "sha256" in c}
    members_c, tally_c, disagree, ncases = corpus(a, replay, native, enrolled)
    members_p, tally_p, npairs, nfiles = pool(a, replay, native, enrolled)
    with open(a.out, "w") as f:
        for m in members_c + members_p:
            f.write(json.dumps(m, sort_keys=True) + "\n")
    summary = dict(
        corpus_cases_regenerated=ncases, corpus_native_disagreements_with_receipt=[list(x) for x in disagree],
        pool_pairs=npairs, pool_changed_or_added_files=nfiles,
        corpus={f"{d} | {k}": v for (d, k), v in sorted(tally_c.items())},
        pool={f"{d} | {k}": v for (d, k), v in sorted(tally_p.items())},
        members={d: dict(corpus=sum(1 for m in members_c if m["dialect"] == d),
                         pool=sum(1 for m in members_p if m["dialect"] == d)) for d in ADMITTED_COUNTED},
        members_new_side_count_above_zero={d: sum(1 for m in members_c + members_p if m["dialect"] == d and m["new_count"] > 0)
                                           for d in ADMITTED_COUNTED},
    )
    for d in ADMITTED_COUNTED:
        summary["members"][d]["sum"] = summary["members"][d]["corpus"] + summary["members"][d]["pool"]
    print(json.dumps(summary, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
