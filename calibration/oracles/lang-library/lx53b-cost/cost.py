#!/usr/bin/env python3
"""LX-53b cost timing (N-B8, N-B9): build the driver on a tree, run one order, read the ratios.

run     Copies main.go into a gitignored directory of the tree under test, builds it with that
        tree's module, removes the copy, and runs the binary once over every pool in one order.
        Writes one run record: the tree's commit, the order, the digests of the plan, the driver
        source and the binary, and the driver's own output.
ratios  Reads run records. Per pool and order, ratio = CPU(head) / CPU(base) for the run pair of
        that order. The highest ratio of the orders governs the pool. The trigger fires when any
        pool's governing ratio is over the line.

The pools come from one or more pool files (the subjects.json shape: pool, subject, perFile with
path, dialect and sha256). A pool added later, such as the Dockerfile pool of N-C4, is one more
pool file and one more name in each order; nothing here changes.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
DRIVER = HERE / "main.go"
BUILD_DIR = "workspace/tmp/lx53b-cost-driver"
# A pool file names the grammar a file is parsed with. The reader names the dialect it reads the file
# as: one TypeScript dialect parses .tsx with the tsx grammar, by extension. The driver checks the
# reader's name.
READER_DIALECT = {"tsx": "typescript"}


def reader_dialect(grammar):
    return READER_DIALECT.get(grammar, grammar)


def sha256_bytes(b):
    return hashlib.sha256(b).hexdigest()


def sha256_file(p):
    return sha256_bytes(Path(p).read_bytes())


def load_pools(paths):
    pools = {}
    for p in paths:
        for pool in json.loads(Path(p).read_text())["pools"]:
            if pool["pool"] in pools:
                raise ValueError(f"pool {pool['pool']} is listed twice")
            pools[pool["pool"]] = pool
    return pools


def make_plan(pools, orders_doc, order, subjects_dir):
    """The driver's plan for one order: warm-up files, then every pool in that order."""
    names = orders_doc["orders"][order]
    if sorted(names) != sorted(pools) or len(set(names)) != len(names):
        raise ValueError(f"order {order} is not a permutation of the pools")
    warm_dialects = {w["dialect"] for w in orders_doc["warmup"]}
    pool_dialects = {f["dialect"] for p in pools.values() for f in p["perFile"]}
    if not pool_dialects <= warm_dialects:
        raise ValueError(f"no warm-up file for {sorted(pool_dialects - warm_dialects)}")
    members = {(p["subject"], f["path"]) for p in pools.values() for f in p["perFile"]}
    for w in orders_doc["warmup"]:
        if (w["subject"], w["path"]) in members:
            raise ValueError(f"warm-up file {w['subject']}/{w['path']} is in a pool")
    root = Path(subjects_dir).resolve()
    return {
        "warmup": [{"root": str(root / w["subject"]), "path": w["path"], "dialect": reader_dialect(w["dialect"]),
                    "sha256": w["sha256"]} for w in orders_doc["warmup"]],
        "pools": [{"pool": n, "root": str(root / pools[n]["subject"]),
                   "files": [{"path": f["path"], "dialect": reader_dialect(f["dialect"]), "sha256": f["sha256"]}
                             for f in pools[n]["perFile"]]} for n in names],
    }


def git_head(tree):
    return subprocess.run(["git", "-C", str(tree), "rev-parse", "HEAD"], check=True,
                          capture_output=True, text=True).stdout.strip()


def build(tree, out, go_cmd, build_flags=""):
    """Builds the driver against TREE's module. The copy lives under workspace/ (gitignored) and is
    removed after the build."""
    tree = Path(tree).resolve()
    pkg = tree / BUILD_DIR
    if pkg.exists():
        raise FileExistsError(f"{pkg} exists: another build is running or one was interrupted")
    pkg.mkdir(parents=True)
    try:
        shutil.copyfile(DRIVER, pkg / "main.go")
        cmd = shlex.split(go_cmd) + ["build"] + shlex.split(build_flags)
        subprocess.run(cmd + ["-o", str(Path(out).resolve()), "./" + BUILD_DIR], cwd=tree, check=True)
    finally:
        shutil.rmtree(pkg)


def cmd_run(a):
    pools = load_pools(a.pools)
    orders_doc = json.loads(Path(a.orders).read_text())
    plan = make_plan(pools, orders_doc, a.order, a.subjects)
    plan_bytes = json.dumps(plan, sort_keys=True).encode()
    commit = git_head(a.tree)
    a.bin_dir.mkdir(parents=True, exist_ok=True)
    binary = a.bin_dir / f"lx53b-cost-{commit[:12]}"
    build(a.tree, binary, a.go, a.build_flags)
    proc = subprocess.run([str(binary)], input=plan_bytes, stdout=subprocess.PIPE, check=True)
    result = json.loads(proc.stdout)
    if result["vcs_revision"] != commit or result["vcs_modified"] != "false":
        raise RuntimeError(f"the binary stamps {result['vcs_revision']} modified={result['vcs_modified']},"
                           f" the tree is {commit}")
    record = {
        "tree_commit": commit,
        "order": a.order,
        "orders_sha256": sha256_file(a.orders),
        "plan_sha256": sha256_bytes(plan_bytes),
        "driver_sha256": sha256_file(DRIVER),
        "binary_sha256": sha256_file(binary),
        "gomaxprocs_env": os.environ.get("GOMAXPROCS", ""),
        "gogc_env": os.environ.get("GOGC", ""),
        "result": result,
    }
    Path(a.out).write_text(json.dumps(record, indent=1, sort_keys=True) + "\n")
    for p in result["pools"]:
        print(f"{p['position']:>2} {p['pool']:<42} files={p['files']:>5} cpu_ms={p['cpu_ns'] / 1e6:10.2f}"
              f" wall_ms={p['wall_ns'] / 1e6:10.2f}")


