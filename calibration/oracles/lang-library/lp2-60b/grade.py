#!/usr/bin/env python3
"""Grade every site of the LP2-60b top classes. Run with python3 -I.

usage: grade.py WORK OUT_DIR

WORK holds repos/<repo>.git, env/<repo> (the installed tree of one commit) and
venv/<repo>. OUT_DIR holds sites.tsv from draw.py and receives one JSON file of
grades per (language, repository, commit). A file that exists is kept, so a
second start goes on from there. Then grades.tsv and summary.json are written.
Packages of env/<repo> are cloned into each commit's tree, so relative
workspace links point into that commit.
"""
import collections
import json
import os
import shutil
import subprocess
import sys

work, out = (os.path.abspath(a) for a in sys.argv[1:3])
here = os.path.dirname(os.path.abspath(__file__))
rows = [line.rstrip("\n").split("\t") for line in open(os.path.join(out, "sites.tsv"))]
groups = collections.defaultdict(list)
for lang, klass, repo, commit, path, line, drawn in rows:
    groups[(repo, commit)].append({"language": lang, "class": klass, "path": path, "line": int(line), "drawn": int(drawn)})
os.makedirs(os.path.join(out, "cases"), exist_ok=True)
for (repo, commit), sites in sorted(groups.items()):
    done = os.path.join(out, "cases", f"{repo}-{commit[:12]}.json")
    if os.path.exists(done):
        continue
    tree = os.path.join(work, "work", f"{repo}-{commit[:12]}")
    shutil.rmtree(tree, ignore_errors=True)
    os.makedirs(tree)
    archive = subprocess.Popen(["git", "-C", f"{work}/repos/{repo}.git", "archive", commit], stdout=subprocess.PIPE)
    subprocess.run(["tar", "-x", "-C", tree], stdin=archive.stdout, check=True)
    if archive.wait():
        sys.exit(f"git archive {repo} {commit}")
    env = os.path.join(work, "env", repo)
    for base, dirs, _ in os.walk(env):
        if "node_modules" in dirs:
            target = os.path.join(tree, os.path.relpath(base, env))
            if os.path.isdir(target):
                subprocess.run(["cp", "-Rc", os.path.join(base, "node_modules"), target], check=True)
        dirs[:] = [d for d in dirs if d != "node_modules"]
    grades = []
    for lang in sorted({s["language"] for s in sites}):
        batch = [s for s in sites if s["language"] == lang]
        if lang == "python":
            python = os.path.join(work, "venv", repo, "bin", "python")
            cmd = [python if os.path.exists(python) else sys.executable, "-I", os.path.join(here, "grade_py.py"), tree]
        else:
            cmd = ["node", os.path.join(here, "grade_tsjs.js"), tree]
        env_vars = dict(os.environ, NODE_PATH=os.path.join(work, "tsdir", "node_modules"))
        got = subprocess.run(cmd, input=json.dumps(batch), capture_output=True, text=True, env=env_vars)
        if got.returncode:
            sys.exit(f"{repo} {commit} {lang}: {got.stderr[-2000:]}")
        grades += json.loads(got.stdout)
    with open(done + ".part", "w") as f:
        json.dump(grades, f)
    os.replace(done + ".part", done)
    shutil.rmtree(tree)

summary = collections.defaultdict(lambda: {"sites": collections.Counter(), "drawn": collections.Counter(), "why": collections.Counter(), "drawn_why": collections.Counter()})
lines = []
for (repo, commit), _ in sorted(groups.items()):
    with open(os.path.join(out, "cases", f"{repo}-{commit[:12]}.json")) as f:
        for g in json.load(f):
            s = summary[g["language"] + " " + g["class"]]
            s["sites"][g["verdict"]] += 1
            s["why"][g["verdict"] + " " + g["why"]] += 1
            if g["drawn"]:
                s["drawn"][g["verdict"]] += 1
                s["drawn_why"][g["verdict"] + " " + g["why"]] += 1
            lines.append("\t".join([g["language"], g["class"], repo, commit, g["path"], str(g["line"]), str(g["drawn"]), g["verdict"], g["why"]]) + "\n")
with open(os.path.join(out, "grades.tsv"), "w") as f:
    f.writelines(sorted(lines))
with open(os.path.join(out, "summary.json"), "w") as f:
    json.dump(summary, f, indent=1, sort_keys=True)
    f.write("\n")
