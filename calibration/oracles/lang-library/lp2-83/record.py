"""Record the verdict of bash -n for the hand-written scripts in cases.py.

usage: python3 record.py BASH

BASH is a bash of major version 5. The output is recorded.json beside this file.
"""
import json
import pathlib
import subprocess
import sys

from cases import CASES


def main(bash):
    version = subprocess.run([bash, "--version"], capture_output=True, text=True, check=True).stdout.splitlines()[0]
    if "version 5." not in version:
        sys.exit("need bash 5")
    rows = []
    for script in CASES:
        src = "#!/bin/bash\n" + script + "\n"
        run = subprocess.run([bash, "-n"], input=src.encode(), capture_output=True, timeout=10)
        rows.append({"src": src, "clean": run.returncode == 0})
    out = pathlib.Path(__file__).with_name("recorded.json")
    out.write_text(json.dumps({"judge": version, "cases": rows}, indent=1) + "\n")


if __name__ == "__main__":
    main(sys.argv[1])
