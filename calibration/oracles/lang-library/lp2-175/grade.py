"""Grade the manifest links of `fathom-lang links` against tsc and npm.

Usage: python3 -I grade.py FATHOM_LANG NODE_MODULES OUT.json CHECKOUT...
NODE_MODULES holds typescript. Each checkout is a throwaway copy at a pinned
commit. No project script is run. npm reads a copy that holds only the
package.json files, with no dependencies. The rename cases run on a smaller
copy: the manifests, the ignore files and each file in a folder that holds a
target, emptied unless the family reads it. Its missing rows must equal those
of the full checkout. They move one file at a time and put it back. A finished
case is kept in OUT.json.
"""

import collections, concurrent.futures, json, os, random, shutil, subprocess, sys

fathom, modules, out = sys.argv[1], os.path.abspath(sys.argv[2]), sys.argv[3]
checkouts = [os.path.realpath(c) for c in sys.argv[4:]]
here = os.path.dirname(os.path.abspath(__file__))
tsc = os.path.join(modules, "typescript", "bin", "tsc")
env = {"PATH": os.environ["PATH"], "HOME": os.path.dirname(os.path.abspath(out))}
done = json.load(open(out)) if os.path.exists(out) else {"graded": {}, "renames": {}}
# The exact-file suffixes that Node and tsc try.
SUFFIXES = ["", ".js", ".json", ".node", ".d.ts", ".ts", "/index.js", "/index.json", "/index.node", "/index.d.ts", "/index.ts"]


def save():
    with open(out + ".tmp", "w") as f:
        json.dump(done, f, indent=1, sort_keys=True)
    os.replace(out + ".tmp", out)


def links(root):
    p = subprocess.run([fathom, "links", "-family", "manifest", "-root", root], capture_output=True, timeout=600)
    return json.loads(p.stdout)["links"]


def inside(root, base, name):
    return os.path.relpath(os.path.normpath(os.path.join(root, base, name)), root)


def show(root, config):
    p = subprocess.run(["node", tsc, "--showConfig", "-p", os.path.join(root, config)],
                       capture_output=True, timeout=120, env=env, cwd=root)
    try:
        return config, json.loads(p.stdout)
    except ValueError:
        return config, None


def tracked(root):
    p = subprocess.run(["git", "-C", root, "ls-files", "-z"], capture_output=True, check=True)
    return sorted(f for f in p.stdout.decode().split("\0") if f)


def is_config(name):
    base = os.path.basename(name)
    return base.startswith("tsconfig") and base.endswith(".json")


def copy_tree(root, to, keep):
    """Copy every tracked path for which keep gives bytes."""
    shutil.rmtree(to, ignore_errors=True)
    for name in tracked(root):
        source, target = os.path.join(root, name), os.path.join(to, name)
        if os.path.islink(source):
            continue
        data = keep(name, source)
        if data is not None:
            os.makedirs(os.path.dirname(target), exist_ok=True)
            with open(target, "wb") as f:
                f.write(data)


def stripped(name, source):
    if os.path.basename(name) != "package.json":
        return None
    try:
        doc = json.load(open(source, encoding="utf-8"))
    except ValueError:
        return None
    for key in ("dependencies", "devDependencies", "peerDependencies", "optionalDependencies", "overrides", "resolutions", "scripts"):
        doc.pop(key, None)
    return json.dumps(doc).encode()


def slim(root):
    """The manifests, the ignore files and each file beside a target."""
    graded = done["graded"][os.path.basename(root)]
    held = {os.path.dirname(t) for t in graded["cases"]} | {os.path.dirname(r[2]) for r in graded["missing"]}

    def keep(name, source):
        if os.path.basename(name) in ("package.json", ".gitignore", ".gitmodules") or is_config(name):
            return open(source, "rb").read()
        return b"" if os.path.dirname(name) in held else None

    return keep


def workspaces(root):
    """The package.json of each workspace that npm finds, or None."""
    copy = os.path.join(os.path.dirname(os.path.abspath(out)), "npm-" + os.path.basename(root))
    copy_tree(root, copy, stripped)
    flags = ["--ignore-scripts", "--offline", "--no-audit", "--no-fund"]
    for args in (["install", "--package-lock-only"], ["query", ".workspace", "--package-lock-only"]):
        q = subprocess.run(["npm", *args, *flags], capture_output=True, timeout=600, env=env, cwd=copy)
        if q.returncode:
            return None
    return {os.path.join(w["location"], "package.json") for w in json.loads(q.stdout)}


