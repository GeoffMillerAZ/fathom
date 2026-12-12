"""Hydrate the selected immutable Git trees and bound one materialized pair."""

import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess

PAIR_SHA = "28658a854cb7deffe53d477442749bebe6590ee7dd2120232cd0c659ea3999da"
FLOOR = 45 * 1024**3
BATCH = 256
ENV = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
           GIT_NO_LAZY_FETCH="1", GIT_TERMINAL_PROMPT="0")

def git(repo, *arguments, data=None):
    return subprocess.run(
        ["git", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-C", str(repo), *arguments],
        input=data, capture_output=True, env=ENV, check=True, timeout=300,
    ).stdout

def free_bytes(repos, temp):
    free = min(shutil.disk_usage(repos).free, shutil.disk_usage(temp).free)
    if free < FLOOR:
        raise SystemExit(f"F206 disk stop: only {free} bytes free")
    return free

def root_entries(repo, commit):
    raw = git(repo, "ls-tree", "-r", "-t", "-z", "--full-tree", commit)
    for row in raw.split(b"\0"):
        if row:
            mode, kind, oid = row.split(b"\t", 1)[0].split()
            yield mode, kind, oid

def blob_sizes(repo, wanted):
    raw = git(repo, "cat-file", "--batch-check=%(objectname) %(objecttype) %(objectsize)",
              data=b"".join(oid + b"\n" for oid in sorted(wanted)))
    sizes, missing = {}, []
    for line in raw.splitlines():
        oid, kind, *length = line.split()
        if kind == b"missing":
            missing.append(oid)
        elif kind == b"blob" and len(length) == 1:
            sizes[oid] = int(length[0])
        else:
            raise ValueError(f"Unexpected Git object receipt: {line!r}")
    if len(sizes) + len(missing) != len(wanted):
        raise ValueError("Incomplete blob size receipt")
    return sizes, missing

def hydrate(repo, wanted, repos, temp):
    sizes, missing = blob_sizes(repo, wanted)
    if not missing:
        return sizes, 0
    for start in range(0, len(missing), BATCH):
        free_bytes(repos, temp)
        want = b"".join(oid + b"\n" for oid in missing[start:start + BATCH])
        git(repo, "-c", "fetch.negotiationAlgorithm=noop", "fetch", "--no-tags",
            "--no-write-fetch-head", "--no-recurse-submodules", "origin", "--stdin", data=want)
        free_bytes(repos, temp)
    sizes, still_missing = blob_sizes(repo, wanted)
    if still_missing:
        raise ValueError(f"Missing {len(still_missing)} pinned blobs after hydration")
    return sizes, len(missing)

def materialized_bytes(rows, sizes, block):
    # Budget for the root, per-entry overhead, allocated blob blocks and gitlink markers.
    total = block * (1 + len(rows))
    for mode, kind, oid in rows:
        if kind == b"blob":
            total += ((sizes[oid] + block - 1) // block) * block
        elif mode == b"160000":
            total += 2 * block
    return total

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path)
    parser.add_argument("repos", type=Path)
    parser.add_argument("temp", type=Path)
    parser.add_argument("checkout", type=Path)
    parser.add_argument("receipt", type=Path)
    paths = parser.parse_args()
    manifest = paths.manifest.read_bytes()
    if hashlib.sha256(manifest).hexdigest() != PAIR_SHA:
        raise SystemExit("Unexpected F206 pair manifest")
    repos, temp = paths.repos.resolve(strict=True), paths.temp.resolve(strict=True)
    before = free_bytes(repos, temp)
    rows = csv.DictReader((line for line in manifest.decode().splitlines() if not line.startswith("#")), delimiter="\t")
    repositories = {}
    for row in rows:
        repositories.setdefault(row["repository"], []).append(row)
    if len(repositories) != 25 or sum(map(len, repositories.values())) != 712:
        raise SystemExit("Unexpected F206 pool")
    fsinfo = os.statvfs(temp)
    block = max(fsinfo.f_frsize, fsinfo.f_bsize, 4096)
    worst, store_bytes, fetched = 0, 0, 0
    for name, pool in repositories.items():
        free_bytes(repos, temp)
        repo = repos / (name + ".git")
        url = git(repo, "remote", "get-url", "origin").decode().strip()
        pin = git(repo, "rev-parse", "--verify", pool[0]["pin"]).decode().strip()
        if any(row["url"] != url or row["pin"] != pin for row in pool):
            raise ValueError(f"{name}: repository source or pin mismatch")
        commits = sorted({row[side] for row in pool for side in ("old", "new")})
        trees = {commit: list(root_entries(repo, commit)) for commit in commits}
        wanted = {oid for rows in trees.values() for _, kind, oid in rows if kind == b"blob"}
        sizes, downloaded = hydrate(repo, wanted, repos, temp)
        fetched += downloaded
        totals = {key: materialized_bytes(rows, sizes, block) for key, rows in trees.items()}
        maximum = max(totals[row["old"]] + totals[row["new"]] for row in pool)
        worst = max(worst, maximum)
        objects = repo / "objects"
        store_bytes += sum(path.stat().st_blocks * 512 for path in objects.rglob("*") if path.is_file())
        print(json.dumps({"repository": name, "pairs": len(pool), "blobs": len(wanted),
                          "downloaded_blobs": downloaded, "max_pair_bytes": maximum}), flush=True)
    after = free_bytes(repos, temp)
    if after - worst < FLOOR:
        raise SystemExit(f"F206 disk stop: {after} free minus {worst} pair bytes would cross the floor")
    result = {
        "PairSHA": PAIR_SHA, "Repos": str(repos), "Temp": str(temp),
        "GitVersion": git(paths.checkout, "--version").decode().strip(),
        "Head": git(paths.checkout, "rev-parse", "HEAD").decode().strip(),
        "FreeBefore": before, "FreeAfter": after, "MaxPairBytes": worst,
        "ObjectStoreBytes": store_bytes, "HydratedBlobs": fetched,
    }
    with paths.receipt.open("x") as receipt:
        json.dump(result, receipt, indent=2, sort_keys=True)
        receipt.write("\n")

if __name__ == "__main__":
    main()
