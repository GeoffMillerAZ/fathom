#!/usr/bin/env python3
"""The LP2-60b grader for Python verdicts. Run with the project's venv and -I.

usage: grade_py.py ROOT < sites.json > grades.json

It asks Python's import system (PathFinder, never running subject code) what
each site names, with sys.path holding the tree root, src/, the file's script
directory and the environment. A site is {class, path, line}. A grade adds
verdict (in, out or open) and why. "in" names a file of the tree, "out" names
none, "open" means the native tool cannot decide.
"""
import ast
import doctest
import importlib.machinery
import json
import os
import sys
import warnings

warnings.simplefilter("ignore")
root = os.path.realpath(sys.argv[1])
LOADERS = {"builtins", "imp", "importlib", "pkg_resources", "pkgutil", "runpy", "zipimport"}


def in_tree(path):
    real = os.path.realpath(path)
    return real.startswith(root + os.sep) and "site-packages" not in real.split(os.sep)


def search_path(file):
    script = os.path.dirname(file)
    while script != root and os.path.exists(os.path.join(script, "__init__.py")):
        script = os.path.dirname(script)
    return list(dict.fromkeys([root, os.path.join(root, "src"), script] + sys.path))


def find(parts, path):
    """The spec of a dotted name, or None. Parents are not executed."""
    spec = None
    for i in range(len(parts)):
        name = ".".join(parts[: i + 1])
        if i == 0 and name in sys.builtin_module_names:
            spec = importlib.machinery.ModuleSpec(name, None, origin="built-in")
            path = []
            continue
        if i == 0 and name in sys.stdlib_module_names:
            path = [p for p in sys.path]
        spec = importlib.machinery.PathFinder.find_spec(name, path)
        if spec is None:
            return None
        path = list(spec.submodule_search_locations or [])
    return spec


def grade_spec(spec):
    if spec is None:
        return ("open", "unresolved")
    if spec.origin not in (None, "namespace", "built-in", "frozen"):
        return ("in", "import-system") if in_tree(spec.origin) else ("out", "installed")
    places = list(spec.submodule_search_locations or [])
    if any(in_tree(p) for p in places):
        return ("in", "namespace-package")
    return ("out", "installed")


def resolve(node, file):
    """The grades of one import statement."""
    path = search_path(file)
    out = []
    if isinstance(node, ast.Import):
        for alias in node.names:
            out.append(grade_spec(find(alias.name.split("."), path)))
        return out
    base = node.module.split(".") if node.module else []
    if node.level:
        folder = os.path.dirname(file)
        for _ in range(node.level - 1):
            folder = os.path.dirname(folder)
        for alias in node.names:
            here = os.path.join(folder, *base)
            hit = [p for p in (here + ".py", os.path.join(here, "__init__.py"), here + ".pyi",
                               os.path.join(here, alias.name + ".py"), os.path.join(here, alias.name))
                   if os.path.exists(p)]
            if hit:
                out.append(("in", "relative") if any(map(in_tree, hit)) else ("open", "relative-outside"))
            else:
                out.append(("out", "no-such-path"))
        return out
    parent = find(base, path)
    out.append(grade_spec(parent))
    if parent is not None and parent.submodule_search_locations:
        for alias in node.names:
            child = find(base + [alias.name], path)
            if child is not None:
                out.append(grade_spec(child))
    return out


def combine(grades):
    for want in ("in", "open"):
        for g in grades:
            if g[0] == want:
                return g
    return grades[0]


def imports(tree):
    return [n for n in ast.walk(tree) if isinstance(n, (ast.Import, ast.ImportFrom))]


def names_loader(node):
    heads = [a.name for a in node.names] if isinstance(node, ast.Import) else [node.module or ""]
    return not getattr(node, "level", 0) and any(h.split(".")[0] in LOADERS for h in heads)


def data_file(file):
    """Whether any loader can take an import from a file that is not source."""
    with open(file, "rb") as f:
        raw = f.read()
    text = raw.decode("utf-8", "replace")
    found = []
    try:
        examples = doctest.DocTestParser().get_examples(text)
    except ValueError:
        return ("open", "doctest-unreadable")
    for example in examples:
        try:
            found += imports(ast.parse(example.source))
        except (SyntaxError, ValueError):
            pass
    importable = any(file.endswith(s) for s in importlib.machinery.all_suffixes())
    try:
        found += imports(ast.parse(raw))
        compiled = True
    except (SyntaxError, ValueError):
        compiled = False
    if found:
        return combine([g for n in found for g in resolve(n, file)])
    if importable:
        return ("out", "no-import") if compiled else ("open", "parse-error")
    return ("out", "no-import" if compiled else "does-not-compile")


def source(file, line, klass):
    try:
        with open(file, "rb") as f:
            tree = ast.parse(f.read())
    except (SyntaxError, ValueError):
        return ("open", "parse-error")
    if line == 0:
        found = imports(tree)
        return combine([g for n in found for g in resolve(n, file)]) if found else ("out", "no-import")
    on = [n for n in imports(tree) if n.lineno <= line <= n.end_lineno]
    if klass.endswith(":dynamic-import"):
        # A computed name, or a loader module that may take any name.
        return ("open", "loader-module" if any(map(names_loader, on)) else "computed") if on or any(
            isinstance(n, ast.Call) and n.lineno <= line <= n.end_lineno for n in ast.walk(tree)) else ("open", "no-import-on-line")
    if not on:
        return ("open", "no-import-on-line")
    return combine([g for n in on for g in resolve(n, file)])


def main():
    grades = []
    for site in json.load(sys.stdin):
        file = os.path.join(root, site["path"])
        if not os.path.isfile(file):
            got = ("open", "not-a-file")
        elif site["class"].startswith("file/"):
            got = data_file(file)
        elif not file.endswith((".py", ".pyi")):
            got = ("open", "no-native-reader")
        else:
            got = source(file, site["line"], site["class"])
        grades.append(dict(site, verdict=got[0], why=got[1]))
    json.dump(grades, sys.stdout)


main()
