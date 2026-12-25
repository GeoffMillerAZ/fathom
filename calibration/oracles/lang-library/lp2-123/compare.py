#!/usr/bin/env python3
"""Compare `deps -tree` before LP2-123, at its commit and at a later commit.

Run from the repository root: python3 -I calibration/oracles/lang-library/lp2-123/compare.py [HEAD]
It builds three binaries and fetches the pinned projects into a temporary folder
that it removes at the end.
It runs no code of those projects. It prints counts, paths and positions only.
"""
import fnmatch, json, pathlib, posixpath, re, shutil, subprocess, sys, tempfile

ROW = "a1e3a3c8a"
PROJECTS = [
    ("expressjs/express", "43fca52d28a422c8be48fd489cbd4f2d6152bab6"),
    ("Leaflet/Leaflet", "ca31671f7cafa0edc1ec60619fc52ee15d65de2d"),
    ("fastify/fastify", "683453c4734ec0e15e11de66d1ce659a232a9776"),
    ("11ty/eleventy", "bf162512231ba72507d4bc23c77dbe04225af98f"),
]
TYPES = re.compile(r'"types"(\s*):(\s*)\[[^\]]*\]')


def run(*args, **kw):
    return subprocess.run(args, check=True, capture_output=True, **kw).stdout


def read(binary, tree, work):
    out = run(binary, "deps", "-tree", "-root", str(tree), "-companion", str(work / "companion.json"))
    return {f["path"]: f for f in json.loads(out)["files"]}


def arcs(files):
    return {(f["path"], e["kind"], e["line"], e["to"], e["resolution"])
            for f in files.values() for e in f["edges"] if e["resolution"] in ("file", "directory")}


def builtin_only(f):
    """Every stop of the file is an unpinned arc, and every such arc is a Node built-in."""
    return (all(u["code"] == "external-unpinned" for u in f["unknowns"])
            and all(e["to"].startswith("node:") for e in f["edges"]
                    if e["resolution"] == "external" and not e["version"]))


def leaves(value):
    """The target strings of one exports entry, under any condition."""
    if isinstance(value, str):
        yield value
    for inner in value.values() if isinstance(value, dict) else ():
        yield from leaves(inner)


def self_reference(tree, source, spec, to):
    """spec is the name of a package above source, and its exports name to."""
    for base in pathlib.PurePosixPath(source).parents:
        manifest = tree / base / "package.json"
        if not manifest.is_file():
            continue
        package = json.loads(manifest.read_text())
        name, exports = package.get("name"), package.get("exports")
        if name and isinstance(exports, dict) and (spec == name or spec.startswith(name + "/")):
            targets = leaves(exports.get("." + spec[len(name):]))
            return to in {posixpath.normpath(posixpath.join(str(base), t)) for t in targets}
    return False


def workspace_member(tree, source, to):
    """A package.json above source lists the folder of to in its workspaces."""
    for base in pathlib.PurePosixPath(source).parents:
        manifest = tree / base / "package.json"
        if manifest.is_file():
            for member in json.loads(manifest.read_text()).get("workspaces", []):
                if fnmatch.fnmatch(posixpath.dirname(to), posixpath.normpath(posixpath.join(str(base), member))):
                    return True
    return False


def confirmed(tree, arc):
    """The tree itself supports the arc. No reader code is used. A config
    reference goes to a manifest or lockfile of a folder above the file, or to
    the manifest of a workspace member listed by one of those folders. An
    import line writes a relative path or the package's own exported name."""
    source, kind, line, to, resolution = arc
    if resolution != "file" or not (tree / to).is_file():
        return False
    if kind == "config-ref":
        above = pathlib.PurePosixPath(to).parent in pathlib.PurePosixPath(source).parents
        return (posixpath.basename(to) in ("package.json", "package-lock.json") and above
                or posixpath.basename(to) == "package.json" and workspace_member(tree, source, to))
    text = (tree / source).read_text(errors="replace").split("\n")
    for spec in re.findall(r"""["']([^"'\n]+)["']""", text[line - 1] if line else ""):
        if not spec.startswith("."):
            if self_reference(tree, source, spec, to):
                return True
            continue
        base = posixpath.normpath(posixpath.join(posixpath.dirname(source), spec))
        stem = re.sub(r"\.[cm]?jsx?$", "", base)
        names = [base] + [b + x for b in (base, stem, posixpath.join(base, "index"))
                          for x in (".js", ".mjs", ".cjs", ".json", ".ts", ".tsx", ".d.ts")]
        if to in names:
            return True
    return False


