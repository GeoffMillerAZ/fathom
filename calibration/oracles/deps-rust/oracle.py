#!/usr/bin/env python3
"""LX-14 native oracles for the Rust dependency reader (opt-in, never run by the library).

O1 (pins): `cargo metadata --format-version 1 --locked --offline --all-features` after
`cargo fetch --locked`, both in a scratch copy with an isolated CARGO_HOME. The lock's
sha256 is checked before and after. It gives each dependency key's resolved package
and version.

O2 (module files, ruling D3): `rustc --emit=dep-info` per crate root that cargo metadata
(`--no-deps`) names, with no build script and no externs, run twice and unioned: once
plain, once with `--cfg test` and every feature of the package. dep-info is written
after expansion even when extern paths fail to resolve. It gives each crate's module
file set, never the reader's rules (T6).

Usage:
  RUSTUP_TOOLCHAIN=1.98.1 oracle.py metadata <subject-copy> <out.json> [--no-deps]
  RUSTUP_TOOLCHAIN=1.98.1 oracle.py depinfo <subject-copy> <metadata-no-deps.json> <out.json>
  oracle.py grade <reader.jsonl> <subject-name> <depinfo.json> [<metadata.json>]

The reader JSONL holds one {"repo": name, "f": FileDeps} per line.
"""
import hashlib
import json
import os
import subprocess
import sys
import tempfile


def sha(path):
    try:
        with open(path, "rb") as f:
            return hashlib.sha256(f.read()).hexdigest()
    except FileNotFoundError:
        return ""


def metadata(subject, out, no_deps):
    if os.environ.get("RUSTUP_TOOLCHAIN") != "1.98.1":
        sys.exit("set RUSTUP_TOOLCHAIN=1.98.1")
    lock = os.path.join(subject, "Cargo.lock")
    before = sha(lock)
    cmd = ["cargo", "metadata", "--format-version", "1", "--offline"]
    if no_deps:
        cmd.append("--no-deps")
    else:
        subprocess.run(["cargo", "fetch", "--locked"], cwd=subject, check=True)
        cmd += ["--locked", "--all-features"]
    res = subprocess.run(cmd, cwd=subject, check=True, capture_output=True)
    if sha(lock) != before:
        sys.exit("Cargo.lock changed")
    with open(out, "wb") as f:
        f.write(res.stdout)


def parse_depinfo(path, subject):
    files = set()
    with open(path) as f:
        for line in f:
            line = line.rstrip("\n")
            if not line or line.startswith("#") or ": " not in line and not line.endswith(":"):
                continue
            target, _, rest = line.partition(":")
            if rest.strip():
                continue
            rel = os.path.relpath(os.path.join(subject, target), subject)
            if rel.endswith(".rs") and not rel.startswith(".."):
                files.add(rel.replace(os.sep, "/"))
    return files


def depinfo(subject, meta_path, out):
    if os.environ.get("RUSTUP_TOOLCHAIN") != "1.98.1":
        sys.exit("set RUSTUP_TOOLCHAIN=1.98.1")
    meta = json.load(open(meta_path))
    crates = {}
    with tempfile.TemporaryDirectory() as tmp:
        for pkg in sorted(meta["packages"], key=lambda p: p["id"]):
            features = sorted(pkg.get("features", {}))
            for t in sorted(pkg["targets"], key=lambda t: t["src_path"]):
                if "custom-build" in t["kind"]:
                    continue
                root = os.path.relpath(t["src_path"], subject).replace(os.sep, "/")
                union = set()
                for extra in ([], ["--cfg", "test"] + sum((["--cfg", 'feature="%s"' % x] for x in features), [])):
                    d = os.path.join(tmp, "out.d")
                    if os.path.exists(d):
                        os.remove(d)
                    crate_type = "proc-macro" if "proc-macro" in t["kind"] else ("lib" if "lib" in t["kind"] else "bin")
                    cmd = ["rustc", "--edition", t["edition"], "--crate-type", crate_type,
                           "--crate-name", t["name"].replace("-", "_"), "--emit=dep-info=" + d] + extra + [root]
                    subprocess.run(cmd, cwd=subject, capture_output=True)
                    if os.path.exists(d):
                        union |= parse_depinfo(d, subject)
                crates[root] = sorted(union)
    json.dump({"crates": crates}, open(out, "w"), indent=1, sort_keys=True)


