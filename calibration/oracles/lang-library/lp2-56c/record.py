#!/usr/bin/env python3
"""Record the native package lists on both sides of the commits pins.json selects. Run with python3 -I.

fetch CORPUS           clone every pinned project without blobs (network)
record CORPUS CARGO    write CORPUS/native/*.json and CORPUS/sides (network for cargo)

CARGO_HOME must be set to an isolated folder for record. This script compares nothing: grade.py does.
"""
import concurrent.futures, json, os, shutil, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
PINS = json.load(open(os.path.join(HERE, "pins.json")))
NAMES = {"npm": ("package-lock.json", "npm-shrinkwrap.json"), "cargo": ("Cargo.lock",)}


def slug(p):
    return p["name"].replace("/", "-")


def git(repo, *args):
    return subprocess.run(("git", "-C", repo) + args, check=True, capture_output=True).stdout


def commits(repo, p):
    specs = [":(glob)**/" + n for n in NAMES[p["ecosystem"]]]
    out = git(repo, "log", "--first-parent", "--diff-merges=first-parent", "--no-patch", "-n", str(PINS["commits"]),
              "--format=%H %P", p["head"], "--", *specs)
    return [line.split()[:2] for line in out.decode().splitlines() if line]


def fetch(corpus):
    for p in PINS["projects"]:
        d = os.path.join(corpus, slug(p))
        if not os.path.isdir(d):
            subprocess.run(["git", "clone", "-q", "--filter=blob:none", "--no-checkout",
                            "https://github.com/%s" % p["name"], d], check=True)


def listed(repo, commit):
    out = git(repo, "ls-tree", "-r", "-z", "--full-tree", commit).decode()
    rows = [r.split("\t", 1) for r in out.split("\0") if r]
    return [path for meta, path in rows if meta.split()[0] in ("100644", "100755")]


def write(repo, commit, paths, into):
    """Write the blobs of paths at commit under into."""
    asked = "".join("%s:%s\n" % (commit, path) for path in paths).encode()
    out = subprocess.run(["git", "-C", repo, "cat-file", "--batch"], input=asked, check=True, capture_output=True).stdout
    at = 0
    for path in paths:
        end = out.index(b"\n", at)
        size = int(out[at:end].split()[2])
        target = os.path.join(into, path)
        os.makedirs(os.path.dirname(target), exist_ok=True)
        with open(target, "wb") as f:
            f.write(out[end + 1:end + 1 + size])
        at = end + 1 + size + 1


def side(repo, p, commit, asked, sides, work):
    """Keep the lockfiles of one commit under sides, and return the native list of each asked lockfile it holds."""
    paths = listed(repo, commit)
    locks = [x for x in paths if os.path.basename(x) in NAMES[p["ecosystem"]] and "node_modules/" not in x]
    keep = os.path.join(sides, commit)
    shutil.rmtree(keep, ignore_errors=True)
    os.makedirs(keep)
    write(repo, commit, locks, keep)
    shutil.rmtree(work, ignore_errors=True)
    os.makedirs(work)
    if p["ecosystem"] == "npm":
        write(repo, commit, locks + [x for x in paths if os.path.basename(x) == "package.json" and "node_modules/" not in x], work)
    else:
        # No .cargo folder: its configuration can name a program for cargo to run.
        archive = subprocess.Popen(["git", "-C", repo, "archive", commit], stdout=subprocess.PIPE)
        subprocess.run(["tar", "-x", "-C", work, "--exclude", ".cargo"], stdin=archive.stdout, check=True)
        assert archive.wait() == 0
    return {lock: native(p, os.path.join(work, os.path.dirname(lock)), lock) for lock in locks if lock in asked}


def native(p, folder, lock):
    try:
        if p["ecosystem"] == "npm":
            out = subprocess.run(["npm", "query", "*", "--package-lock-only", "--offline", "--ignore-scripts", "--json"],
                                 cwd=folder, check=True, capture_output=True, timeout=600).stdout
            # A link has no version of its own: its target has a row.
            return {"packages": [[n["location"], n.get("name", ""), n.get("version", ""), n.get("resolved"), bool(n.get("integrity"))]
                                 for n in json.loads(out) if not n.get("isLink")]}
        cargo = os.environ["CARGO"]
        out = subprocess.run([cargo, "metadata", "--locked", "--all-features", "--format-version", "1"],
                             cwd=folder, check=True, capture_output=True, timeout=900).stdout
        return {"packages": [["", n["name"], n["version"], n["source"], None] for n in json.loads(out)["packages"]]}
    except subprocess.CalledProcessError as e:
        lines = [x for x in e.stderr.decode(errors="replace").splitlines() if x.startswith(("error", "npm error"))]
        return {"failed": lines[:3]}


def record_project(corpus, p):
    repo = os.path.join(corpus, slug(p))
    sides, work = os.path.join(corpus, "sides", slug(p)), os.path.join(corpus, "work", slug(p))
    rows = []
    for n, (commit, parent) in enumerate(commits(repo, p)):
        # Only a lockfile the commit changes is compared, and a project may hold many as test data.
        differ = git(repo, "diff-tree", "-r", "-z", "--name-only", "--no-renames", parent, commit).decode().split("\0")
        asked = {x for x in differ if os.path.basename(x) in NAMES[p["ecosystem"]]}
        old, new = (side(repo, p, c, asked, sides, work) for c in (parent, commit))
        rows.append({"commit": commit, "parent": parent, "old": old, "new": new})
        print(p["name"], n + 1, commit[:12], flush=True)
    with open(os.path.join(corpus, "native", slug(p) + ".json"), "w") as f:
        json.dump(rows, f)


def record(corpus, cargo):
    if not os.environ.get("CARGO_HOME"):
        sys.exit("set CARGO_HOME to an isolated folder")
    os.environ["CARGO"] = os.path.abspath(cargo)
    os.environ["PATH"] = os.path.dirname(os.environ["CARGO"]) + os.pathsep + os.environ["PATH"]
    os.makedirs(os.path.join(corpus, "native"), exist_ok=True)
    with concurrent.futures.ThreadPoolExecutor(4) as pool:
        for done in pool.map(lambda p: record_project(corpus, p), PINS["projects"]):
            pass


if __name__ == "__main__":
    {"fetch": fetch, "record": record}[sys.argv[1]](*map(os.path.abspath, sys.argv[2:]))
