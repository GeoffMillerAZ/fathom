"""Writes one JSON row per Rust file: its bytes and the native identifier ranges.

usage: python3 -I native.py BINARY ROOT [ROOT...]
BINARY is the built lp2-157 program. Each path is written from the parent of its root.
"""

import base64
import json
import os
import subprocess
import sys

binary = sys.argv[1]
for root in sys.argv[2:]:
    root = os.path.abspath(root)
    paths = []
    for folder, folders, files in os.walk(root):
        folders.sort()
        paths += [os.path.join(folder, f) for f in files if f.endswith(".rs")]
    paths.sort()
    out = subprocess.run([binary], input="".join(p + "\n" for p in paths), capture_output=True, text=True, check=True)
    for path, line in zip(paths, out.stdout.splitlines(), strict=True):
        readable, names = line.split("\t")
        with open(path, "rb") as f:
            source = base64.b64encode(f.read()).decode()
        row = {"path": os.path.relpath(path, os.path.dirname(root)), "source": source,
               "readable": readable == "true", "names": json.loads(names)}
        print(json.dumps(row))
