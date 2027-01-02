"""Measure a clean checkout into a new private directory. No daemon access."""

import os
import sys
import tempfile
from pathlib import Path

from inventory import check
from snapshot import (
    artifacts,
    clean_head,
    collect,
    command,
    digest,
    read_input,
    replay,
    store_revision,
)


def run(label):
    root = Path(command("git", "rev-parse", "--show-toplevel").decode().strip()).resolve()
    check(Path.cwd() == root, "run from repository root")
    rev = clean_head()
    check(label.isascii() and label.replace("-", "").isalnum(), "invalid run name")
    db = root / "workspace/tmp/gate-verify.sqlite"
    scratch = Path(os.environ["GOTMPDIR"]).resolve(strict=True)
    check(
        not scratch.is_relative_to(root) and Path(os.environ["TMPDIR"]).resolve() == scratch,
        "use one external Go scratch directory",
    )
    out = root / "workspace/logs/language-harness" / label
    check(not out.exists() and out.resolve() == out, "need a new private directory")
    store_revision(db, root, rev)
    out.mkdir(mode=0o700, parents=True)
    with tempfile.TemporaryDirectory(dir=scratch) as temp:
        binaries = {}
        for name in ("fathom", "fathom-lang", "indexbench"):
            binary = Path(temp) / name
            command(
                "go",
                "build",
                "-buildvcs=true",
                "-p",
                "1",
                "-o",
                binary,
                "./cmd/" + name,
                timeout=1800,
            )
            binaries[name] = binary
        counts = collect(out, binaries, root, db)
    check_snapshot(root, out, rev, pending=True)
    (out / "manifest.new").rename(out / "manifest.json")
    print(rev, *counts)


def check_snapshot(root, out, rev, *, pending=False):
    from cells import replay_candidates

    check(clean_head() == rev, "stale checkout")
    manifest = read_input((out / ("manifest.new" if pending else "manifest.json")).read_bytes())
    rows, audit = replay(root, out, rev, manifest)
    cells = read_input((out / "cells.json").read_bytes())
    replay_candidates(
        cells,
        read_input((out / "capabilities.json").read_bytes()),
        read_input((out / "bands.json").read_bytes()),
    )
    expected = artifacts(rows, audit, cells)
    derived = manifest["derived"]
    check(set(derived) == set(expected), "missing derived artifact")
    for name, wanted in expected.items():
        data = (out / name).read_bytes()
        check(digest(data) == derived[name], "changed artifact " + name)
        check(data == wanted, "replay disagreement " + name)
    check(clean_head() == rev, "checkout changed during replay")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: python3 -B capture.py NEW-RUN-NAME")
    os.umask(0o077)
    run(sys.argv[1])
