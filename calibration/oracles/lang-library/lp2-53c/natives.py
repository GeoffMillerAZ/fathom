# Lists the declarations of one Python file with CPython ast: the name, the first and last line, and flags.
# It never uses fathom's code. Run: python3 -I natives.py FILE
#
# The mapping, fixed before the first run:
#   def and class at any depth. A def whose class is its nearest scope is "Class.name", every other is "name".
#   A module or class level Assign, AnnAssign or type alias, through if, try, with and loops: each Name bound.
#   self.x assigned in a method: "Class.x". The class body and self.x give one declaration, the first in the file.
#   A declaration starts at its first decorator and ends at end_lineno.
import ast
import json
import sys


def names(target):
    if isinstance(target, ast.Name):
        yield target
    elif isinstance(target, (ast.Tuple, ast.List)):
        for element in target.elts:
            yield from names(element)
    elif isinstance(target, ast.Starred):
        yield from names(target.value)


def targets(node):
    if isinstance(node, ast.Assign):
        return node.targets
    if isinstance(node, ast.AnnAssign):
        return [node.target]
    if type(node).__name__ == "TypeAlias":
        return [node.name]
    return []


def decorator(node):
    node = node.func if isinstance(node, ast.Call) else node
    return node.attr if isinstance(node, ast.Attribute) else getattr(node, "id", "")


out = []
seen = set()


def add(name, node, first, flags):
    out.append({"name": name, "first": first, "last": node.end_lineno, "flags": flags})


# owner is the class whose body is the nearest scope, method the class whose method holds the node.
def walk(node, owner, function, method):
    for child in ast.iter_child_nodes(node):
        if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            is_class = isinstance(child, ast.ClassDef)
            first = min([child.lineno] + [d.lineno for d in child.decorator_list])
            flags = []
            if child.decorator_list:
                flags.append("decorator")
            if any(decorator(d) == "overload" for d in child.decorator_list):
                flags.append("overload")
            if owner and not is_class:
                flags.append("member")
            add(owner + "." + child.name if owner and not is_class else child.name, child, first, flags)
            if is_class:
                walk(child, child.name, False, "")
            else:
                walk(child, "", True, owner or method)
            continue
        for target in targets(child):
            if not function:
                for name in names(target):
                    full = owner + "." + name.id if owner else name.id
                    if owner and full in sites and sites[full][0] < child.lineno:
                        continue
                    seen.add(full)
                    flags = ["member"] if owner else []
                    if isinstance(getattr(child, "value", None), ast.Lambda):
                        flags.append("arrow")
                    add(full, child, child.lineno, flags)
        walk(child, owner, function, method)


def self_sites(tree):
    sites = {}
    for klass in [n for n in ast.walk(tree) if isinstance(n, ast.ClassDef)]:
        found = []

        def visit(node, in_method):
            for child in ast.iter_child_nodes(node):
                if isinstance(child, ast.ClassDef):
                    continue
                if in_method:
                    for target in targets(child):
                        parts = target.elts if isinstance(target, (ast.Tuple, ast.List)) else [target]
                        for part in parts:
                            if isinstance(part, ast.Attribute) and getattr(part.value, "id", "") == "self":
                                found.append((child.lineno, part.attr, child))
                visit(child, in_method or isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)))

        visit(klass, False)
        for _, attr, node in sorted(found, key=lambda f: (f[0], f[1])):
            sites.setdefault(klass.name + "." + attr, (node.lineno, node))
    return sites


with open(sys.argv[1], "rb") as handle:
    source = handle.read()
tree = ast.parse(source)
sites = self_sites(tree)
walk(tree, "", False, "")
for full, (_, node) in sites.items():
    if full not in seen:
        add(full, node, node.lineno, ["member"])
trivia = [i + 1 for i, line in enumerate(source.split(b"\n")) if not line.strip() or line.strip().startswith(b"#")]
json.dump({"decls": out, "trivia": trivia}, sys.stdout)
