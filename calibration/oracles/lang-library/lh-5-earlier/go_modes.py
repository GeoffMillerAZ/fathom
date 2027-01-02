"""Replay version-specific go/types settings from the two archived releases.

Run at the checkout root with a directory containing the pinned Go archives.
Requires Apple Silicon, CPython 3.12+ and TMPDIR outside the checkout.
"""

import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import tarfile
import tempfile

D = Path("pkg/lang/testdata/lh-5-earlier").resolve()
CASES = [
    D.parent / "cohorts/go/generic_type_alias.go",
    D / "heldout_alias.go",
    D / "plain.go",
    D / "invalid.go",
]


def run(folder, sha, name):
    archive = folder / name
    with archive.open("rb") as source, tempfile.TemporaryDirectory() as directory:
        if hashlib.file_digest(source, "sha256").hexdigest() != sha:
            raise ValueError("incorrect release archive")
        source.seek(0)
        with tarfile.open(fileobj=source, mode="r:gz") as files:
            files.extractall(directory, filter="data")
        work = Path(directory)
        root = work / "go"
        env = dict(
            HOME=directory,
            TMPDIR=directory,
            GOCACHE=str(work / "cache"),
            GOMAXPROCS="1",
            GOROOT=str(root),
            GOPROXY="off",
            GOTOOLCHAIN="local",
            GOENV="off",
            CGO_ENABLED="0",
            PATH=os.defpath,
            GOWORK="off",
        )
        exe = work / "probe"
        subprocess.run(
            [root / "bin/go", "build", "-p", "1", "-o", exe, D / "native_probe.go"],
            env=env,
            cwd=directory,
            check=True,
            timeout=480,
        )
        args = [exe, *CASES]
        output = subprocess.check_output(args, env=env, cwd=directory, timeout=12)
        if output != subprocess.check_output(args, env=env, cwd=directory, timeout=12):
            raise ValueError("inconsistent repeated probe")
        cases = [json.loads(line) for line in output.splitlines()]
        if [item["file"] for item in cases] != [path.name for path in CASES]:
            raise ValueError("incomplete probe")
        return dict(archive=name, sha256=sha, cases=cases)


if __name__ == "__main__":
    if platform.system() != "Darwin" or platform.machine() != "arm64" or sys.version_info < (3, 12):
        raise RuntimeError("requires darwin_arm64 and CPython 3.12+")
    if Path(tempfile.gettempdir()).resolve().is_relative_to(Path.cwd()):
        raise ValueError("use external scratch")
    files = [s.split() for s in (D / "release.sha256").read_text().splitlines()]
    print(
        json.dumps(
            [run(Path(sys.argv[1]), sha, name) for sha, name in files], sort_keys=True, indent=2
        )
    )
