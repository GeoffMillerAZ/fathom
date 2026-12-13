"""Parser frontends only. Never import or run a subject."""

import ast
import json
from pathlib import Path
import sys


def python_accepts(path):
    try:
        ast.parse(path.read_bytes())
    except (SyntaxError, ValueError):
        return False
    return True


def python_diagnostics(path):
    try:
        ast.parse(path.read_bytes())
    except SyntaxError as error:
        return {
            "accepted": False,
            "error": {
                "class": type(error).__name__,
                "message": error.msg,
                "lineno": error.lineno,
                "offset": error.offset,
                "end_lineno": error.end_lineno,
                "end_offset": error.end_offset,
            },
        }
    return {"accepted": True}


def cfn_accepts(path):
    from cfnlint.decode import decode
    from importlib.metadata import version

    if version("cfn-lint") != "1.52.1":
        raise ValueError("cfn-lint 1.52.1 is required")
    template, matches = decode(str(path))
    return template is not None and not matches


if sys.version_info[:2] != (3, 13):
    raise ValueError("CPython 3.13 is required")
adapter = {
    "python": python_accepts,
    "python-diagnostics": python_diagnostics,
    "cloudformation": cfn_accepts,
}[sys.argv[1]]
print(json.dumps([adapter(Path(arg)) for arg in sys.argv[2:]]))
