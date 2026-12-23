"""LP2-64a: the declarations of Python files, as Python's ast reads them.

    python3 -I oracle.py FILE...

It prints one JSON object. Each FILE maps to {key: digest} or to null when ast refuses the file. A key is the
module stem and the name, with the nearest class between them for a method or an assigned member. The digest covers the whole lines of
the declaration from its first decorator, without the lines of the declarations inside a class, and without blank
lines when the class holds any. Module level names that are assigned count. Nothing inside a function does.
"""
import ast, hashlib, json, pathlib, sys

DEFS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


def declarations(node, module_level):
    """The declarations directly under node, through blocks such as if and try."""
    for child in ast.iter_child_nodes(node):
        if isinstance(child, DEFS):
            yield child, [child.name]
        elif module_level and isinstance(child, (ast.Assign, ast.AnnAssign)):
            targets = child.targets if isinstance(child, ast.Assign) else [child.target]
            names = [n.id for t in targets for n in ([t] if isinstance(t, ast.Name) else getattr(t, "elts", []))
                     if isinstance(n, ast.Name)]
            yield child, names
        elif isinstance(child, (ast.stmt, ast.excepthandler)) or type(child).__name__ == "match_case":
            yield from declarations(child, module_level)


def first(node):
    return min([node.lineno, *(d.lineno for d in getattr(node, "decorator_list", []))])


def read(path):
    src = pathlib.Path(path).read_bytes()
    try:
        tree = ast.parse(src)
    except (SyntaxError, ValueError):
        return None
    lines = src.split(b"\n")
    out = {}

    def walk(node, prefix, module_level):
        for child, names in declarations(node, module_level):
            own = dict.fromkeys(range(first(child), child.end_lineno + 1))
            inner = list(declarations(child, False)) if isinstance(child, ast.ClassDef) else []
            for nested, _ in inner:
                for n in range(first(nested), nested.end_lineno + 1):
                    own.pop(n, None)
            text = [lines[n - 1] for n in own if not inner or lines[n - 1].strip()]
            for name in names:
                key = (STEM if isinstance(child, ast.ClassDef) else prefix) + "." + name
                digest = hashlib.sha256(b"\n".join(text)).hexdigest()
                out[key] = out[key] + digest if key in out else digest
            if isinstance(child, ast.ClassDef):
                walk(child, STEM + "." + child.name, False)

    walk(tree, STEM, True)
    return out


result = {}
for name in sys.argv[1:]:
    path = pathlib.Path(name)
    STEM = path.stem
    result[name] = read(path)
print(json.dumps(result, sort_keys=True))
