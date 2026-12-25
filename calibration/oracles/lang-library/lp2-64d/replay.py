"""LP2-64d: replay recorded merges with git alone and with the splice merge driver of the cookbook.

    python3 -I replay.py WORK_DIR list        clone the pins and write cases.json beside this file
    python3 -I replay.py WORK_DIR run [N]     replay cases.json; N stops after N qualifying conflicts
    python3 -I replay.py WORK_DIR report      print the counts from WORK_DIR/done
    python3 -I replay.py WORK_DIR reasons     after run: what splice says on git's conflicted .go files

The rule of the list: walk the merges with two parents under the pinned head, newest first, that hold a go.mod.
"conflict" is a merge in which git merge-tree leaves a .go file outside vendor in conflict, at most CONFLICT per
project. "clean" is a merge git merge-tree finishes and in which both sides changed one .go file, at most CLEAN.

The rule of the run: take the conflicts of the projects in turn, newest first. A conflict qualifies when the committed
merge builds (go build ./...) and go vet ./... ends without a load or type error, both offline. Stop at TARGET
qualifying merges (run 0 takes none). Then take every clean case. A tree is built once. A clean case is built only when the driver
tree differs from the tree of git alone. Each case is saved when it ends, so a second start goes on.
"""
import json, os, pathlib, re, subprocess, sys, time

CONFLICT, CLEAN, TARGET = 60, 40, 70
here = pathlib.Path(__file__).resolve().parent
repo_root = here.parents[3]
work = pathlib.Path(sys.argv[1]).resolve()
env = dict(os.environ, GIT_TERMINAL_PROMPT="0", GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_SYSTEM="/dev/null",
           GIT_AUTHOR_NAME="a", GIT_AUTHOR_EMAIL="a@example.com", GIT_COMMITTER_NAME="a",
           GIT_COMMITTER_EMAIL="a@example.com", GOCACHE=str(work / "gocache"), GOTOOLCHAIN="local", GOWORK="off",
           PATH=str(work / "bin") + os.pathsep + os.environ["PATH"])
offline = dict(env, GOPROXY="off")


def run(cwd, *args, e=env, check=False):
    return subprocess.run(list(args), cwd=cwd, env=e, capture_output=True, text=True, errors="replace", check=check)


def git(repo, *args, check=True):
    return run(repo, "git", *args, check=check)


def folder(project):
    return work / "git" / project.replace("/", "_")


def go_changed(repo, a, b):
    out = git(repo, "diff", "--name-only", "--no-renames", "-z", a, b).stdout
    return {p for p in out.split("\0") if p.endswith(".go") and not p.startswith("vendor/")}


def list_cases():
    out = []
    for pin in json.loads((here / "pins.json").read_text()):
        repo = folder(pin["project"])
        if not repo.exists():
            repo.parent.mkdir(parents=True, exist_ok=True)
            run(repo.parent, "git", "clone", "-q", "--no-tags",
                "https://github.com/" + pin["project"] + ".git", str(repo), check=True)
        count = {"conflict": 0, "clean": 0}
        room = {"conflict": CONFLICT, "clean": CLEAN}
        for line in git(repo, "rev-list", "--merges", "--parents", pin["head"]).stdout.splitlines():
            if count == room:
                break
            ids = line.split()
            if len(ids) != 3 or git(repo, "cat-file", "-e", ids[0] + ":go.mod", check=False).returncode:
                continue
            tried = git(repo, "merge-tree", "--write-tree", "--name-only", "--no-messages", ids[1], ids[2], check=False)
            if tried.returncode == 1:
                if not any(p.endswith(".go") and not p.startswith("vendor/") for p in tried.stdout.split("\n")[1:]):
                    continue
                kind = "conflict"
            elif tried.returncode == 0:
                base = git(repo, "merge-base", ids[1], ids[2], check=False).stdout.strip()
                if count["clean"] == CLEAN or not base or not go_changed(repo, base, ids[1]) & go_changed(repo, base, ids[2]):
                    continue
                kind = "clean"
            else:
                continue
            if count[kind] < room[kind]:
                count[kind] += 1
                out.append({"project": pin["project"], "merge": ids[0], "kind": kind})
        print(pin["project"], count, flush=True)
    (here / "cases.json").write_text("[\n" + ",\n".join(" " + json.dumps(c) for c in out) + "\n]\n")


