"""Records the answers TestFirstParentsAgreeWithRevList replays, and checks the tool on the real clones.

    python3 -I record.py --work EMPTY_OR_EARLIER_DIR

It clones each project of SUBJECTS at its tag, commits only. The recorded graph holds positions, never ids or
text: each commit of the first-parent chain with its parents, and each other parent as a commit with none.
A clone that is there is used again.
"""
import argparse
import gzip
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
OUT = HERE.parents[3] / "pkg/lang/gittree/testdata/revlist"
# name, tag, and whether every object is unpacked into a loose one.
SUBJECTS = [("cli/cli", "v2.60.0", False), ("prometheus/prometheus", "v2.55.0", False),
            ("expressjs/express", "4.21.1", True)]


def git(repo, *args, data=None):
    return subprocess.run(["git", "-C", repo, *args], input=data, capture_output=True, check=True).stdout


def clone(name, tag, dest, *extra):
    if not dest.exists():
        subprocess.run(["git", "clone", "--quiet", "--bare", "--single-branch", "--branch", tag, "--filter=tree:0",
                        *extra, f"https://github.com/{name}.git", str(dest)], check=True)
    return str(dest)


def unpack(repo):
    packs = pathlib.Path(repo, "objects/pack")
    for pack in list(packs.glob("*.pack")):
        moved = pathlib.Path(repo, pack.name)
        pack.rename(moved)
        for other in packs.glob(pack.stem + ".*"):
            other.unlink()
        git(repo, "unpack-objects", "-q", data=moved.read_bytes())
        moved.unlink()


def main():
    args = argparse.ArgumentParser()
    args.add_argument("--work", required=True, type=pathlib.Path)
    work = args.parse_args().work.resolve()
    work.mkdir(parents=True, exist_ok=True)
    tool = str(work / "tool")
    subprocess.run(["go", "build", "-o", tool, "."], cwd=HERE, check=True)

    def walk(repo, old, new):
        done = subprocess.run([tool, repo, old, new], capture_output=True, check=True)
        return done.stdout.decode().split()

    OUT.mkdir(parents=True, exist_ok=True)
    report = []
    for name, tag, loose in SUBJECTS:
        short = name.split("/")[1]
        repo = clone(name, tag, work / (short + ".git"))
        if loose:
            unpack(repo)
        head = git(repo, "rev-parse", tag + "^{commit}").decode().strip()
        parents = {}
        for line in git(repo, "rev-list", "--parents", head).decode().splitlines():
            parents[line.split()[0]] = line.split()[1:]
        chain = git(repo, "rev-list", "--first-parent", head).decode().split()
        n = len(chain)
        # The whole chain, then seven ranges of a fifth of it at even starts.
        spans = [(n - 1, 0)] + [(k * n // 10 + n // 5, k * n // 10) for k in range(7)]
        ranges, equal = [], 0
        for i, (old, new) in enumerate(spans):
            tag_name, ref = f"lp-{i}", f"lp-old-{i}"
            git(repo, "-c", "user.name=a", "-c", "user.email=a@b", "tag", "-f", "-a", "-m", "m", tag_name, chain[new])
            git(repo, "branch", "-f", ref, chain[old])
            git(repo, "pack-refs", "--all")
            want = git(repo, "rev-list", "--first-parent", f"{ref}..{tag_name}").decode().split()
            got = walk(repo, ref, tag_name)
            equal += got[::-1] == want
            ranges.append((chain[old], chain[new], want))

        on_chain = set(chain)
        ids, graph = {}, []

        def position(commit):
            if commit not in ids:
                ids[commit] = len(graph)
                graph.append([])
            return ids[commit]

        for commit in reversed(chain):
            named = [position(p) for p in parents[commit]]
            graph[position(commit)] = named
        data = {"Parents": graph, "Ranges": [
            {"Old": ids[o], "New": ids[n_], "List": [ids[c] for c in want]} for o, n_, want in ranges]}
        (OUT / (short + ".json.gz")).write_bytes(gzip.compress(
            json.dumps(data, separators=(",", ":")).encode(), compresslevel=9, mtime=0))

        sides = [p for c in chain for p in parents[c][1:] if p not in on_chain]
        off = [walk(repo, p, head) for p in (sides[0], sides[len(sides) // 2], sides[-1])]
        depth = 100
        shallow = clone(name, tag, work / (short + "-shallow.git"), f"--depth={depth}")
        boundary = walk(shallow, chain[-1], head)
        merges = sum(len(parents[c]) > 1 for c in chain)
        report.append({"project": name, "tag": tag, "commit": head, "loose": loose, "chain": n, "merges": merges,
                       "ranges": len(ranges), "equal": equal, "listed": sum(len(r[2]) for r in ranges),
                       "off_chain_refused": sum(o == ["old-not-on-chain"] for o in off),
                       "shallow_depth": depth, "shallow": boundary[:1]})
    print(json.dumps(report, indent=1))


if __name__ == "__main__":
    main()
