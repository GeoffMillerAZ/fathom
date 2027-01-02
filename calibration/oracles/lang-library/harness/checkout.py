"""Private, shallow local checkouts for coordinator-owned executables.

No remote, inherited Git environment, linked worktree or shared writable
object store. This isolates file changes, not hostile processes.
"""

import contextlib
import os
import shutil
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

from journal import require, sha
from runner import Stopped
from snapshot import digest


def git(root, *args):
    env = dict(
        PATH=os.defpath,
        LANG="C",
        GIT_CONFIG_NOSYSTEM="1",
        GIT_CONFIG_GLOBAL=os.devnull,
        GIT_ALLOW_PROTOCOL="file",
        GIT_TERMINAL_PROMPT="0",
        GIT_NO_REPLACE_OBJECTS="1",
        GIT_ATTR_NOSYSTEM="1",
        GIT_LITERAL_PATHSPECS="1",
    )
    return subprocess.check_output(
        ["git", "-c", "gc.auto=0", *args], cwd=root, env=env, timeout=180, stderr=subprocess.PIPE
    )


@dataclass(frozen=True)
class Checkout:
    path: Path
    revision: str
    index: str
    config: str

    def check(self):
        root = self.path
        require(
            root.resolve(strict=True) == root
            and (root / ".git").is_dir()
            and not (root / ".git").is_symlink(),
            "checkout identity changed",
        )
        require(
            digest((root / ".git/config").read_bytes()) == self.config,
            "checkout configuration changed",
        )
        require(
            git(root, "rev-parse", "HEAD").decode().strip() == self.revision, "foreign checkout"
        )
        require(
            digest(git(root, "ls-files", "--stage", "-v", "-z")) == self.index,
            "checkout index changed",
        )
        require(
            not git(
                root,
                "status",
                "--porcelain=v1",
                "--untracked-files=all",
                "--ignored=matching",
                "-z",
            ),
            "checkout mutated",
        )


@contextlib.contextmanager
def checkout(source, revision, *, base=None):
    require(
        sha(revision, 40) and source.resolve(strict=True) == source and source.is_dir(),
        "unbound local source",
    )
    base = Path(tempfile.gettempdir()).resolve() if base is None else base
    require(
        base.resolve(strict=True) == base and not base.is_relative_to(source),
        "scratch inside source or linked",
    )
    scratch = Path(tempfile.mkdtemp(prefix="coverage-", dir=base))
    retain = False
    try:
        path = scratch / "repo"
        path.mkdir(mode=0o700)
        git(path, "init", "-q", "--template=")
        git(
            path,
            "fetch",
            "-q",
            "--no-tags",
            "--no-recurse-submodules",
            "--depth=1",
            source,
            revision,
        )
        git(path, "checkout", "-q", "--detach", revision)
        entries = git(path, "ls-files", "--stage", "-v", "-z")
        for row in entries.split(b"\0")[:-1]:
            prefix, name = row.split(b"\t", 1)
            require(
                prefix.startswith((b"H 100644 ", b"H 100755 ", b"H 120000 ")),
                "unsupported index entry",
            )
            if prefix.startswith(b"H 120000 "):
                link = path / os.fsdecode(name)
                target = link.resolve()
                require(
                    not os.path.isabs(os.readlink(link))
                    and target.is_relative_to(path)
                    and not target.is_relative_to(path / ".git"),
                    "escaping link",
                )
        tree = Checkout(
            path, revision, digest(entries), digest((path / ".git/config").read_bytes())
        )
        tree.check()
        yield tree
    except (Stopped, KeyboardInterrupt, SystemExit):
        # A controller interrupted while waiting on a worker may leave a live process.
        retain = True
        raise
    finally:
        if not retain:
            shutil.rmtree(scratch)
