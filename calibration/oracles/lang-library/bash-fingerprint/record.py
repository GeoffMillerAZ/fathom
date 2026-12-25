#!/usr/bin/env python3
"""Record what bash prints for each pair. Functions are defined, never called.

Usage: record.py PAIRS_JSON OUT_JSON [BASH]
"""
import json
import subprocess
import sys


def printed(bash, source):
    script = source + "\ndeclare -f f\n"
    done = subprocess.run(
        [bash, "--noprofile", "--norc"], input=script, capture_output=True,
        text=True, check=True, env={"PATH": "/usr/bin:/bin", "LC_ALL": "C"},
    )
    return done.stdout


def main():
    with open(sys.argv[1], encoding="utf-8") as f:
        pairs = json.load(f)
    bash = sys.argv[3] if len(sys.argv) > 3 else "bash"
    for pair in pairs:
        pair["bash_identical"] = printed(bash, pair["a"]) == printed(bash, pair["b"])
    with open(sys.argv[2], "w", encoding="utf-8") as f:
        json.dump(pairs, f, indent=1)
        f.write("\n")


if __name__ == "__main__":
    main()