def grade(reader, subject, depinfo_path, meta_path=None):
    rows = [json.loads(l) for l in open(reader) if json.loads(l)["repo"] == subject]
    crates = json.load(open(depinfo_path))["crates"]
    sets = {root: set(files) for root, files in crates.items()}
    report = {"subject": subject, "files": len(rows), "complete": 0, "complete_with_edges": 0,
              "mod_edges_complete": 0, "mod_edges_complete_wrong": [], "mod_edges_complete_outside_cfg": [],
              "mod_edges_all": 0, "mod_edges_all_wrong": [], "pins_checked": 0, "pins_wrong": [], "pins_unmatched": []}
    for r in rows:
        f = r["f"]
        if f["complete"]:
            report["complete"] += 1
            if f["edges"]:
                report["complete_with_edges"] += 1
        home = [root for root, s in sets.items() if f["path"] in s]
        for e in f["edges"]:
            if e["resolution"] != "file" or e["kind"] != "import" or e["raw"] in ("crate", "super"):
                continue
            # A `mod` edge's target lives in a crate that holds its source.
            if not home:
                continue
            same = any(e["to"] in sets[root] for root in home)
            if not same and e["to"] in sets:
                # Another crate's root: a member or path dependency (E5, E6).
                report.setdefault("crate_edges", 0)
                report["crate_edges"] += 1
                continue
            report["mod_edges_all"] += 1
            if f["complete"]:
                report["mod_edges_complete"] += 1
            if not same:
                anywhere = any(e["to"] in s for s in sets.values())
                item = "%s:%d -> %s" % (f["path"], e["line"], e["to"])
                if anywhere:
                    report["mod_edges_all_wrong"].append(item)
                    if f["complete"]:
                        report["mod_edges_complete_wrong"].append(item)
                elif f["complete"]:
                    report["mod_edges_complete_outside_cfg"].append(item)
    if meta_path:
        meta = json.load(open(meta_path))
        pkgs = {p["id"]: p for p in meta["packages"]}
        nodes = {n["id"]: n for n in meta["resolve"]["nodes"]}
        root_dir = os.path.dirname(meta["workspace_root"] + "/")
        by_dir = {}
        for p in meta["packages"]:
            d = os.path.relpath(os.path.dirname(p["manifest_path"]), meta["workspace_root"]).replace(os.sep, "/")
            if not d.startswith(".."):
                by_dir[d] = p["id"]
        for r in rows:
            f = r["f"]
            dirs = sorted((d for d in by_dir if d == "." or f["path"].startswith(d + "/")), key=len)
            if not dirs:
                continue
            node = nodes.get(by_dir[dirs[-1]])
            for e in f["edges"]:
                if e["resolution"] != "external" or not e["version"]:
                    continue
                report["pins_checked"] += 1
                match = [d for d in node["deps"] if d["name"] == e["raw"]]
                if len(match) != 1:
                    report["pins_unmatched"].append("%s:%d %s" % (f["path"], e["line"], e["raw"]))
                    continue
                p = pkgs[match[0]["pkg"]]
                if "cargo:" + p["name"] != e["to"] or p["version"] != e["version"]:
                    report["pins_wrong"].append("%s:%d %s %s@%s, cargo %s@%s" % (
                        f["path"], e["line"], e["raw"], e["to"], e["version"], p["name"], p["version"]))
    json.dump(report, sys.stdout, indent=1, sort_keys=True)
    print()


if __name__ == "__main__":
    a = sys.argv[1:]
    if a[0] == "metadata":
        metadata(a[1], a[2], "--no-deps" in a)
    elif a[0] == "depinfo":
        depinfo(a[1], a[2], a[3])
    elif a[0] == "grade":
        grade(a[1], a[2], a[3], a[4] if len(a) > 4 else None)
    else:
        sys.exit(__doc__)
