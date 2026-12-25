"""Record the functions bash 5 defines for the scripts in cases.py.

usage: python3 record.py BASH

Lines come from "declare -F" under extdebug, so each case may only define
functions. An end line is the first one up to which "bash -n" accepts the text
that starts at the function's line. The output is recorded.json beside this file.
"""
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).parent))
import judge  # noqa: E402
from cases import CASES  # noqa: E402


def main(bash):
    rows = []
    for script in CASES:
        src = script + "\n"
        lines = src.split("\n")[:-1]
        # "source" reads the script from stdin, so lines are its own.
        out = judge.run(bash, ["-c", "shopt -s extdebug; source /dev/stdin; "
                               "compgen -A function | while read -r f; do declare -F \"$f\"; done"],
                        src.encode())
        if out.returncode != 0:
            sys.exit("bash rejects a case: %r %r" % (script, out.stderr))
        functions = []
        for row in out.stdout.decode().splitlines():
            name, line, _ = row.split(" ", 2)
            start = int(line)
            end = next(e for e in range(start, len(lines) + 1)
                       if judge.parses(bash, ("\n".join(lines[start - 1:e]) + "\n").encode()))
            functions.append({"name": name, "line": start, "end": end})
        functions.sort(key=lambda f: (f["line"], f["name"]))
        rows.append({"src": src, "functions": functions})
    out = pathlib.Path(__file__).with_name("recorded.json")
    out.write_text(json.dumps({"judge": judge.version(bash), "keywords": judge.keywords(bash),
                               "cases": rows}, indent=1) + "\n")


if __name__ == "__main__":
    main(sys.argv[1])
