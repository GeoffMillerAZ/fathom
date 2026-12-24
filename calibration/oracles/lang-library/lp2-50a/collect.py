"""Run `pytest --collect-only` in one tree and print what it collected, as JSON.

Usage: python -I collect.py TREE FILE...
"""
import contextlib
import inspect
import io
import json
import os
import sys

tree = os.path.realpath(sys.argv[1])
files = sys.argv[2:]
os.chdir(tree)
sys.path[:0] = [p for p in (os.path.join(tree, "src"), tree) if os.path.isdir(p)]

import pytest  # noqa: E402


def where(obj):
    try:
        return os.path.relpath(os.path.realpath(inspect.getsourcefile(obj)), tree)
    except (TypeError, OSError):
        return ""


class Plugin:
    def __init__(self):
        self.items, self.failed = [], set()

    def pytest_collectreport(self, report):
        if report.failed:
            self.failed.add(report.nodeid.split("::")[0])

    def pytest_collection_modifyitems(self, items):
        for item in items:
            function = getattr(item, "function", None)
            if function is None:
                continue
            function = inspect.unwrap(function)
            parts = item.nodeid.split("[")[0].split("::")
            classes = []
            for node in item.listchain():
                cls = getattr(node, "obj", None) if isinstance(node, pytest.Class) else None
                for base in cls.__mro__ if cls else ():
                    if base.__module__ not in ("builtins", "unittest.case"):
                        classes.append([where(base), base.__qualname__])
            self.items.append({
                "path": parts[0], "name": ".".join(parts[1:]), "file": where(function),
                "line": function.__code__.co_firstlineno, "function": function.__name__,
                "classes": classes,
            })


plugin = Plugin()
with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
    code = pytest.main(["--collect-only", "-q", "-p", "no:cacheprovider", "--continue-on-collection-errors",
                 "--rootdir", tree, "-W", "ignore", *files], plugins=[plugin])
json.dump({"code": int(code), "items": plugin.items, "failed": sorted(plugin.failed)}, sys.stdout)
