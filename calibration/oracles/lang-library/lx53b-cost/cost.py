#!/usr/bin/env python3
"""LX-53b cost timing (N-B8, N-B9): build the driver on a tree, run one order, read the ratios.

run     Copies main.go into a gitignored directory of the tree under test, builds it with that
        tree's module, removes the copy, and runs the binary once over every pool in one order.
        Writes one run record: the tree's commit, the order, the UTC start and finish, the digests
        of the orders file, the plan, the driver source and the binary, and the driver's output.
ratios  Reads run records against the orders file. Per pool and order, ratio = CPU(head) / CPU(base)
        for the run pair of that order. The highest ratio of the orders governs the pool. The
        trigger fires when any pool's governing ratio is over the line. It refuses runs that are not
        the preregistered ones: orders, plans, driver, toolchain, machine shape and the schedule by
        UTC start and finish.

The pools come from one or more pool files (the subjects.json shape: pool, subject, perFile with
path, dialect and sha256). A pool added later, such as the Dockerfile pool of N-C4, is one more
pool file and one more name in each order. A pool whose files are not one T83 subject at its pin
gives its own root, read relative to its pool file.
"""

import argparse
import datetime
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
    """Pools by name. A pool may give its own root, a directory read relative to its pool file; it is
    kept resolved. Without one the pool reads under SUBJECTS/subject."""
    pools = {}
    for p in paths:
        for pool in json.loads(Path(p).read_text())["pools"]:
            if pool["pool"] in pools:
                raise ValueError(f"pool {pool['pool']} is listed twice")
            if "root" in pool:
                pool["root"] = str((Path(p).resolve().parent / pool["root"]).resolve())
            pools[pool["pool"]] = pool
    return pools


def named_skip(orders_doc):
    """The one member a ruling names as skipped by the reader (F167-R2), or None. It lives in the
    preregistered orders file, so it is fixed by that file's digest; nothing adds one at run time."""
    named = orders_doc.get("expected_skip")
    if named is None:
        return None
    return {k: named[k] for k in ("pool", "path", "sha256", "reason")}