def main():
    with tempfile.TemporaryDirectory(prefix="lp2-123-") as folder:
        compare(sys.argv[1] if len(sys.argv) > 1 else "HEAD", pathlib.Path(folder))


def compare(head, work):
    binaries = {}
    for name, rev in (("parent", ROW + "^"), ("row", ROW), ("head", head)):
        source = work / ("src-" + name)
        source.mkdir()
        run("tar", "-x", "-C", str(source), input=run("git", "archive", rev))
        binaries[name] = str(work / ("fathom-lang-" + name))
        run("go", "build", "-o", binaries[name], "./cmd/fathom-lang", cwd=source)
        print(name, run("git", "rev-parse", rev).decode().strip())

    passed = True
    for project, commit in PROJECTS:
        tree = work / "tree" / project.split("/")[1]
        tree.mkdir(parents=True)
        run("git", "-C", str(tree), "init", "-q")
        run("git", "-C", str(tree), "fetch", "-q", "--depth", "1", "https://github.com/" + project, commit)
        run("git", "-C", str(tree), "checkout", "-q", "FETCH_HEAD")
        got = {name: read(binary, tree, work) for name, binary in binaries.items()}

        # The parent once more, with every types list emptied. A stop that
        # goes away here was a package types stop.
        emptied = work / "emptied" / tree.name
        shutil.copytree(tree, emptied, symlinks=True, ignore=shutil.ignore_patterns(".git"))
        configs = sorted(p for pattern in ("tsconfig*.json", "jsconfig*.json") for p in emptied.rglob(pattern)
                         if p.is_file() and not p.is_symlink())
        for config in configs:
            config.write_text(TYPES.sub(r'"types"\1:\2[]', config.read_text()))
        got["emptied"] = read(binaries["parent"], emptied, work)

        script = [p for p, f in got["parent"].items() if f["dialect"] in ("javascript", "typescript")]
        parent, row, now = arcs(got["parent"]), arcs(got["row"]), arcs(got["head"])
        lost, added = parent - row, row - parent
        wrong = added - arcs(got["emptied"])
        other = sorted(a for a in added if not confirmed(tree, a))
        later_lost, later_added = row - now, now - row
        later_script = {a for a in later_lost | later_added if a[0] in script}
        freed = [p for p in script if not got["parent"][p]["complete"] and builtin_only(got["emptied"][p])]
        builtin = [p for p in script if not got["parent"][p]["complete"] and builtin_only(got["parent"][p])]
        still = sorted(p for p in freed if not got["head"][p]["complete"])
        gained = [p for p in script if not got["parent"][p]["complete"] and got["head"][p]["complete"]]
        unexplained = sorted(set(gained) - set(freed))
        regressed = sorted(p for p in script if got["parent"][p]["complete"] and not got["head"][p]["complete"])

        print(f"\n{project} {commit}")
        for label, value in (
                ("files read", len(got["head"])), ("JavaScript and TypeScript files", len(script)),
                ("complete before", sum(got["parent"][p]["complete"] for p in script)),
                ("complete today", sum(got["head"][p]["complete"] for p in script)),
                ("built-ins the only stop", len(builtin)), ("built-ins and types the only stops", len(freed)),
                ("of those, incomplete today", len(still)), ("other files that became complete", len(unexplained)),
                ("files that stopped being complete", len(regressed)),
                ("tree arcs before", len(parent)), ("tree arcs at the row", len(row)), ("tree arcs today", len(now)),
                ("row: arcs lost", len(lost)), ("row: arcs added", len(added)),
                ("row: added arcs the emptied parent lacks", len(wrong)),
                ("row: added arcs the tree does not confirm", len(other)),
                ("later rows: arcs lost", len(later_lost)), ("later rows: arcs added", len(later_added)),
                ("later rows: JavaScript and TypeScript arcs changed", len(later_script))):
            print(f"  {label}: {value}")
        for label, items in (("lost", sorted(lost)), ("wrong", sorted(wrong)), ("unconfirmed", other), ("still", still),
                             ("unexplained", unexplained), ("regressed", regressed),
                             ("later lost", sorted(later_lost))):
            for item in items[:20]:
                print(f"  {label} {item}")
        for suffix in sorted({pathlib.PurePosixPath(a[0]).suffix for a in later_added}):
            print(f"  later added from {suffix or 'no suffix'}: "
                  f"{sum(pathlib.PurePosixPath(a[0]).suffix == suffix for a in later_added)}")
        passed = passed and not (lost or wrong or other or still or unexplained or regressed or later_lost or later_script)
    print("\nPASS" if passed else "\nMISS")


if __name__ == "__main__":
    main()