def grade(root):
    rows = links(root)
    by = collections.defaultdict(list)
    for r in rows:
        by[r["from"]["path"]].append(r)
    configs = [p for p in tracked(root) if is_config(p)]
    with concurrent.futures.ThreadPoolExecutor(3) as pool:
        shown = dict(pool.map(lambda c: show(root, c), configs))
    ok = [c for c in configs if shown[c] is not None]
    chains = json.loads(subprocess.run(["node", os.path.join(here, "extends.js"), os.path.join(modules, "typescript"), root, *ok],
                                       capture_output=True, check=True, timeout=600, env=env).stdout)
    linked = lambda c, edge: {r["to"]["path"] for r in by[c] if r["edge"] == edge and r["status"] == "linked"}
    counts, wrong, unread = collections.Counter(), [], collections.Counter()
    counts["configs_read"], counts["configs_refused"] = len(ok), len(configs) - len(ok)
    for c in ok:
        base, cfg = os.path.dirname(c), shown[c]
        # extends: the closure of the linked rows is the chain tsc reads.
        seen, todo = set(), [c]
        while todo:
            for t in linked(todo.pop(), "extends"):
                if t not in seen:
                    seen.add(t)
                    todo.append(t)
        chain = set(chains[c])
        counts["native_extends"] += len(chain)
        counts["extends_equal"] += len(seen & chain)
        counts["extends_not_linked"] += len(chain - seen)
        wrong += [(c, "extends", t) for t in sorted(seen - chain)]
        refs = set()
        for ref in cfg.get("references", []):
            t = inside(root, base, ref["path"])
            refs.add(t if t.endswith(".json") else os.path.join(t, "tsconfig.json"))
        counts["native_references"] += len(refs)
        counts["references_equal"] += len(refs & linked(c, "references"))
        wrong += [(c, "references", t) for t in sorted(linked(c, "references") - refs)]
        files = {inside(root, base, f) for f in cfg.get("files", [])}
        mine = linked(c, "files")
        counts["native_files_written"] += len(mine & files)
        wrong += [(c, "files", t) for t in sorted(mine - files)]
    native = workspaces(root)
    if native is None:
        counts["npm_refused"] = 1
    else:
        mine = linked("package.json", "workspaces")
        counts["native_workspaces"] = len(native)
        counts["workspaces_equal"] = len(native & mine)
        counts["workspaces_not_linked"] = len(native - mine)
        wrong += [("package.json", "workspaces", t) for t in sorted(mine - native)]
    false_missing = []
    for r in rows:
        counts["rows_" + r["status"]] += 1
        if r["status"] == "linked" and not os.path.isfile(os.path.join(root, r["to"]["path"])):
            wrong.append((r["from"]["path"], r["edge"], r["to"]["path"]))
        if r["status"] == "unknown":
            unread[r["reason"]] += 1
        if r["status"] == "missing":
            target = os.path.join(root, r["target"]["path"])
            if any(os.path.isfile(target + s) for s in SUFFIXES):
                false_missing.append((r["from"]["path"], r["edge"], r["target"]["path"]))
    cases = collections.defaultdict(list)
    for r in rows:
        if r["status"] == "linked":
            cases[r["to"]["path"]].append((r["from"]["path"], r["line"], r["edge"]))
    return {"counts": counts, "unknown": unread, "wrong": wrong, "false_missing": false_missing,
            "missing": sorted((r["from"]["path"], r["edge"], r["target"]["path"]) for r in rows if r["status"] == "missing"),
            "cases": cases}


def literal(root, source, line, edge, target):
    """A row is literal when the line names the file, so a move breaks it.
    A wildcard export or workspace only selects fewer files."""
    text = open(os.path.join(root, source), encoding="utf-8").read().split("\n")[line - 1]
    return "*" not in text


for root in checkouts:
    name = os.path.basename(root)
    if name not in done["graded"]:
        done["graded"][name] = grade(root)
        save()
population = []
for root in checkouts:
    for target, refs in sorted(done["graded"][os.path.basename(root)]["cases"].items()):
        # A file that names itself takes its own row away when it moves.
        refs = [r for r in refs if r[0] != target and literal(root, r[0], r[1], r[2], target)]
        if refs:
            population.append((os.path.basename(root), target, root, refs))
copied = set()
for name, target, root, refs in random.Random(175).sample(population, min(50, len(population))):
    case = name + " " + target
    if case in done["renames"]:
        continue
    copy = os.path.join(os.path.dirname(os.path.abspath(out)), "slim-" + name)
    if name not in copied:
        copy_tree(root, copy, slim(root))
        now = {(r["from"]["path"], r["line"], r["edge"]) for r in links(copy) if r["status"] == "missing"}
        full = {(r["from"]["path"], r["line"], r["edge"]) for r in links(root) if r["status"] == "missing"}
        assert now == full, ("the copy differs", name, now ^ full)
        copied.add(name)
    path = os.path.join(copy, target)
    os.rename(path, path + ".renamed")
    try:
        now = {(r["from"]["path"], r["line"], r["edge"]) for r in links(copy) if r["status"] == "missing"}
    finally:
        os.rename(path + ".renamed", path)
    done["renames"][case] = all(tuple(r) in now for r in refs)
    save()

total = collections.Counter()
for g in done["graded"].values():
    total.update(g["counts"])
print(json.dumps({"total": total,
                  "projects": {k: {"counts": v["counts"], "unknown": v["unknown"]} for k, v in done["graded"].items()},
                  "wrong": {k: v["wrong"] for k, v in done["graded"].items()},
                  "false_missing": {k: v["false_missing"] for k, v in done["graded"].items()},
                  "missing": {k: v["missing"] for k, v in done["graded"].items()},
                  "rename_population": len(population), "renames": len(done["renames"]),
                  "renames_missing": sum(done["renames"].values()),
                  "renames_missed": sorted(k for k, v in done["renames"].items() if not v)}, indent=1, sort_keys=True))
