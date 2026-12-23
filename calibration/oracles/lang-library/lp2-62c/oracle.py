"""LP2-62c: mask the drawn functions of pinned modules and run their tests.

    python3 -I oracle.py FATHOM_LANG_BINARY WORK_DIR

pins.json is read beside this file. Fetching uses the network. Every build and test runs with GOPROXY=off.
WORK_DIR is a new temporary folder outside any repository. result.json is written there.
"""
import collections, hashlib, json, os, pathlib, shutil, subprocess, sys

DRAW, PER_MODULE = 300, 120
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

rows = []
for row in drawn:
    root = roots[row["module"]]
    file = root / row["path"]
    src = file.read_bytes()
    pkg = "./" + os.path.dirname(row["path"])
    test = ["test", "-count=1", "-timeout=60s", "-run", "^(" + "|".join(row["tests"]) + ")$", pkg]
    result = {k: row[k] for k in ("module", "path", "line", "name")}
    result["before"] = go(root, *test)
    body = row["body"]
    masked = src[:body["start"]] + b'{ panic("masked") }' + src[body["end"]:]
    for imp in sorted(row["imports"], key=lambda i: -i["start"]):
        masked = masked[:imp["start"]] + masked[imp["end"]:]
    file.write_bytes(masked)
    result["builds"] = go(root, "test", "-count=1", "-exec", "true", pkg)
    result["fails"] = result["builds"] and not go(root, *test)
    file.write_bytes(src)
    result["restored"] = go(root, *test)
    rows.append(result)
    print(len(rows), *(int(result[k]) for k in ("before", "builds", "fails", "restored")), flush=True)

total = {k: sum(r[k] for r in rows) for k in ("before", "builds", "restored")}
total["fails"] = sum(r["fails"] and r["before"] for r in rows)
(work / "result.json").write_text(json.dumps({"unqualified": unqualified, "listed": listed, "drawn": len(rows), "per_module": per, "total": total,
                                              "output_sha256": digest.hexdigest(), "pins": pins, "rows": rows}, indent=1) + "\n")
print(json.dumps({"unqualified": unqualified, "drawn": len(rows), "per_module": per, "total": total, "listed": listed}, indent=1))
