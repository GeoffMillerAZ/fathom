"""Replay the two supported grammar-mode windows. Neither emulates runtime behavior."""

import ast
import hashlib
import json
from pathlib import Path
import sys

D = Path("pkg/lang/testdata/lh-5-earlier")
CASES = (
    ("async_await", "Await"),
    ("heldout_iteration", "AsyncFor"),
    ("formatted_string", "FormattedValue"),
    ("heldout_expression", "FormattedValue"),
    ("variable_annotation", "AnnAssign"),
    ("heldout_annotation", "AnnAssign"),
    ("plain", "Assign"),
    ("invalid", None),
)


def row(name, expected, minor):
    path = (D if name.startswith("heldout_") else D.parent / "cohorts/python") / (name + ".py")
    source = {"plain": b"n = 1\n", "invalid": b"n =\n"}.get(name)
    if source is None:
        source = path.read_bytes()
    data = dict(file=name + ".py", mode=f"3.{minor}", sha256=hashlib.sha256(source).hexdigest())
    try:
        tree = ast.parse(source, feature_version=(3, minor))
    except SyntaxError as e:
        return dict(data, diagnostic=e.msg, line=e.lineno)
    if not expected or not any(type(n).__name__ == expected for n in ast.walk(tree)):
        raise ValueError(name + " did not produce " + str(expected))
    return dict(data, node=expected)


def matrix():
    return [row(n, k, m) for n, k in CASES for m in range(4, 8)]


if __name__ == "__main__":
    version = sys.version.split()[0]
    if sys.implementation.name != "cpython" or version not in ("3.12.11", "3.9.6"):
        raise RuntimeError("unexpected native interpreter")
    first = matrix()
    if matrix() != first:
        raise ValueError("inconsistent repeated Python probe")
    print(json.dumps(dict(version=version, cases=first), sort_keys=True, indent=2))
