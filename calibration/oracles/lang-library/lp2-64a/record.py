"""LP2-64a: record the three sides of files both sides of a merge changed.

    python3 -I record.py WORK_DIR

pins.json is read beside this file. Fetching uses git over the network. WORK_DIR is a folder outside any
repository. It gets blobs/<id> and cases.json. A second start goes on from the projects already recorded.

The rule: walk the merges with two parents under the pinned head, newest first. Keep a merge when git merge-base
gives one base. Its files are the .go or .py paths that both sides changed from the base and that the base holds,
in path order, at most PER_MERGE of them, each at most MAX_BYTES on every side. Stop a project at PER_PROJECT.
"""
import json, os, pathlib, subprocess, sys

PER_PROJECT, PER_MERGE, MAX_BYTES = 60, 4, 400_000
here = pathlib.Path(__file__).resolve().parent
work = pathlib.Path(sys.argv[1]).resolve()
env = dict(os.environ, GIT_TERMINAL_PROMPT="0")


def git(repo, *args, data=None):
    return subprocess.run(["git", "-C", str(repo), *args], env=env, input=data, capture_output=True,
                          check=True, timeout=600).stdout.decode("utf-8", "surrogateescape")


def changed(repo, a, b, suffix):
    out = git(repo, "diff", "--name-only", "--no-renames", "-z", a, b)
    return {p for p in out.split("\0") if p.endswith(suffix)}


def entry(repo, commit, path):
    out = git(repo, "ls-tree", "-z", commit, "--", path)
    if not out:
        return ""
    mode, kind, oid = out.split("\t")[0].split()
    return oid if kind == "blob" and mode.startswith("100") else ""


def record(pin):
    repo = work / "git" / pin["project"].replace("/", "_")
    if not repo.exists():
        repo.mkdir(parents=True)
        git(repo, "init", "--quiet", "--bare")
        git(repo, "remote", "add", "origin", "https://github.com/" + pin["project"] + ".git")
        git(repo, "fetch", "--quiet", "--no-tags", "--filter=blob:none", "origin", pin["head"])
    suffix = ".go" if pin["language"] == "go" else ".py"
    cases = []
    for line in git(repo, "rev-list", "--merges", "--parents", pin["head"]).splitlines():
        if len(cases) >= PER_PROJECT:
            break
        commit, *parents = line.split()
        if len(parents) != 2:
            continue
        found = subprocess.run(["git", "-C", str(repo), "merge-base", "--all", *parents], env=env,
                               capture_output=True, text=True)
        bases = found.stdout.split()
        if len(bases) != 1 or bases[0] in parents:
            continue
        both = changed(repo, bases[0], parents[0], suffix) & changed(repo, bases[0], parents[1], suffix)
        kept = 0
        for path in sorted(both):
            if kept >= PER_MERGE or len(cases) >= PER_PROJECT:
                break
            ids = [entry(repo, c, path) for c in (bases[0], parents[0], parents[1])]
            if not ids[0]:
                continue
            cases.append({"language": pin["language"], "project": pin["project"], "merge": commit,
                          "path": path, "blobs": ids})
            kept += 1
    wanted = sorted({i for c in cases for i in c["blobs"] if i and not (work / "blobs" / i).exists()})
    if wanted:
        git(repo, "fetch", "--quiet", "--no-tags", "--filter=blob:none", "origin", *wanted)
    for oid in wanted:
        data = subprocess.run(["git", "-C", str(repo), "cat-file", "blob", oid], env=env, capture_output=True,
                              check=True).stdout
        (work / "blobs" / oid).write_bytes(data)
    return [c for c in cases
            if all(not i or (work / "blobs" / i).stat().st_size <= MAX_BYTES for i in c["blobs"])]


(work / "blobs").mkdir(parents=True, exist_ok=True)
(work / "projects").mkdir(exist_ok=True)
everything = []
for pin in json.loads((here / "pins.json").read_text()):
    done = work / "projects" / (pin["project"].replace("/", "_") + ".json")
    if not done.exists():
        done.write_text(json.dumps(record(pin), indent=1) + "\n")
    cases = json.loads(done.read_text())
    print(pin["project"], len(cases), flush=True)
    everything += cases
(work / "cases.json").write_text(json.dumps(everything, indent=1) + "\n")
