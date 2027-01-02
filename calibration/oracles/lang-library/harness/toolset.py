"""Freeze approved local tool bytes per queue. Digests detect drift, not producer trust."""

import hashlib
import shutil
import stat
import tempfile
from dataclasses import dataclass
from pathlib import Path

from journal import require
from snapshot import canonical, digest, leaf


def metadata(path):
    require(path.resolve(strict=True) == path, "unresolved or linked executable")
    info = path.stat()
    require(
        stat.S_ISREG(info.st_mode) and info.st_size > 0 and info.st_mode & 0o100,
        "expected a nonempty executable",
    )
    return info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


@dataclass(frozen=True)
class Tools:
    bench: Path
    kit: Path
    identities: tuple
    binding: str

    def check(self):
        require(
            (metadata(self.bench), metadata(self.kit)) == self.identities,
            "tool changed during execution",
        )


def pin(queue, bench, kit, *, validate=None):
    require(not bench.samefile(kit), "expected separate grader and checker")
    directory = leaf(queue, "tools")
    sources = {"indexbench": bench, "checksplit": kit}
    for source in sources.values():
        metadata(source)
    expected = {k: sha(p) for k, p in sources.items()}
    binding = canonical(expected)
    new = not directory.exists()
    if new:
        with tempfile.TemporaryDirectory(dir=queue) as temp:
            staged = Path(temp) / "tools"
            staged.mkdir(mode=0o700)
            for name, source in sources.items():
                out = staged / name
                with source.open("rb") as src, out.open("xb") as dst:
                    shutil.copyfileobj(src, dst)
                require(sha(out) == expected[name], "source changed during copy")
                out.chmod(0o500)
            (staged / "tools.json").write_bytes(binding)
            if validate is not None:
                validate(staged / "indexbench", staged / "checksplit")
                require(
                    all(sha(staged / k) == v for k, v in expected.items()),
                    "changed during validation",
                )
            staged.rename(directory)
    require(
        directory.stat().st_mode & 0o077 == 0
        and leaf(directory, "tools.json").read_bytes() == binding,
        "tool manifest changed",
    )
    paths = tuple(leaf(directory, name) for name in sources)
    pair = Tools(*paths, tuple(metadata(p) for p in paths), digest(binding))
    require(
        all(sha(p) == expected[p.name] and p.stat().st_mode & 0o777 == 0o500 for p in paths),
        "wrong private executable",
    )
    if not new and validate is not None:
        validate(*paths)
    pair.check()
    return pair
