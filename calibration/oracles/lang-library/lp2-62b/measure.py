#!/usr/bin/env python3
"""Measure the LP2-62b bar: python3 -I measure.py FATHOM_LANG ORACLE CARGO EMPTY_FOLDER

Fetches each repository of corpus.tsv at its commit into the folder and compares
the components section of dossier with go list, npm query, cargo metadata and
ORACLE (main.go of this folder). Needs git, go, npm and the network.
"""
import collections, json, os, pathlib, subprocess, sys

binary, oracle, cargo = (str(pathlib.Path(a).resolve()) for a in sys.argv[1:4])
work = pathlib.Path(sys.argv[4]).resolve()
corpus = (pathlib.Path(__file__).resolve().parent / "corpus.tsv").read_text().split("\n")
KINDS = ["cargo", "compose-service", "go-main", "kubernetes-workload", "npm"]


def run(args, cwd=None, **env):
    return subprocess.run(args, cwd=cwd, capture_output=True, env=dict(os.environ, **env))


def tracked(repo, base):
    return [p for p in run(["git", "ls-files", "-z"], repo).stdout.decode().split("\0")
            if p.rsplit("/", 1)[-1] == base and not {"vendor", "node_modules"} & set(p.split("/")[:-1])]


def folder(repo, directory):
    return os.path.relpath(os.path.realpath(directory), os.path.realpath(repo))


def native(repo):
    found, errors, workspaces = set(), collections.Counter(), set()
    for manifest in tracked(repo, "go.mod"):
        for goos in ("linux", "darwin", "windows"):
            for goarch in ("amd64", "arm64"):
                out = run(["go", "list", "-e", "-find", "-f", '{{if eq .Name "main"}}{{.Dir}}{{end}}', "./..."],
                          (repo / manifest).parent, GOOS=goos, GOARCH=goarch, CGO_ENABLED="1",
                          GOWORK="off", GOFLAGS="-mod=mod", GOTOOLCHAIN="local")
                errors["go list"] += out.returncode != 0
                found |= {("go-main", folder(repo, d), "") for d in out.stdout.decode().split("\n") if d}
    modules = {os.path.dirname(m) for m in tracked(repo, "go.mod")}
    loose = set()
    for source in run(["git", "ls-files", "-z", "*.go"], repo).stdout.decode().split("\0"):
        parts = source.split("/")[:-1]
        # ./... leaves these folders out, so they are left out here too.
        if any(p == "testdata" or p[:1] in "_." for p in parts):
            continue
        if source and not any("/".join(parts[:i]) in modules for i in range(len(parts) + 1)):
            loose.add("/".join(parts) or ".")
    for directory in sorted(loose):
        out = run(["go", "list", "-e", "-find", "-f", '{{if eq .Name "main"}}{{.Dir}}{{end}}', "./" + directory],
                  repo, GO111MODULE="off", GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local")
        found |= {("go-main", folder(repo, d), "") for d in out.stdout.decode().split("\n") if d}
    for manifest in tracked(repo, "package.json"):
        try:
            if "workspaces" not in json.loads((repo / manifest).read_text()):
                continue
        except ValueError:
            continue
        # Without installed modules npm query lists a workspace only from a lock file.
        lock = ["--package-lock-only"] if (repo / manifest).with_name("package-lock.json").exists() else []
        out = run(["npm", "query", ".workspace", *lock], (repo / manifest).parent)
        if out.returncode != 0 or out.stdout.strip() == b"[]":
            errors["npm query listed nothing"] += 1
            continue
        for p in json.loads(out.stdout):
            at = folder(repo, p["path"])
            workspaces.add(at)
            found.add(("npm", at, p.get("name", "")))
    for manifest in tracked(repo, "Cargo.toml"):
        out = run([cargo, "metadata", "--no-deps", "--offline", "--format-version", "1", "--manifest-path",
                   str(repo / manifest)], repo)
        if out.returncode != 0:
            errors["cargo metadata"] += 1
            continue
        for p in json.loads(out.stdout)["packages"]:
            found.add(("cargo", folder(repo, os.path.dirname(p["manifest_path"])), p["name"]))
    out = run([oracle, str(repo)])
    for line in out.stdout.decode().splitlines():
        found.add(tuple(line.split("\t")))
    for line in out.stderr.decode().splitlines():
        if line.startswith(("compose-go refused", "decoder refused")):
            errors[line.rsplit(" ", 1)[0]] += 1
    return found, errors, workspaces


def key(c):
    name = c["name"]
    if c["kind"] == "go-main":
        name = ""
    if c["kind"] == "kubernetes-workload" and name:
        parts = name.split("/")
        name = parts[0] + "/" + parts[-1]
    return (c["kind"], c["folder"], name)


totals, partial, differ, candidates, unlined = collections.Counter(), 0, 0, 0, 0
repositories = 0
for line in filter(None, corpus):
    name, commit = line.split("\t")
    repo = work / name.replace("/", "_")
    repo.mkdir(parents=True)
    for args in (["init", "-q"], ["fetch", "-q", "--depth", "1", "https://github.com/" + name, commit],
                 ["checkout", "-q", "FETCH_HEAD"]):
        subprocess.run(["git", "-C", str(repo), *args], check=True)
    section = json.loads(run([binary, "dossier", "-root", str(repo)]).stdout)["sections"][-1]
    report = section["report"]
    listed, errors, workspaces = native(repo)
    # An unknown name compares as blank.
    listed = {(k, f, "" if "${" in n or "{{" in n else n) for k, f, n in listed}
    repositories += 1
    candidates += len(report["candidates"])
    unlined += sum(not c["line"] or not c["path"] for c in report["components"])
    print(name, commit, "candidates=%d" % len(report["candidates"]), "native-errors=%s" % dict(errors))
    for kind in report["kinds"]:
        k = kind["kind"]
        want = {n for n in listed if n[0] == k}
        got = {key(c) for c in report["components"] if c["kind"] == k and c.get("origin") != "vendored"}
        apart = 0
        if k == "npm":
            want = {n for n in want if n[1] in workspaces}
            outside = {g for g in got if g[1] not in workspaces}
            got, apart = got - outside, len(outside)
        totals[k] += len(want)
        partial += kind["partial"]
        state = "partial" if kind["partial"] else "complete"
        missing, extra = sorted(want - got), sorted(got - want)
        if not kind["partial"] and (missing or extra):
            differ += 1
        print("  %-20s %-8s native=%d listed=%d missing=%d extra=%d apart=%d generated=%d vendored=%d unread=%d" % (
            k, state, len(want), len(got), len(missing), len(extra), apart, kind["generated"], kind["vendored"],
            len(kind["unread"])))
        for sign, rows in (("-", missing), ("+", extra)):
            for row in rows[:5]:
                print("    ", sign, row[1], row[2])
print("repositories=%d native=%d %s" % (repositories, sum(totals.values()),
                                        " ".join("%s=%d" % (k, totals[k]) for k in KINDS)))
print("candidates=%d partial=%d/%d differing=%d unlined=%d" % (candidates, partial, repositories * len(KINDS), differ, unlined))
