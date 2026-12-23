#!/usr/bin/env python3
"""Record the licence fields that `cargo metadata` and `npm query` print.

Usage: record.py CARGO_BIN_DIR NEW_WORK_DIR OUT.json [TREE]
Without TREE the projects of pins.json are fetched into NEW_WORK_DIR. The record then holds written values
and local paths, so it stays out of the repository. With TREE, a folder with a cargo and an npm folder, only
that tree is recorded, with paths relative to the record. npm runs offline with scripts off. cargo gets its
own CARGO_HOME and needs the network only for a project's dependencies.
"""
import json
import os
import subprocess
import sys
import tempfile

PINS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "pins.json")


def run(args, cwd, env=None):
    return subprocess.run(args, cwd=cwd, env=env, check=True, capture_output=True).stdout


def native(found):
    out = {}
    if found.get("license") is not None:
        out["license"] = found["license"]
    if found.get("licenses") is not None:
        out["licenses"] = True
    if found.get("license_file") is not None:
        out["license_file"] = True
    return out


def query(folder, selector, *flags):
    return json.loads(run(["npm", "query", selector, "--offline", "--ignore-scripts", "--json", *flags], folder))


def npm(root, work, files, subject):
    manifests, locks, refused = {}, {}, 0
    for rel in files:
        base = os.path.basename(rel)
        if base == "package.json":
            # A copy alone in a folder, so npm reads this manifest and not the workspace around it.
            alone = tempfile.mkdtemp(dir=work)
            with open(os.path.join(root, rel), "rb") as src, open(os.path.join(alone, base), "wb") as dst:
                dst.write(src.read())
            try:
                manifests[rel] = native(query(alone, ":root")[0])
            except (subprocess.CalledProcessError, IndexError):
                refused += 1
        elif base == "package-lock.json":
            try:
                found = query(os.path.join(root, os.path.dirname(rel) or "."), "*", "--package-lock-only")
            except subprocess.CalledProcessError:
                refused += 1
                continue
            locks[rel] = {n["location"]: native(n) for n in found}
            # npm prints one node for a link and its target, so the link takes what was printed for the target.
            with open(os.path.join(root, rel), "rb") as f:
                try:
                    listed = json.load(f).get("packages", {})
                except ValueError:
                    continue
            for location, entry in listed.items():
                if entry.get("link") and location not in locks[rel] and entry.get("resolved") in locks[rel]:
                    locks[rel][location] = locks[rel][entry["resolved"]]
    subject.update(trees=[{"root": root, "manifests": manifests}], single={}, locks=locks, refused=refused)


def cargo(bin_dir, root, work, subject, *flags):
    env = dict(os.environ, CARGO_HOME=os.path.join(work, "cargo-home"), RUSTC=os.path.join(bin_dir, "rustc"))
    meta = json.loads(run([os.path.join(bin_dir, "cargo"), "metadata", "--format-version", "1", "--all-features", *flags], root, env))
    trees, single = {root: {}}, {}
    for p in meta["packages"]:
        path = os.path.realpath(p["manifest_path"])
        found = native(p)
        if path.startswith(root + os.sep):
            trees[root][os.path.relpath(path, root)] = found
        elif p["source"] and p["source"].startswith("git+"):
            base = os.path.dirname(path)
            while not os.path.exists(os.path.join(base, ".git")):
                base = os.path.dirname(base)
            trees.setdefault(base, {})[os.path.relpath(path, base)] = found
        else:
            single[path] = found
    subject.update(trees=[{"root": r, "manifests": m} for r, m in sorted(trees.items())], single=single, locks={}, refused=0)


def main(bin_dir, work, out, tree=None):
    bin_dir, work = os.path.realpath(bin_dir), os.path.realpath(work)
    os.makedirs(work, exist_ok=True)
    subjects = []
    if tree:
        tree = os.path.realpath(tree)
        for ecosystem in ("cargo", "npm"):
            root = os.path.join(tree, ecosystem)
            files = sorted(os.path.relpath(os.path.join(d, f), root) for d, _, fs in os.walk(root) for f in fs)
            subject = {"ecosystem": ecosystem, "name": "fixtures"}
            if ecosystem == "npm":
                npm(root, work, files, subject)
            else:
                cargo(bin_dir, root, work, subject, "--offline", "--no-deps")
            for t in subject["trees"]:
                t["root"] = os.path.relpath(t["root"], os.path.dirname(os.path.realpath(out)))
            subjects.append(subject)
    else:
        for pin in json.load(open(PINS))["subjects"]:
            root = os.path.join(work, pin["name"].replace("/", "-"))
            if not os.path.exists(root):
                os.makedirs(root)
                run(["git", "init", "-q"], root)
                run(["git", "fetch", "-q", "--depth", "1", "https://github.com/" + pin["name"], pin["commit"]], root)
                run(["git", "checkout", "-q", "FETCH_HEAD"], root)
            subject = dict(pin)
            if pin["ecosystem"] == "npm":
                files = run(["git", "ls-files", "-z"], root).decode().split("\0")
                npm(root, work, sorted(f for f in files if "node_modules/" not in f), subject)
            else:
                cargo(bin_dir, root, work, subject, "--locked")
            subjects.append(subject)
            print(pin["name"], sum(len(t["manifests"]) for t in subject["trees"]) + len(subject["single"]),
                  sum(map(len, subject["locks"].values())), subject["refused"], flush=True)
    with open(out, "w") as f:
        json.dump({"subjects": subjects}, f, indent=1, sort_keys=True)
        f.write("\n")


if __name__ == "__main__":
    main(*sys.argv[1:])
