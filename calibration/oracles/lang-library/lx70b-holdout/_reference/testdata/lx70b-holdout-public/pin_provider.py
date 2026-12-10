"""Freeze F113 pins and the LX-67 provider rule before any product read.

Only Git tree metadata is read. The result intentionally contains no source,
package counts, oracle result, or product result. Commit the result before
starting the native preflight or product run.
"""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

PRIMARY = (
    ("gopass", "v1.17.5", "f03c0d2fb69a28746c8ccb2199e9403e3753adc9"),
    ("sqlc", "v1.31.1", "a95e91d70ad9e1181253c333a1cfdd75ae4b95a5"),
)
FALLBACK = ("ko", "v0.19.1", "e388f65a1f036f19703b8aff13e1aa5521bc6988")


def git(repo: Path, *args: str) -> bytes:
    return subprocess.check_output(("git", "-C", str(repo), *args), stderr=subprocess.DEVNULL)


def selected_provider(entries: list[tuple[str, str]]) -> str | None:
    """Equivalent to pins.json round4.rule over a tracked Git tree.

    entries are (mode, POSIX path). A package directory has an eligible Go
    file; testdata, dot/underscore components, symlinks and nested modules
    are never walked. The top-level directory itself counts.
    """
    modules = {
        str(Path(path).parent)
        for mode, path in entries
        if mode in ("100644", "100755") and path.endswith("/go.mod")
    }
    packages: dict[str, set[str]] = {}
    for mode, path in entries:
        if mode not in ("100644", "100755") or not path.endswith(".go"):
            continue
        parts = path.split("/")
        if len(parts) < 2 or any(p in ("testdata", "vendor") or p.startswith((".", "_")) for p in parts):
            continue
        directory = "/".join(parts[:-1])
        if any(directory == m or directory.startswith(m + "/") for m in modules):
            continue
        packages.setdefault(parts[0], set()).add(directory)
    if not packages:
        return None
    return sorted(packages, key=lambda name: (-len(packages[name]), name))[0]


def tree_entries(repo: Path, pin: str) -> list[tuple[str, str]]:
    rows = []
    for line in git(repo, "ls-tree", "-r", "-z", pin).split(b"\0"):
        if not line:
            continue
        metadata, path = line.split(b"\t", 1)
        mode, kind, _oid = metadata.split()
        if kind == b"blob":
            rows.append((mode.decode("ascii"), path.decode("utf-8", "surrogateescape")))
    return rows


def choose(repo: Path, name: str, tag: str, pin: str) -> tuple[dict[str, str] | None, str]:
    try:
        if git(repo, "cat-file", "-t", pin).strip() != b"commit":
            return None, "pin-unresolved"
    except subprocess.CalledProcessError:
        return None, "pin-unresolved"
    try:
        peeled = git(repo, "rev-parse", f"refs/tags/{tag}^{{commit}}").decode().strip()
        if peeled != pin:
            raise ValueError("registered tag peels to a different commit")
        provider = selected_provider(tree_entries(repo, pin))
    except subprocess.CalledProcessError:
        raise ValueError("registered tag/tree cannot be verified") from None
    if provider is None:
        return None, "no-provider"
    return {"subject": name, "tag": tag, "pin": pin, "provider": provider}, ""


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--gopass", type=Path, required=True)
    parser.add_argument("--sqlc", type=Path, required=True)
    parser.add_argument("--ko", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    roots = {"gopass": args.gopass, "sqlc": args.sqlc, "ko": args.ko}
    chosen = []
    fallback_used = False
    for name, tag, pin in PRIMARY:
        row, reason = choose(roots[name], name, tag, pin)
        if row is None:
            if fallback_used or roots["ko"] is None:
                raise SystemExit("registered pin unresolved or no provider; sole fallback unavailable")
            print(f"{name}: sole fallback cause {reason}", file=sys.stderr)
            row, _ = choose(roots["ko"], *FALLBACK)
            if row is None:
                raise SystemExit("sole fallback pin unresolved or no provider")
            fallback_used = True
        chosen.append(row)
    if len({row["subject"] for row in chosen}) != 2:
        raise SystemExit("holdout requires two distinct subjects")
    args.out.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    payload = {"rule": "F113-R5/R6 + LX-67 round4", "subjects": chosen}
    fd = os.open(args.out, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w") as stream:
        json.dump(payload, stream, indent=2)
        stream.write("\n")


if __name__ == "__main__":
    main()
