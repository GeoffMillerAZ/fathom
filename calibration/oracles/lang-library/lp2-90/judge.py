#!/usr/bin/env python3
"""Judges `fathom-lang deps` against go list, npm ls and the Python import system. No project code runs.

Run as `python3 -I judge.py go|npm|python BIN TREE SCRATCH`. BIN is fathom-lang. It prints one JSON line of counts
and the positions of wrong definite answers.
"""
import ast, json, os, subprocess, sys
from importlib.machinery import PathFinder

kind, binary, tree, scratch = sys.argv[1:5]
tree = os.path.realpath(tree)


def run(args, **kw):
    return subprocess.run(args, capture_output=True, text=True, **kw).stdout


def reading():
    trust = {"go": [], "npm": [], "python": ["-trust-unmeasured", "python"]}[kind]
    out = run([binary, "deps", "-tree", "-root", tree, "-companion", os.path.join(scratch, "companion.json")] + trust)
    return json.loads(out)["files"]


def imports(f):
    return [e for e in f["edges"] if e["kind"] == "import" and not e.get("implied")]


counts = {"files": 0, "compared": 0, "definite": 0, "imports": 0, "unjudged": 0}
wrong = []


def check(ok, f, e):
    counts["compared"] += 1
    if not ok:
        wrong.append([f["path"], e["line"], e["raw"], e["to"], e["version"]])


def go():
    env = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0", GOWORK="off")
    text, at, listed = run(["go", "list", "-e", "-deps", "-test", "-json", "./..."], cwd=tree, env=env), 0, []
    decoder = json.JSONDecoder()
    while text[at:].strip():
        value, at = decoder.raw_decode(text, at + len(text[at:]) - len(text[at:].lstrip()))
        listed.append(value)
    packages = {p["ImportPath"]: p for p in listed}
    owner = {}
    for p in listed:
        if " " in p["ImportPath"] or not p.get("Dir", "").startswith(tree):
            continue
        for key in ("GoFiles", "TestGoFiles", "XTestGoFiles"):
            for name in p.get(key, []):
                owner[os.path.relpath(os.path.join(p["Dir"], name), tree)] = p
    for f in reading():
        p = owner.get(f["path"])
        if f["dialect"] != "go" or p is None or f["path"].startswith("vendor/"):
            continue
        counts["files"] += 1
        unknown = {u["raw"] for u in f["unknowns"]}
        raws = {e["raw"] for e in imports(f)} | {r for r in unknown if r and not r.endswith(".go") and r != "vendor"}
        counts["imports"] += len(raws)
        definite = set()
        for e in imports(f):
            if e["resolution"] == "unknown" or e["resolution"] == "external" and not e["version"] or e["raw"] in unknown:
                continue
            definite.add(e["raw"])
            path = p.get("ImportMap", {}).get(e["raw"], e["raw"])
            q = packages.get(path)
            if q is None:
                counts["unjudged"] += 1
            elif e["resolution"] == "runtime":
                check(q.get("Standard", False), f, e)
            elif e["resolution"] == "external":
                m = q.get("Module", {})
                check(e["to"] == "go:%s+%s" % (m.get("Path"), e["raw"]) and e["version"] == m.get("Version"), f, e)
            else:
                check(os.path.relpath(q["Dir"], tree) == e["to"], f, e)
        counts["definite"] += len(definite)


def npm():
    lists = {}

    def listing(folder):
        out = run(["npm", "ls", "--json", "--all", "--package-lock-only"], cwd=folder)
        return json.loads(out or "{}")

    def manifest(folder):
        try:
            with open(os.path.join(folder, "package.json")) as h:
                return json.load(h)
        except (OSError, ValueError):
            return None

    root = listing(tree)
    for f in reading():
        if f["dialect"] not in ("javascript", "typescript", "tsx", "jsx"):
            continue
        counts["files"] += 1
        folder = os.path.dirname(os.path.join(tree, f["path"]))
        while folder != tree and manifest(folder) is None:
            folder = os.path.dirname(folder)
        node = root
        if folder != tree:
            name = (manifest(folder) or {}).get("name")
            node = root.get("dependencies", {}).get(name, {})
            if not str(node.get("resolved", "")).startswith("file:"):
                if folder not in lists:
                    lists[folder] = listing(folder) if os.path.exists(os.path.join(folder, "package-lock.json")) else {}
                node = lists[folder]
        unknown = {u["raw"] for u in f["unknowns"]}
        for e in imports(f):
            counts["imports"] += 1
            if e["resolution"] != "external" or not e["version"] or e["raw"] in unknown:
                continue
            counts["definite"] += 1
            parts = e["to"][len("npm:"):].split("/")
            package = "/".join(parts[:2 if parts[0].startswith("@") else 1])
            listed = node.get("dependencies", {}).get(package, {}).get("version")
            if listed is None:
                counts["unjudged"] += 1
            else:
                check(listed == e["version"], f, e)


def chain(name, roots):
    """The files Python's path finder loads for name, and the last package's folders."""
    files, search, seen = [], roots, []
    for part in name.split("."):
        seen.append(part)
        spec = PathFinder.find_spec(part, search) if search else None
        if spec is None:
            return files, []
        if spec.origin and spec.origin != "namespace":
            files.append(spec.origin)
        search = list(spec.submodule_search_locations or [])
    return files, search


def python():
    roots = [tree] + [os.path.join(tree, "src")] * os.path.isdir(os.path.join(tree, "src"))
    for f in reading():
        if f["dialect"] != "python":
            continue
        counts["files"] += 1
        try:
            with open(os.path.join(tree, f["path"]), "rb") as h:
                module = ast.parse(h.read())
        except SyntaxError:
            continue
        statements = {}
        for node in ast.walk(module):
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                for line in range(node.lineno, node.end_lineno + 1):
                    statements.setdefault(line, []).append(node)
        unknown = {(u["raw"], u["line"]) for u in f["unknowns"]}
        for e in imports(f):
            counts["imports"] += 1
            if e["resolution"] != "file" or (e["raw"], e["line"]) in unknown:
                continue
            counts["definite"] += 1
            level = len(e["raw"]) - len(e["raw"].lstrip("."))
            name, search = e["raw"][level:], roots
            if level:
                base = os.path.dirname(os.path.join(tree, f["path"]))
                for _ in range(level - 1):
                    base = os.path.dirname(base)
                search = [base]
            if not level and name.split(".")[0] in sys.stdlib_module_names and not PathFinder.find_spec(name.split(".")[0], [tree]):
                files = []
            else:
                files, last = chain(name, search) if name else ([os.path.join(search[0], "__init__.py")], search)
                for node in statements.get(e["line"], []):
                    for alias in getattr(node, "names", []) if isinstance(node, ast.ImportFrom) else []:
                        files += chain(alias.name, last)[0] if alias.name != "*" else []
            check(os.path.join(tree, e["to"]) in files, f, e)


{"go": go, "npm": npm, "python": python}[kind]()
print(json.dumps(dict(counts, wrong=len(wrong), examples=sorted(wrong)[:12]), sort_keys=True))