def run_faults(run):
    """Why a run cannot be read, per pool. Empty when it can."""
    faults = []
    for p in run["result"]["pools"]:
        if p["errors"] or p["dialect_mismatch"] or p["skipped"]:
            faults.append(f"{p['pool']}: errors={p['errors']} dialect_mismatch={p['dialect_mismatch']}"
                          f" skipped={p['skipped']}")
        if p["cpu_ns"] <= 0:
            faults.append(f"{p['pool']}: no CPU time recorded")
    return faults


def ratios(runs, base, head, line):
    """Per pool: the ratio of each order and the governing (highest) ratio. Raises on a schedule or
    a run that cannot be read."""
    pairs = {}
    for run in runs:
        side = {base: "base", head: "head"}.get(run["tree_commit"])
        if side is None:
            raise ValueError(f"run of {run['tree_commit']} is neither base nor head")
        key = (run["order"], side)
        if key in pairs:
            raise ValueError(f"two {side} runs of order {run['order']}")
        faults = run_faults(run)
        if faults:
            raise ValueError(f"{side} run of order {run['order']}: " + "; ".join(faults))
        pairs[key] = {p["pool"]: p for p in run["result"]["pools"]}
    orders = sorted({o for o, _ in pairs})
    for o in orders:
        if (o, "base") not in pairs or (o, "head") not in pairs:
            raise ValueError(f"order {o} lacks a base or a head run")
    pool_names = sorted(pairs[(orders[0], "base")])
    for key, got in pairs.items():
        if sorted(got) != pool_names:
            raise ValueError(f"run {key} reads a different pool set")
    table = []
    for name in pool_names:
        per = {}
        for o in orders:
            b, h = pairs[(o, "base")][name], pairs[(o, "head")][name]
            if b["files"] != h["files"] or b["bytes"] != h["bytes"]:
                raise ValueError(f"{name} order {o}: the two sides read different files")
            per[o] = h["cpu_ns"] / b["cpu_ns"]
        governing = max(per.values())
        table.append({"pool": name, "ratios": per, "governing": governing,
                      "governing_order": min(o for o in orders if per[o] == governing),
                      "over_line": governing > line})
    return {"base": base, "head": head, "line": line, "orders": orders, "pools": table,
            "trigger": any(r["over_line"] for r in table)}


def cmd_ratios(a):
    runs = [json.loads(Path(p).read_text()) for p in a.runs]
    rep = ratios(runs, a.base, a.head, a.line)
    if a.out:
        Path(a.out).write_text(json.dumps(rep, indent=1, sort_keys=True) + "\n")
    for r in rep["pools"]:
        cells = " ".join(f"{o}={r['ratios'][o]:.4f}" for o in rep["orders"])
        print(f"{r['pool']:<42} {cells} governing={r['governing']:.4f}{' OVER' if r['over_line'] else ''}")
    print("trigger:", "FIRES" if rep["trigger"] else "does not fire", f"(line {rep['line']})")


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("run", help="build the driver on a tree and time one order")
    r.add_argument("--tree", type=Path, required=True, help="the worktree whose reader is timed")
    r.add_argument("--pools", type=Path, action="append", required=True, help="pool file (repeatable)")
    r.add_argument("--subjects", type=Path, required=True, help="directory of the pinned subjects")
    r.add_argument("--orders", type=Path, required=True, help="orders and warm-up file")
    r.add_argument("--order", required=True)
    r.add_argument("--bin-dir", type=Path, required=True)
    r.add_argument("--out", type=Path, required=True)
    r.add_argument("--go", default="go", help="the go command, split by shell rules")
    r.add_argument("--build-flags", default="", help="flags after 'go build', split by shell rules")
    r.set_defaults(fn=cmd_run)
    q = sub.add_parser("ratios", help="per-pool ratios and the governing ratio")
    q.add_argument("runs", nargs="+", type=Path)
    q.add_argument("--base", required=True, help="the baseline commit (full hash)")
    q.add_argument("--head", required=True, help="the commit under test (full hash)")
    q.add_argument("--line", type=float, default=1.10)
    q.add_argument("--out", type=Path)
    q.set_defaults(fn=cmd_ratios)
    a = p.parse_args(argv)
    a.fn(a)


if __name__ == "__main__":
    sys.exit(main())
