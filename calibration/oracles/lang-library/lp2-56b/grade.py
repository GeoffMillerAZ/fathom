#!/usr/bin/env python3
"""Grade the Cargo.lock listing against cargo metadata. Run with python3 -I.

fetch CORPUS          shallow-fetch every pinned subject (network)
record CORPUS CARGO   run cargo metadata --locked --all-features and write record.json (network)
grade CORPUS BINARY   compare `BINARY lockfile` with record.json (offline)

CARGO_HOME must be set to an isolated folder for record.
"""
import collections, hashlib, json, os, subprocess, sys, tomllib

HERE = os.path.dirname(os.path.abspath(__file__))
PINS = json.load(open(os.path.join(HERE, "pins.json")))["subjects"]
RECORD = os.path.join(HERE, "record.json")


def folder(corpus, s):
    return os.path.join(corpus, s["name"].split("/")[1])


def run(*args, cwd=None):
    return subprocess.run(args, cwd=cwd, check=True, capture_output=True).stdout


def lock_digest(d):
    with open(os.path.join(d, "Cargo.lock"), "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()


def digest(packages):
    """The digest of a set of (name, version, source class), whatever its order."""
    text = "".join("%s %s %s\n" % p for p in sorted(packages))
    return hashlib.sha256(text.encode()).hexdigest()


def fetch(corpus):
    for s in PINS:
        d = folder(corpus, s)
        run("git", "init", "-q", d)
        run("git", "fetch", "-q", "--depth=1", "https://github.com/" + s["name"], s["commit"], cwd=d)
        run("git", "checkout", "-q", "--detach", "FETCH_HEAD", cwd=d)


def record(corpus, cargo):
    if not os.environ.get("CARGO_HOME"):
        sys.exit("set CARGO_HOME to an isolated folder")
    out = {"cargo": run(cargo, "-V").decode().split()[1], "projects": []}
    for s in PINS:
        d = folder(corpus, s)
        before = lock_digest(d)
        m = json.loads(run(cargo, "metadata", "--locked", "--all-features", "--format-version", "1", cwd=d))
        assert lock_digest(d) == before
        packages = [
            (p["name"], p["version"], p["source"].split("+")[0].replace("sparse", "registry") if p["source"] else "in-tree")
            for p in m["packages"]
        ]
        out["projects"].append({
            "name": s["name"],
            "commit": run("git", "rev-parse", "HEAD", cwd=d).decode().strip(),
            "cargo_lock_sha256": before,
            "members": len(m["workspace_members"]),
            "native": len(packages),
            "set_sha256": digest(packages),
        })
    with open(RECORD, "w") as f:
        json.dump(out, f, indent=1)
        f.write("\n")


def grade(corpus, binary):
    rec = json.load(open(RECORD))
    totals, failures = collections.Counter(), []
    print("cargo", rec["cargo"])
    print("| Project | Commit | Listed | Native | Unused | Two versions | Members | Git | Sets differ |")
    print("|---|---|---|---|---|---|---|---|---|")
    for p in rec["projects"]:
        lock = os.path.join(folder(corpus, p), "Cargo.lock")
        assert lock_digest(folder(corpus, p)) == p["cargo_lock_sha256"], p["name"]
        first = run(binary, "lockfile", lock)
        if run(binary, "lockfile", lock) != first:
            failures.append(p["name"] + ": not byte-stable")
        entries = json.loads(first)["entries"]
        src = open(lock, "rb").read()
        for e in entries:
            table = tomllib.loads(src[e["start_byte"]:e["end_byte"]].decode())
            row = table["package"][0] if "package" in table else table["patch"]["unused"][0]
            if (row["name"], row["version"]) != (e.get("name"), e.get("version")) or src[:e["start_byte"]].count(b"\n") + 1 != e["line"]:
                failures.append("%s: line %d: range or line" % (p["name"], e["line"]))
        mine = collections.Counter(
            (e.get("name"), e.get("version"), e.get("source")) for e in entries if not e["unused_patch"]
        )
        same = sum(mine.values()) == p["native"] and digest(mine.elements()) == p["set_sha256"]
        if not same:
            failures.append("%s: the listing's set differs from cargo's" % p["name"])
        versions = collections.defaultdict(set)
        for name, version, _ in mine:
            versions[name].add(version)
        row = {
            "listed": len(entries), "native": p["native"], "unused": sum(e["unused_patch"] for e in entries),
            "twice": sum(len(v) > 1 for v in versions.values()), "members": p["members"],
            "git": sum(n for k, n in mine.items() if k[2] == "git"), "differs": int(not same),
        }
        totals.update(row)
        print("| %s | `%s` |" % (p["name"], p["commit"][:12]), " | ".join(str(v) for v in row.values()), "|")
    print("| total | |", " | ".join(str(totals[k]) for k in row), "|")
    for need, key, least in (("native", "native", 1000), ("names in two versions", "twice", 20), ("members", "members", 50), ("git sources", "git", 5)):
        if totals[key] < least:
            failures.append("short: %s %d of %d" % (need, totals[key], least))
    if len(rec["projects"]) < 5:
        failures.append("short: projects")
    print("\n".join(failures) if failures else "No failure.")
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    {"fetch": fetch, "record": record, "grade": grade}[sys.argv[1]](*sys.argv[2:])
