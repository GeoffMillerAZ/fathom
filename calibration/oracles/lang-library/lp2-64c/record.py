"""LP2-64c: record the merges of Python files that both sides changed, with the merged file people committed.

    python3 -I record.py WORK_DIR          pick the merges of pins.json and write WORK_DIR/cases.json
    python3 -I record.py WORK_DIR replay   write the same WORK_DIR/cases.json from the merges listed beside this file

Fetching uses git over the network. WORK_DIR is a folder outside any repository. It gets blobs/<id>, one file per
project and cases.json. A second start goes on from the projects already recorded.

The cases.json beside this file holds the project, merge, path and git result of each case. The blob ids follow from
the merge, so only WORK_DIR/cases.json has them. The test pins the digest of that one.

The rule: walk the merges with two parents under the pinned head, newest first, at most MERGES of them. Keep a merge
when git merge-base gives one base that is neither parent. Its files are the first PATHS .py paths, in path order,
that both sides changed from the base and that all four commits hold as a regular file of at most MAX_BYTES. A path
with a vendor folder is left out, and a file whose base the pinned Python cannot compile.
git merge-file sorts each file into clean or conflict. A project gives at most CLEAN and CONFLICT files of the two.
Files whose two sides are equal are left out.
"""
import json, os, pathlib, subprocess, sys, warnings
from concurrent.futures import ThreadPoolExecutor

MERGES, PATHS, CLEAN, CONFLICT, MAX_BYTES, BATCH, WORKERS = 3000, 8, 40, 100, 400_000, 150, 3
here = pathlib.Path(__file__).resolve().parent
work = pathlib.Path(sys.argv[1]).resolve()
blobs = work / "blobs"
env = dict(os.environ, GIT_TERMINAL_PROMPT="0", GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_SYSTEM="/dev/null",
           GIT_NO_LAZY_FETCH="1")


def compiles(data):
    try:
        compile(data, "side", "exec", dont_inherit=True)
    except (SyntaxError, ValueError):
        return False
    return True


def git(repo, *args):
    return subprocess.run(["git", "-C", str(repo), *args], env=env, capture_output=True, check=True,
                          timeout=900).stdout.decode("utf-8", "surrogateescape")


def clone(project):
    repo = work / "git" / project.replace("/", "_")
    if not repo.exists():
        repo.mkdir(parents=True)
        git(repo, "init", "--quiet", "--bare")
        git(repo, "remote", "add", "origin", "https://github.com/" + project + ".git")
    return repo


def fetch_blobs(repo, ids):
    wanted = sorted({i for i in ids if not (blobs / i).exists()})
    if wanted:
        git(repo, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--filter=blob:none",
            "origin", *wanted)
    for oid in wanted:
        data = subprocess.run(["git", "-C", str(repo), "cat-file", "blob", oid], env=env, capture_output=True,
                              check=True).stdout
        part = blobs / (oid + "." + repo.name)
        part.write_bytes(data)
        part.rename(blobs / oid)


def changed(repo, a, b):
    out = git(repo, "diff", "--name-only", "--no-renames", "-z", a, b)
    return {p for p in out.split("\0") if p.endswith(".py") and "vendor" not in p.split("/")}


def entries(repo, commit, paths):
    out = {}
    for line in git(repo, "ls-tree", "-r", "-z", commit, "--", *paths).split("\0"):
        if line:
            meta, path = line.split("\t", 1)
            mode, kind, oid = meta.split()
            if kind == "blob" and mode.startswith("100"):
                out[path] = oid
    return out


def candidates(repo, line):
    commit, *parents = line.split()
    if len(parents) != 2:
        return []
    found = subprocess.run(["git", "-C", str(repo), "merge-base", "--all", *parents], env=env, capture_output=True,
                           text=True)
    bases = found.stdout.split()
    if len(bases) != 1 or bases[0] in parents:
        return []
    both = sorted(changed(repo, bases[0], parents[0]) & changed(repo, bases[0], parents[1]))
    if not both:
        return []
    sides = [entries(repo, c, both[:200]) for c in (bases[0], parents[0], parents[1], commit)]
    held = [p for p in both if all(p in s for s in sides) and sides[1][p] != sides[2][p]]
    return [{"project": "", "merge": commit, "path": p, "blobs": [s[p] for s in sides]} for p in held[:PATHS]]


def record(pin):
    repo = clone(pin["project"])
    git(repo, "fetch", "--quiet", "--no-tags", "--filter=blob:none", "origin", pin["head"])
    kept, count = [], {"clean": 0, "conflict": 0}
    room = {"clean": CLEAN, "conflict": CONFLICT}
    merges = git(repo, "rev-list", "--merges", "--parents", pin["head"]).splitlines()[:MERGES]
    for at in range(0, len(merges), BATCH):
        found = [c for line in merges[at:at + BATCH] for c in candidates(repo, line)]
        fetch_blobs(repo, [i for c in found for i in c["blobs"]])
        for case in found:
            data = [(blobs / i).read_bytes() for i in case["blobs"]]
            if any(len(d) > MAX_BYTES or not compiles(d) for d in data):
                continue
            base, ours, theirs = (str(blobs / i) for i in case["blobs"][:3])
            code = subprocess.run(["git", "merge-file", "-p", ours, base, theirs], env=env, capture_output=True,
                                  cwd=work).returncode
            if code > 127:
                continue
            kind = "conflict" if code else "clean"
            if count[kind] < room[kind]:
                count[kind] += 1
                kept.append(dict(case, project=pin["project"], git=kind))
        print(pin["project"], at + BATCH, count, flush=True)
        if count == room:
            break
    return kept


def replay(pin, merges):
    repo = clone(pin["project"])
    git(repo, "fetch", "--quiet", "--no-tags", "--filter=blob:none", "origin", pin["head"])
    cases = []
    for merge, paths in merges.items():
        parents = git(repo, "rev-parse", merge + "^1", merge + "^2").split()
        base = git(repo, "merge-base", *parents).strip()
        sides = [entries(repo, c, list(paths)) for c in (base, *parents, merge)]
        cases += [{"project": pin["project"], "merge": merge, "path": p, "blobs": [s[p] for s in sides], "git": kind}
                  for p, kind in paths.items()]
    fetch_blobs(repo, [i for c in cases for i in c["blobs"]])
    return cases


warnings.simplefilter("ignore")
blobs.mkdir(parents=True, exist_ok=True)
(work / "projects").mkdir(exist_ok=True)
if sys.argv[2:] == ["replay"]:
    listed = json.loads((here / "cases.json").read_text())
    with ThreadPoolExecutor(WORKERS) as pool:
        found = list(pool.map(lambda pin: replay(pin, listed.get(pin["project"], {})), json.loads((here / "pins.json").read_text())))
    (work / "cases.json").write_text(json.dumps([c for cases in found for c in cases], indent=1) + "\n")
    sys.exit()


def saved(pin):
    done = work / "projects" / (pin["project"].replace("/", "_") + ".json")
    if not done.exists():
        text = json.dumps(record(pin), indent=1) + "\n"
        done.write_text(text)
    return json.loads(done.read_text())


with ThreadPoolExecutor(WORKERS) as pool:
    everything = [c for cases in pool.map(saved, json.loads((here / "pins.json").read_text())) for c in cases]
(work / "cases.json").write_text(json.dumps(everything, indent=1) + "\n")
print(len(everything), flush=True)
