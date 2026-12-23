"""Reads Python files with CPython ast. For each it prints the names of its public surface and a skeleton
that holds only declared names.

The rule: a declaration is a def, a class, or a plain name that an assignment binds, in the module or in a class
body, also inside if, try, for, while, with and match blocks. Function bodies are not read, so an instance
attribute is not a name. An annotation with no value binds nothing, and counts only as a direct statement of a
module or class body. A nested class is named by its own name, as its address is. A module name is
public by a literal __all__, else when it has no leading underscore or is a dunder. A class member is named
Class.name after its nearest class, is public by the underscore rule, and needs every class around it public.
__all__ is literal when every write is a module statement `__all__ = [strings]` or a tuple of them. Any other
write, += and append among them, makes it computed, and the file is unread.
"""
import ast
import json
import sys

MUTATORS = {"append", "extend", "insert", "remove", "pop", "clear"}


def is_all(node):
    return isinstance(node, ast.Name) and node.id == "__all__"


def literal_all(tree):
    """The names of a literal __all__, None without one. Raises ValueError when computed."""
    names, plain = None, set()
    for statement in tree.body:
        if isinstance(statement, ast.Assign) and len(statement.targets) == 1:
            target, value = statement.targets[0], statement.value
        elif isinstance(statement, ast.AnnAssign):
            target, value = statement.target, statement.value
        else:
            continue
        if not is_all(target) or value is None:
            continue
        if not isinstance(value, (ast.List, ast.Tuple)) or not all(
                isinstance(e, ast.Constant) and isinstance(e.value, str) for e in value.elts):
            raise ValueError
        plain.add(target)
        names = {e.value for e in value.elts}
    for node in ast.walk(tree):
        written = is_all(node) and not isinstance(node.ctx, ast.Load) and node not in plain
        mutated = isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and is_all(
            node.func.value) and node.func.attr in MUTATORS
        stored = isinstance(node, ast.Subscript) and is_all(node.value) and not isinstance(node.ctx, ast.Load)
        imported = isinstance(node, ast.alias) and (node.asname or node.name) == "__all__"
        if written or mutated or stored or imported:
            raise ValueError
    return names


def bound(target):
    if isinstance(target, ast.Name):
        yield target.id
    elif isinstance(target, (ast.Tuple, ast.List)):
        for element in target.elts:
            yield from bound(element)
    elif isinstance(target, ast.Starred):
        yield from bound(target.value)


def declarations(body, direct=True):
    """(name, class body or None, is a def) of each declaration of one module or class body."""
    for node in body:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            yield node.name, None, True
        elif isinstance(node, ast.ClassDef):
            yield node.name, node.body, False
        elif isinstance(node, ast.Assign) or isinstance(node, ast.AnnAssign) and (node.value or direct):
            for target in node.targets if isinstance(node, ast.Assign) else [node.target]:
                for name in bound(target):
                    yield name, None, False
        else:
            for part in ("body", "orelse", "finalbody"):
                yield from declarations(getattr(node, part, []), False)
            for part in ("handlers", "cases"):
                for child in getattr(node, part, []):
                    yield from declarations(child.body, False)


def underscore(name):
    return not name.startswith("_") or name.startswith("__") and name.endswith("__")


def read(text):
    try:
        tree = ast.parse(text)
    except (SyntaxError, ValueError):
        return {"unread": "syntax-error", "public": [], "skeleton": "def (:\n"}
    try:
        listed = literal_all(tree)
    except ValueError:
        return {"unread": "computed-all", "public": [], "skeleton": "__all__ = x\n"}
    public, out = set(), []
    if listed is not None:
        out.append("__all__ = %s\n" % json.dumps(sorted(listed)))

    def visit(body, owner, shown, indent):
        written = False
        for name, inner, function in declarations(body):
            if owner is None:
                visible = name in listed if listed is not None else underscore(name)
            else:
                visible = shown and underscore(name)
            if visible:
                public.add(name if owner is None or inner is not None else owner + "." + name)
            written = True
            if inner is not None:
                out.append("%sclass %s:\n" % (indent, name))
                visit(inner, name, visible, indent + "    ")
            elif function:
                out.append("%sdef %s():\n%s    pass\n" % (indent, name, indent))
            elif not (owner is None and name == "__all__"):
                out.append("%s%s = 0\n" % (indent, name))
        if indent and not written:
            out.append(indent + "pass\n")

    visit(tree.body, None, True, "")
    return {"public": sorted(public), "skeleton": "".join(out)}


if __name__ == "__main__":
    json.dump({f["id"]: read(f["text"]) for f in json.load(sys.stdin)}, sys.stdout)