def make_plan(pools, orders_doc, order, subjects_dir):
    """The driver's plan for one order: warm-up files, then every pool in that order."""
    names = orders_doc["orders"][order]
    if sorted(names) != sorted(pools) or len(set(names)) != len(names):
        raise ValueError(f"order {order} is not a permutation of the pools")
    warm_dialects = {w["dialect"] for w in orders_doc["warmup"]}
    pool_dialects = {f["dialect"] for p in pools.values() for f in p["perFile"]}
    if not pool_dialects <= warm_dialects:
        raise ValueError(f"no warm-up file for {sorted(pool_dialects - warm_dialects)}")
    root = Path(subjects_dir).resolve()

    def pool_root(p):
        return p["root"] if "root" in p else str(root / p["subject"])

    members = {(pool_root(p), f["path"]) for p in pools.values() for f in p["perFile"]}
    for w in orders_doc["warmup"]:
        if (str(root / w["subject"]), w["path"]) in members:
            raise ValueError(f"warm-up file {w['subject']}/{w['path']} is in a pool")
    named = named_skip(orders_doc)
    if named is not None:
        member = {f["path"]: f for f in pools.get(named["pool"], {"perFile": []})["perFile"]}.get(named["path"])
        if member is None:
            raise ValueError(f"named skip {named['pool']}/{named['path']} is not a member of the pools")
        if member["sha256"] != named["sha256"]:
            raise ValueError(f"named skip {named['path']}: sha256 {named['sha256']}, the pool file has"
                             f" {member['sha256']}")
    return {
        "expected_skip": named,
        "warmup": [{"root": str(root / w["subject"]), "path": w["path"], "dialect": reader_dialect(w["dialect"]),
                    "sha256": w["sha256"]} for w in orders_doc["warmup"]],
        "pools": [{"pool": n, "root": pool_root(pools[n]),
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


UTC_FORMAT = "%Y-%m-%dT%H:%M:%S.%fZ"


def utc(t):
    return t.astimezone(datetime.timezone.utc).strftime(UTC_FORMAT)


def parse_utc(text):
    return datetime.datetime.strptime(text, UTC_FORMAT).replace(tzinfo=datetime.timezone.utc)


def make_record(commit, order, orders_sha256, plan_sha256, driver_sha256, binary_sha256, result, started, finished):
    return {
        "tree_commit": commit,
        "order": order,
        "started_at": utc(started),
        "finished_at": utc(finished),
        "orders_sha256": orders_sha256,
        "plan_sha256": plan_sha256,
        "driver_sha256": driver_sha256,
        "binary_sha256": binary_sha256,
        "gomaxprocs_env": os.environ.get("GOMAXPROCS", ""),
        "gogc_env": os.environ.get("GOGC", ""),
        "result": result,
    }


def cmd_run(a):
    pools = load_pools(a.pools)
    orders_doc = json.loads(Path(a.orders).read_text())
    plan = make_plan(pools, orders_doc, a.order, a.subjects)
    plan_bytes = json.dumps(plan, sort_keys=True).encode()
    commit = git_head(a.tree)
    a.bin_dir.mkdir(parents=True, exist_ok=True)
    binary = a.bin_dir / f"lx53b-cost-{commit[:12]}"
    build(a.tree, binary, a.go, a.build_flags)
    started = datetime.datetime.now(datetime.timezone.utc)
    proc = subprocess.run([str(binary)], input=plan_bytes, stdout=subprocess.PIPE, check=True)
    finished = datetime.datetime.now(datetime.timezone.utc)
    result = json.loads(proc.stdout)
    if result["vcs_revision"] != commit or result["vcs_modified"] != "false":
        raise RuntimeError(f"the binary stamps {result['vcs_revision']} modified={result['vcs_modified']},"
                           f" the tree is {commit}")
    record = make_record(commit, a.order, sha256_file(a.orders), sha256_bytes(plan_bytes), sha256_file(DRIVER),
                         sha256_file(binary), result, started, finished)
    Path(a.out).write_text(json.dumps(record, indent=1, sort_keys=True) + "\n")
    for p in result["pools"]:
        print(f"{p['position']:>2} {p['pool']:<42} files={p['files']:>5} cpu_ms={p['cpu_ns'] / 1e6:10.2f}"
              f" wall_ms={p['wall_ns'] / 1e6:10.2f} modules={p['modules_at_span']}"
              f" rewarm_ms={p['rewarm_cpu_ns'] / 1e6:.2f}")


def run_faults(run, named=None):
    """Why a run cannot be read, per pool. Empty when it can. The only skip admitted is the named
    one, in its pool, with its path, digest and reason, counted once."""
    faults = []
    grammars = run["result"]["grammars"]
    for p in run["result"]["pools"]:
        if p["errors"] or p["dialect_mismatch"] or p["incomplete"]:
            faults.append(f"{p['pool']}: errors={p['errors']} dialect_mismatch={p['dialect_mismatch']}"
                          f" incomplete={p['incomplete']}")
        if named is not None and p["pool"] == named["pool"]:
            want = {k: named[k] for k in ("path", "sha256", "reason")}
            if p.get("expected_skip") != want:
                faults.append(f"{p['pool']}: named skip {p.get('expected_skip')}, want {want}")
            if p["skipped"] != {named["reason"]: 1}:
                faults.append(f"{p['pool']}: skipped={p['skipped']}, want only the named skip")
        elif p["skipped"] or p.get("expected_skip"):
            faults.append(f"{p['pool']}: skipped={p['skipped']} expected_skip={p.get('expected_skip')}")
        if p["cpu_ns"] <= 0:
            faults.append(f"{p['pool']}: no CPU time recorded")
        if p["modules_at_span"] < grammars:
            faults.append(f"{p['pool']}: {p['modules_at_span']} modules at the span, fewer than {grammars} grammars")
        if p["rewarm"] < grammars:
            faults.append(f"{p['pool']}: rewarm read {p['rewarm']} files, fewer than {grammars} grammars")
    return faults


RECORD_FIELDS = ("tree_commit", "order", "started_at", "finished_at", "orders_sha256", "plan_sha256",
                 "driver_sha256", "result")
SAME_IN_RECORDS = ("orders_sha256", "driver_sha256")
SAME_IN_RESULTS = ("go_version", "gomaxprocs", "num_cpu")


def check_prereg(runs, sides, orders_doc, orders_sha256):
    """The runs are the preregistered ones: one orders file, one driver, one toolchain and machine
    shape, equal plans on the two sides of an order, and the schedule kept with no overlap."""
    for field in SAME_IN_RECORDS:
        if len({r[field] for r in runs}) != 1:
            raise ValueError(f"the runs differ in {field}")
    if runs[0]["orders_sha256"] != orders_sha256:
        raise ValueError("the runs' orders_sha256 is not the orders file given")
    for field in SAME_IN_RESULTS:
        if len({r["result"][field] for r in runs}) != 1:
            raise ValueError(f"the runs differ in {field}")
    for o in orders_doc["orders"]:
        plans = {r["plan_sha256"] for r in runs if r["order"] == o}
        if len(plans) != 1:
            raise ValueError(f"order {o}: the two sides differ in plan_sha256")
    timed = sorted(zip(runs, sides), key=lambda rs: parse_utc(rs[0]["started_at"]))
    for (r1, _), (r2, _) in zip(timed, timed[1:]):
        if parse_utc(r1["finished_at"]) > parse_utc(r2["started_at"]):
            raise ValueError(f"runs overlap: order {r1['order']} and order {r2['order']}")
    got = [(side, r["order"]) for r, side in timed]
    want = [(s["side"], s["order"]) for s in orders_doc["schedule"]]
    if got != want:
        raise ValueError(f"the runs do not follow the schedule: {got}, want {want}")


def ratios(runs, orders_doc, orders_sha256, base, head, line):
    """Per pool: both sides' CPU and the ratio of each order, the governing (highest) ratio and the
    duplicate spread. Raises on a run that cannot be read or that is not the preregistered one."""
    for run in runs:
        for field in RECORD_FIELDS:
            if field not in run:
                raise ValueError(f"a run record lacks {field}")
    pairs, sides = {}, []
    for run in runs:
        side = {base: "base", head: "head"}.get(run["tree_commit"])
        if side is None:
            raise ValueError(f"run of {run['tree_commit']} is neither base nor head")
        if run["order"] not in orders_doc["orders"]:
            raise ValueError(f"order {run['order']} is not in the orders file")
        key = (run["order"], side)
        if key in pairs:
            raise ValueError(f"two {side} runs of order {run['order']}")
        faults = run_faults(run, named_skip(orders_doc))
        if faults:
            raise ValueError(f"{side} run of order {run['order']}: " + "; ".join(faults))
        pairs[key] = {p["pool"]: p for p in run["result"]["pools"]}
        sides.append(side)
    orders = sorted(orders_doc["orders"])
    for o in orders:
        if (o, "base") not in pairs or (o, "head") not in pairs:
            raise ValueError(f"order {o} lacks a base or a head run")
    check_prereg(runs, sides, orders_doc, orders_sha256)
    pool_names = sorted(pairs[(orders[0], "base")])
    for key, got in pairs.items():
        if sorted(got) != pool_names:
            raise ValueError(f"run {key} reads a different pool set")
    partner = {}
    for a_, b_ in orders_doc.get("duplicates", []):
        partner[a_], partner[b_] = b_, a_
    table = []
    for name in pool_names:
        per, cpu_ms = {}, {}
        for o in orders:
            b, h = pairs[(o, "base")][name], pairs[(o, "head")][name]
            if b["files"] != h["files"] or b["bytes"] != h["bytes"]:
                raise ValueError(f"{name} order {o}: the two sides read different files")
            if b.get("expected_skip") != h.get("expected_skip"):
                raise ValueError(f"{name} order {o}: the named skip differs between the sides")
            per[o] = h["cpu_ns"] / b["cpu_ns"]
            cpu_ms[o] = {"base": b["cpu_ns"] / 1e6, "head": h["cpu_ns"] / 1e6}
        governing = max(per.values())
        row = {"pool": name, "files": pairs[(orders[0], "base")][name]["files"], "cpu_ms": cpu_ms,
               "ratios": per, "governing": governing,
               "governing_order": min(o for o in orders if per[o] == governing),
               "over_line": governing > line, "duplicate": None,
               "skip": pairs[(orders[0], "base")][name].get("expected_skip")}
        if name in partner:
            other = partner[name]
            row["duplicate"] = {"partner": other, "spread": {
                o: {s: pairs[(o, s)][name]["cpu_ns"] / pairs[(o, s)][other]["cpu_ns"] for s in ("base", "head")}
                for o in orders}}
        table.append(row)
    return {"base": base, "head": head, "line": line, "orders": orders, "pools": table,
            "trigger": any(r["over_line"] for r in table)}


def cmd_ratios(a):
    runs = [json.loads(Path(p).read_text()) for p in a.runs]
    orders_doc = json.loads(Path(a.orders).read_text())
    rep = ratios(runs, orders_doc, sha256_file(a.orders), a.base, a.head, a.line)
    if a.out:
        Path(a.out).write_text(json.dumps(rep, indent=1, sort_keys=True) + "\n")
    for r in rep["pools"]:
        cells = " ".join(f"{o}={r['ratios'][o]:.4f} ({r['cpu_ms'][o]['head']:.1f}/{r['cpu_ms'][o]['base']:.1f} ms)"
                         for o in rep["orders"])
        dup = ""
        if r["duplicate"]:
            dup = f" vs {r['duplicate']['partner']}: " + " ".join(
                f"{o}={r['duplicate']['spread'][o]['base']:.3f}/{r['duplicate']['spread'][o]['head']:.3f}"
                for o in rep["orders"])
        skip = ""
        if r["skip"]:
            skip = f" skip: {r['skip']['path']} ({r['skip']['reason']}, sha256 {r['skip']['sha256'][:12]})"
        print(f"{r['pool']:<42} files={r['files']:>5} {cells} governing={r['governing']:.4f}"
              f"{' OVER' if r['over_line'] else ''}{dup}{skip}")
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
    q.add_argument("--orders", type=Path, required=True, help="the preregistered orders file")
    q.add_argument("--base", required=True, help="the baseline commit (full hash)")
    q.add_argument("--head", required=True, help="the commit under test (full hash)")
    q.add_argument("--line", type=float, default=1.10)
    q.add_argument("--out", type=Path)
    q.set_defaults(fn=cmd_ratios)
    a = p.parse_args(argv)
    a.fn(a)


if __name__ == "__main__":
    sys.exit(main())
