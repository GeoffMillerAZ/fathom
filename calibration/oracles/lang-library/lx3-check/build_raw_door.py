#!/usr/bin/env python3
"""Build the raw door from the tree under test.

The raw door is the calibration adapter linked against this tree's reader with
one change: the capability table never withholds syntax findings, so the replay
counts every raw diagnostic. Nothing else differs, so the cells it measures
move with the tree."""

import argparse
import json
from pathlib import Path
import subprocess

SOURCE = "pkg/lang/capabilities.go"
MARKER = "func (t *capabilityTable) syntaxWithheld(dialect string) bool {\n"


def raw_source(text):
    if text.count(MARKER) != 1:
        raise ValueError("the withholding hook is not the one the raw door replaces")
    return text.replace(MARKER, MARKER + "\treturn false\n")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--repo", type=Path, required=True)
    p.add_argument("--scratch", type=Path, required=True)
    p.add_argument("--out", type=Path, required=True)
    a = p.parse_args()
    a.scratch.mkdir(parents=True, exist_ok=True)
    source = a.repo / SOURCE
    replaced = a.scratch / "capabilities_raw.go"
    replaced.write_text(raw_source(source.read_text()))
    overlay = a.scratch / "raw-overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(source.resolve()): str(replaced.resolve())}}))
    subprocess.run(["go", "build", "-overlay", str(overlay), "-o", str(a.out),
                    "./calibration/oracles/lang-library/lx3-check"], cwd=a.repo, check=True)


if __name__ == "__main__":
    main()
