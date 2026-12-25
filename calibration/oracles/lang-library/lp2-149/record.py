"""Record what bash 5 says of the hand-written scripts below, and join the
saved corpus answers of measure.py.

usage: python3 -I record.py BASH OUT_DIR

Nothing is run: bash only parses. The cases are the shapes a definition takes
on the fresh projects: sharing a line with "&&" or ";;", a subshell body,
nesting and a here-document. The output is recorded.json beside this file.
"""
import hashlib
import importlib.util
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("measure", HERE / "measure.py")
measure = importlib.util.module_from_spec(spec)
spec.loader.exec_module(measure)
judge = measure.judge

CASES = [
    "a() {\n  function b { :; }\n  c() (\n    :\n  )\n}",
    "command -v x && function g { x \"$@\"; }",
    "command -v x && i() { x http://a.b ; }",
    "t()\n{\n  :\n} &&\ncomplete -F t t",
    "case $x in\n  a)\n    function r { :; } ;;\nesac",
    "function f\n{\n  cat <<E\n}\nE\n}\ny() ( : )",
    "function k() { :; } >x",
    "a-b.c:d() { :; }\nif :; then\n  e() {\n    :\n  }\nfi",
    "f() { }",
    "if :; then\nfi",
    "x=$(",
]

# The license of each project, read from its LICENSE file.
LICENSES = {"Bash-it__bash-it": "MIT", "dokku__dokku": "MIT", "ohmybash__oh-my-bash": "MIT"}


def answer(bash, script):
    src = ("#!/bin/bash\n" + script + "\n").encode()
    if not judge.parses(bash, src):
        return {"src": src.decode(), "clean": False, "functions": []}
    printed = judge.run(bash, ["--pretty-print", "/dev/stdin"], src).stdout.decode()
    lines = src.split(b"\n")
    functions = []
    for name in sorted(set(measure.ANY.findall(printed))):
        for line in range(1, len(lines) + 1):
            end = measure.span(bash, lines, name, line)
            if end is not None:
                functions.append({"name": name, "line": line, "end": end})
    if len(functions) != len(measure.ANY.findall(printed)):
        sys.exit("not every function has lines: %r" % script)
    functions.sort(key=lambda f: (f["line"], f["name"]))
    return {"src": src.decode(), "clean": True, "functions": functions}


def main(bash, out):
    projects = []
    for name in sorted(LICENSES):
        raw = pathlib.Path(out, name + ".json").read_bytes()
        row = json.loads(raw)
        projects.append({"project": name.replace("__", "/"), "license": LICENSES[name], "commit": row["commit"],
                         "counts": row["counts"], "misses": len(row["misses"]),
                         "sha256": hashlib.sha256(raw).hexdigest()})
    record = {"judge": judge.version(bash), "projects": projects, "cases": [answer(bash, c) for c in CASES]}
    (HERE / "recorded.json").write_text(json.dumps(record, indent=1) + "\n")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
