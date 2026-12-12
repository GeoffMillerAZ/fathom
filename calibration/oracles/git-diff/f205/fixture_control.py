from pathlib import Path
import tempfile

from acquire import ROOT, git
from count import FILE_BYTES, Trees, find_candidates, sizes

def create(repo, name, content):
    target = repo / name
    target.parent.mkdir(exist_ok=True, parents=True)
    target.write_bytes(content)
    return target

with tempfile.TemporaryDirectory(prefix="fixture-", dir=ROOT) as location:
    repo = Path(location)
    git(repo, "init", "-q")
    git(repo, "config", "user.email", "fixture@example.invalid")
    git(repo, "config", "user.name", "Fixture")
    names = {
        "move-old": b"move",
        "hold-src": b"held",
        "holder": b"held",
        "group-old": b"group",
        "oversize-old": b"X" * (FILE_BYTES + 1),
        "mode-old": b"mode",
    }
    for name, payload in names.items():
        create(repo, name, payload)
    (repo / "mode-old").chmod(0o755)
    git(repo, "add", "-A")
    git(repo, "commit", "-qm", "old")
    old = git(repo, "rev-parse", "HEAD").stdout.strip()
    for name in ("move", "oversize", "mode"):
        (repo / (name + "-old")).rename(repo / (name + "-new"))
    (repo / "mode-new").chmod(0o644)
    (repo / "hold-src").rename(repo / "hold-dest")
    (repo / "group-old").rename(repo / "group-a")
    create(repo, "group-b", b"group")
    create(repo, "nested/.hg/tracked", b"vcs")
    git(repo, "add", "-A")
    git(repo, "update-index", "--add", "--cacheinfo", f"160000,{old.decode()},gitlink")
    git(repo, "commit", "-qm", "new")
    new = git(repo, "rev-parse", "HEAD").stdout.strip()
    old_tree = git(repo, "rev-parse", old + b"^{tree}").stdout.strip()
    new_tree = git(repo, "rev-parse", new + b"^{tree}").stdout.strip()
    trees = Trees(repo)
    try:
        moves, groups = find_candidates(repo, trees, old, new, old_tree, new_tree)
        assert list(groups.values()) == [([b"group-old"], [b"group-a", b"group-b"])]
        assert set(left[0] for left, _ in moves.values()) == {b"move-old", b"oversize-old"}
        byte_sizes = sizes(repo, {oid for _, oid in moves})
        assert {paths[0][0] for (_, oid), paths in moves.items() if byte_sizes[oid] > FILE_BYTES} == {b"oversize-old"}
        assert trees.counts(old_tree, True)[2:] == (False, False, False)
        assert trees.counts(new_tree, True)[2:] == (True, True, True)
    finally:
        trees.close()
print("PASS exact rename, unchanged holder, exec bit, C4 1x2, over-2-MiB unknown, gitlink and nested VCS.")