def build(repo, tree):
    """Build and vet one tree offline. The answer is kept by tree."""
    saved = work / "trees" / tree
    if saved.exists():
        return json.loads(saved.read_text())
    git(repo, "read-tree", "--reset", "-u", tree)
    git(repo, "clean", "-fdxq")
    run(repo, "go", "mod", "download")
    got = {"build": False, "vet": False, "findings": [], "errors": []}
    built = run(repo, "go", "build", "-p=2", "./...", e=offline)
    got["build"] = built.returncode == 0
    said = built.stderr
    if got["build"]:
        vetted = run(repo, "go", "vet", "-p=2", "-json", "./...", e=offline)
        got["vet"] = vetted.returncode == 0
        said = vetted.stderr
        text = "\n".join(l for l in (vetted.stdout + "\n" + vetted.stderr).splitlines() if not l.startswith("#"))
        at, decoder = text.find("{"), json.JSONDecoder()
        while at >= 0:
            try:
                doc, end = decoder.raw_decode(text, at)
            except ValueError:
                doc, end = {}, at + 1
            for analyzers in doc.values():
                for name, found in (analyzers.items() if isinstance(analyzers, dict) else []):
                    for d in (found if isinstance(found, list) else []):
                        path = d["posn"].split(":")[0].replace(str(repo.resolve()) + "/", "")
                        got["findings"].append([path, name, d["message"]])
            at = text.find("{", end)
        got["findings"].sort()
    if not (got["build"] and got["vet"]):
        # Positions only, so no source text of the project is kept.
        got["errors"] = sorted(set(re.findall(r"^(?:vet: )?(?:\./)?([^\s:]+\.go:\d+)", said, re.M)))[:10]
    git(repo, "clean", "-fdxq")
    saved.parent.mkdir(exist_ok=True)
    saved.write_text(json.dumps(got))
    return got


def merge(repo, parents, driver):
    """git merge --no-commit of the two parents: the tree, or the paths in conflict."""
    attributes = repo / ".git" / "info" / "attributes"
    attributes.parent.mkdir(exist_ok=True)
    attributes.write_text("")
    git(repo, "config", "--remove-section", "merge.splice", check=False)
    if driver:
        run(repo, "sh", "-ec", block("setup"), check=True)
    git(repo, "checkout", "-qf", "--detach", parents[0])
    git(repo, "clean", "-fdxq")
    done = git(repo, "merge", "--no-commit", "--no-ff", "-q", parents[1], check=False)
    unmerged = sorted({l.split("\t", 1)[1] for l in git(repo, "ls-files", "-u", "-z").stdout.split("\0") if l})
    if done.returncode not in (0, 1) or (done.returncode == 1 and not unmerged):
        raise SystemExit(f"git merge: exit {done.returncode} in {repo.name} at {parents[0]}")
    tree = "" if unmerged else git(repo, "write-tree").stdout.strip()
    git(repo, "merge", "--abort", check=False)
    git(repo, "reset", "-q", "--hard")
    attributes.write_text("")
    return {"tree": tree, "conflicts": unmerged}


def block(name):
    doc = (repo_root / "docs/use-cases/library-agent-cookbook.md").read_text()
    return re.search(r"^```sh driver=" + name + r"\n(.*?)^```$", doc, re.M | re.S).group(1)


def one(case):
    saved = work / "done" / (case["project"].replace("/", "_") + "_" + case["merge"])
    if saved.exists():
        return json.loads(saved.read_text())
    started = time.monotonic()
    repo = folder(case["project"])
    parents = git(repo, "rev-parse", case["merge"] + "^1", case["merge"] + "^2").stdout.split()
    got = dict(case)
    if case["kind"] == "conflict":
        committed = build(repo, git(repo, "rev-parse", case["merge"] + "^{tree}").stdout.strip())
        got["qualifies"] = committed["build"] and committed["vet"]
    if case["kind"] == "clean" or got["qualifies"]:
        got["git"] = merge(repo, parents, False)
        got["driver"] = merge(repo, parents, True)
        tree = got["driver"]["tree"]
        if tree and tree != got["git"]["tree"]:
            merged = build(repo, tree)
            if case["kind"] == "clean":
                committed = build(repo, git(repo, "rev-parse", case["merge"] + "^{tree}").stdout.strip())
            new = [f for f in merged["findings"] if f not in committed["findings"]]
            got["built"] = {"build": merged["build"], "vet": merged["vet"], "new_findings": new,
                            "errors": merged["errors"],
                            "committed_ok": committed["build"] and committed["vet"]}
    got["seconds"] = round(time.monotonic() - started)
    saved.parent.mkdir(exist_ok=True)
    saved.write_text(json.dumps(got))
    return got


