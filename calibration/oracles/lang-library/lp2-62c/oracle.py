"""LP2-62c: mask the drawn functions of pinned modules and run their tests.

    python3 -I oracle.py FATHOM_LANG_BINARY WORK_DIR [CASES]

pins.json is read beside this file. Fetching uses the network. Every build and test runs with GOPROXY=off.
WORK_DIR is a new temporary folder outside any repository. result.json is written there.
Each case is saved to cases.jsonl as it ends, so a second start on the same WORK_DIR goes on. CASES stops after that
many new cases. At most 3 modules run at once, and the cases of one module run in turn.
"""
import collections, concurrent.futures, hashlib, json, os, pathlib, shutil, subprocess, sys, threading

DRAW, PER_MODULE, BEFORE, WORKERS = 300, 120, 10, 3
here = pathlib.Path(__file__).resolve().parent
binary, work = pathlib.Path(sys.argv[1]).resolve(), pathlib.Path(sys.argv[2]).resolve()
online = dict(os.environ, GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local")
offline = dict(online, GOPROXY="off")


def go(cwd, *args, env=offline):
    try:
        return subprocess.run(["go", *args], cwd=cwd, env=env, capture_output=True, timeout=300).returncode == 0
    except subprocess.TimeoutExpired:
        return False


def fetch(pin):
    out = subprocess.run(["go", "mod", "download", "-json", pin["module"] + "@" + pin["version"]], cwd=work, env=online,
                         capture_output=True, check=True)
    found = json.loads(out.stdout)
    if found["Sum"] != pin.setdefault("sum", found["Sum"]):
        sys.exit("sum differs: " + pin["module"])
    root = work / hashlib.sha256(pin["module"].encode()).hexdigest()[:12]
    # A stopped run can leave a masked file, so the copy is made again.
    shutil.rmtree(root, ignore_errors=True)
    shutil.copytree(found["Dir"], root)
    for path in [root, *root.rglob("*")]:
        path.chmod(path.stat().st_mode | 0o200)
    go(root, "mod", "download", env=online)
    return root


def key(row):
    return hashlib.sha256("\0".join(["lp2-62c", row["module"], row["path"], row["name"]]).encode()).hexdigest()


work.mkdir(parents=True, exist_ok=True)
pins = json.loads((here / "pins.json").read_text())
roots, candidates, listed, unqualified = {}, [], {}, []
digest = hashlib.sha256()
for pin in pins:
    module = pin["module"]
    roots[module] = fetch(pin)
    # The row admits only a module whose tests pass offline.
    if not go(roots[module], "test", "-count=1", "./..."):
        unqualified.append(module)
        continue
    first = subprocess.run([binary, "tasks", "-root", roots[module]], capture_output=True)
    again = subprocess.run([binary, "tasks", "-root", roots[module]], capture_output=True)
    if first.returncode or first.stdout != again.stdout:
        sys.exit("tasks failed or a rerun differs: " + module)
    digest.update(first.stdout)
    report = json.loads(first.stdout)
    listed[module] = {"tasks": len(report["tasks"]), "files_read": report["files_read"],
                      "left_out": collections.Counter(x["reason"] for x in report["left_out"])}
    candidates += [dict(task, module=module) for task in report["tasks"]]

drawn, per = [], collections.Counter()
for row in sorted(candidates, key=key):
    if len(drawn) < DRAW and per[row["module"]] < PER_MODULE:
        per[row["module"]] += 1
        drawn.append(row)

saved = work / "cases.jsonl"
done = {r["key"]: r for r in map(json.loads, saved.read_text().splitlines())} if saved.exists() else {}
todo = [row for row in drawn if key(row) not in done]
todo = todo[:int(sys.argv[3])] if len(sys.argv) > 3 else todo
lock = threading.Lock()


def measure(row):
    root = roots[row["module"]]
    file = root / row["path"]
    src = file.read_bytes()
    pkg = "./" + os.path.dirname(row["path"])
    test = ["test", "-count=1", "-timeout=60s", "-run", "^(" + "|".join(row["tests"]) + ")$", pkg]
    result = {k: row[k] for k in ("module", "path", "line", "name")}
    result["key"] = key(row)
    # Any failure in the separate runs is a miss, so a test that fails by chance does not count.
    result["before"] = all(go(root, *test) for _ in range(BEFORE))
    body = row["body"]
    masked = src[:body["start"]] + b'{ panic("masked") }' + src[body["end"]:]
    for imp in sorted(row["imports"], key=lambda i: -i["start"]):
        masked = masked[:imp["start"]] + masked[imp["end"]:]
    file.write_bytes(masked)
    result["builds"] = go(root, "test", "-count=1", "-exec", "true", pkg)
    result["fails"] = result["builds"] and not go(root, *test)
    file.write_bytes(src)
    result["restored"] = go(root, *test)
    with lock:
        done[result["key"]] = result
        with saved.open("a") as out:
            out.write(json.dumps(result) + "\n")
        print(len(done), *(int(result[k]) for k in ("before", "builds", "fails", "restored")), flush=True)


def measure_all(cases):
    for row in cases:
        measure(row)


groups = collections.defaultdict(list)
for row in todo:
    groups[row["module"]].append(row)
with concurrent.futures.ThreadPoolExecutor(WORKERS) as pool:
    list(pool.map(measure_all, sorted(groups.values(), key=len, reverse=True)))
rows = [done[key(row)] for row in drawn if key(row) in done]

total = {k: sum(r[k] for r in rows) for k in ("before", "builds")}
total["fails"] = sum(r["fails"] and r["before"] for r in rows)
# A restored test has to pass only where it passed before.
total["restored"] = sum(r["restored"] and r["before"] for r in rows)
missed = sorted(" ".join((r["module"], r["path"], r["name"])) for r in rows if not r["before"])
(work / "result.json").write_text(json.dumps({"unqualified": unqualified, "listed": listed, "drawn": len(rows), "per_module": per, "total": total, "before_missed": missed,
                                              "output_sha256": digest.hexdigest(), "pins": pins, "rows": rows}, indent=1) + "\n")
print(json.dumps({"unqualified": unqualified, "drawn": len(rows), "per_module": per, "total": total, "before_missed": missed, "listed": listed}, indent=1))