def run_cases(target):
    (work / "bin").mkdir(exist_ok=True)
    subprocess.run(["go", "build", "-o", str(work / "bin" / "fathom-lang"), "./cmd/fathom-lang"], cwd=repo_root,
                   check=True)
    script = work / "bin" / "splice-driver"
    script.write_text(block("script"))
    script.chmod(0o755)
    cases = json.loads((here / "cases.json").read_text())
    queues = {}
    for c in cases:
        if c["kind"] == "conflict":
            queues.setdefault(c["project"], []).append(c)
    turns = [q[i] for i in range(CONFLICT) for q in queues.values() if i < len(q)]
    qualifying = 0
    for case in turns + [c for c in cases if c["kind"] == "clean"]:
        if case["kind"] == "conflict" and qualifying >= target:
            continue
        got = one(case)
        qualifying += bool(got.get("qualifies"))
        print(case["project"], case["merge"][:12], case["kind"], got.get("qualifies", ""),
              "conflicts", len(got.get("git", {}).get("conflicts", [])), len(got.get("driver", {}).get("conflicts", [])),
              got.get("built", {}).get("build", ""), got["seconds"], "s", qualifying, flush=True)


def reasons():
    """What splice says on each .go file git alone leaves in conflict, for the qualifying merges."""
    total, resolved = {}, {}
    for saved in sorted((work / "done").iterdir()):
        d = json.loads(saved.read_text())
        if not d.get("qualifies"):
            continue
        repo = folder(d["project"])
        ids = git(repo, "rev-parse", d["merge"] + "^1", d["merge"] + "^2").stdout.split()
        git(repo, "checkout", "-qf", "--detach", ids[0])
        git(repo, "merge", "--no-commit", "--no-ff", "-q", ids[1], check=False)
        for path in d["git"]["conflicts"]:
            if not path.endswith(".go"):
                continue
            sides = []
            for stage in "123":
                got = subprocess.run(["git", "-C", str(repo), "cat-file", "blob", f":{stage}:{path}"], env=env,
                                     capture_output=True)
                side = work / ("side" + stage + ".go")
                side.write_bytes(got.stdout)
                sides.append(str(side) if got.returncode == 0 else "/dev/null")
            said = run(repo, "fathom-lang", "splice", "-path", path, *sides)
            reason = "merged" if said.returncode == 0 else said.stderr.split("refused: ")[-1].split()[0]
            if "/dev/null" in sides[1:]:
                reason = "one-side-removed-the-file"
            total[reason] = total.get(reason, 0) + 1
            if path not in d["driver"]["conflicts"]:
                key = "by splice" if reason == "merged" else "by merge-file"
                resolved[key] = resolved.get(key, 0) + 1
        git(repo, "merge", "--abort", check=False)
        git(repo, "reset", "-q", "--hard")
    print("splice on git's conflicted go files", dict(sorted(total.items())))
    print("go files resolved", dict(sorted(resolved.items())))


def report():
    done = [json.loads(p.read_text()) for p in (work / "done").iterdir()]
    total = {}
    for d in sorted(done, key=lambda d: (d["project"], d["merge"])):
        t = total.setdefault(d["project"], dict.fromkeys(
            ["tried", "qualify", "to_clean", "left", "clean", "gained", "rebuilt", "failed"], 0))
        built = d.get("built")
        if built:
            t["rebuilt"] += 1
            if not (built["build"] and built["vet"] and not built["new_findings"]):
                t["failed"] += 1
                print("FAILED", d["project"], d["merge"][:12], d["kind"], json.dumps(built))
        if d["kind"] == "conflict":
            t["tried"] += 1
            if d["qualifies"]:
                t["qualify"] += 1
                if not d["git"]["conflicts"]:
                    print("NOT A CONFLICT", d["project"], d["merge"])
                t["left" if d["driver"]["conflicts"] else "to_clean"] += 1
        elif not d["git"]["conflicts"]:
            t["clean"] += 1
            if d["driver"]["conflicts"]:
                t["gained"] += 1
                print("GAINED", d["project"], d["merge"][:12], d["driver"]["conflicts"])
    for project, t in total.items():
        print(project, t)
    both = [d for d in done if d.get("qualifies")]
    print("files in conflict: git", sum(len(d["git"]["conflicts"]) for d in both),
          "driver", sum(len(d["driver"]["conflicts"]) for d in both))
    print("go files: git", sum(p.endswith(".go") for d in both for p in d["git"]["conflicts"]),
          "driver", sum(p.endswith(".go") for d in both for p in d["driver"]["conflicts"]))
    print("new conflict paths", sum(len(set(d["driver"]["conflicts"]) - set(d["git"]["conflicts"])) for d in both))
    print("seconds", sum(d["seconds"] for d in done))


if sys.argv[2] == "list":
    list_cases()
elif sys.argv[2] == "run":
    run_cases(int(sys.argv[3]) if len(sys.argv) > 3 else TARGET)
elif sys.argv[2] == "reasons":
    reasons()
else:
    report()
