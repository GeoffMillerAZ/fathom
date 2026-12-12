import argparse
from collections import Counter, defaultdict
from functools import lru_cache
import json
from pathlib import Path
import subprocess

from acquire import ROOT, ENV, disk_check, git, inputs

ENTRY_LIMIT = 16384
FILE_LIMIT = 4096
FILE_BYTES = 2 * 1024 * 1024
PAIR_LIMIT = 2000
REGULAR = {b"100644", b"100755"}
IDENTITY_MODES = REGULAR | {b"120000"}
VCS = {b".git", b".hg", b".svn", b".bzr"}

def valid_name(name):
    try:
        return not any(ord(c) < 32 or 127 <= ord(c) <= 159 for c in name.decode("utf-8"))
    except UnicodeDecodeError:
        return False

def eligible_path(path):
    return all(valid_name(name) and name not in VCS for name in path.split(b"/"))

def parse_raw(raw):
    cells = raw.split(b"\0")
    assert cells[-1] == b"" and len(cells) % 2 == 1
    for meta, name in zip(cells[0:-1:2], cells[1::2]):
        old_mode, new_mode, old_id, new_id, code = meta.split()
        assert old_mode.startswith(b":") and code in (b"A", b"D", b"M", b"T")
        yield name, code, (old_mode[1:], old_id), (new_mode, new_id)

def is_group(removed_count, added_count):
    return removed_count and added_count and max(removed_count, added_count) > 1

def exact_oracle(data):
    records = iter(data.split(b"\0"))
    for code in records:
        if code == b"":
            break
        name = next(records)
        if code == b"R100":
            yield name, next(records)
        else:
            assert code in (b"A", b"D", b"M", b"T"), code

class Trees:
    def __init__(self, repo):
        self.pipe = subprocess.Popen(
            ["git", "-C", str(repo), "cat-file", "--batch"],
            env=ENV, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
        )
        self.children = lru_cache(maxsize=12000)(self.children)
        self.counts = lru_cache(maxsize=50000)(self.counts)
        self.holders = lru_cache(maxsize=20000)(self.holders)

    def close(self):
        self.pipe.stdin.close()
        assert self.pipe.wait() == 0
        self.pipe.stdout.close()

    def children(self, tree_id):
        self.pipe.stdin.write(tree_id + b"\n")
        self.pipe.stdin.flush()
        oid, kind, length = self.pipe.stdout.readline().split()
        assert (oid, kind) == (tree_id, b"tree")
        raw = self.pipe.stdout.read(int(length))
        assert len(raw) == int(length) and self.pipe.stdout.read(1) == b"\n"
        result = {}
        start = 0
        while start < len(raw):
            split = raw.index(b" ", start)
            end = raw.index(b"\0", split + 1)
            mode = int(raw[start:split], 8)
            if mode & 0o170000 == 0o100000:
                mode = 0o100755 if mode & 0o100 else 0o100644
            result[raw[split + 1:end]] = (format(mode, "o").encode(), raw[end + 1:end + 21].hex().encode())
            start = end + 21
        assert start == len(raw)
        return result

    def counts(self, tree_id, root):
        children = self.children(tree_id)
        entries, files = len(children), 0
        submodule = vcs_dir = other_hidden = False
        if not root and b".git" in children:
            return entries, files, submodule, True, other_hidden
        for name, (mode, oid) in children.items():
            if name in VCS:
                vcs_dir |= mode == b"40000"
                other_hidden |= name != b".git" or not root
            elif not valid_name(name):
                other_hidden = True
            elif mode == b"40000":
                sub_entries, sub_files, links, vcs, hidden = self.counts(oid, False)
                entries += sub_entries
                files += sub_files
                submodule |= links
                vcs_dir |= vcs
                other_hidden |= hidden
            elif mode == b"160000":
                # The original git materializer represents a gitlink as a directory with a .git marker.
                submodule = True
                entries += 1
            elif mode in IDENTITY_MODES:
                files += 1
            else:
                raise ValueError(f"Unrecognized tree mode {mode!r}")
        return entries, files, submodule, vcs_dir, other_hidden

    def holders(self, tree_id, identity):
        paths = []
        for name, (mode, oid) in self.children(tree_id).items():
            if mode == b"40000":
                paths.extend(name + b"/" + item for item in self.holders(oid, identity))
            elif (mode, oid) == identity:
                paths.append(name)
        return paths

def select_pairs(repo, pin, registered, limit=PAIR_LIMIT):
    shallow = repo / "shallow"
    boundaries = set(shallow.read_bytes().splitlines()) if shallow.exists() else set()
    log = git(repo, "log", "--first-parent", "--format=%H%x09%P%x09%T", pin + "^{commit}").stdout
    commits = [line.split(b"\t") for line in log.splitlines()]
    trees = {commit: tree for commit, _, tree in commits}
    result = []
    for commit, parents, tree in commits:
        parent_list = parents.split()
        if not parent_list and commit in boundaries:
            raise ValueError(f"shallow history at {commit!r}, after {len(result)} usable pairs")
        if len(parent_list) != 1:
            continue
        parent = parent_list[0]
        old_tree = trees[parent]
        if old_tree == tree:
            continue
        result.append((parent, commit, old_tree, tree))
        if len(result) == limit:
            break
    assert [(a.decode(), b.decode()) for a, b, _, _ in result[:40]] == registered
    return result

def find_candidates(repo, trees, old, new, old_tree, new_tree):
    removed, added = defaultdict(list), defaultdict(list)
    raw = git(repo, "diff-tree", "-r", "--no-commit-id", "--raw", "--no-abbrev", "--no-renames",
              "-z", old, new).stdout
    assert raw, (old, new)
    for path, code, before, after in parse_raw(raw):
        if eligible_path(path):
            if code == b"A" and after[0] in IDENTITY_MODES:
                added[after].append(path)
            elif code == b"D" and before[0] in IDENTITY_MODES:
                removed[before].append(path)
    moves, groups = {}, {}
    for identity in removed.keys() & added.keys():
        sources, destinations = removed[identity], added[identity]
        if is_group(len(sources), len(destinations)):
            groups[identity] = sources, destinations
        elif not set(trees.holders(old_tree, identity)).intersection(trees.holders(new_tree, identity)):
            moves[identity] = sources, destinations
    if moves:
        oracle = set(exact_oracle(git(repo, "diff", "-M100%", "--name-status", "-z", old, new).stdout))
        moves = {identity: pair for identity, pair in moves.items() if (pair[0][0], pair[1][0]) in oracle}
    return moves, groups

def sizes(repo, object_ids):
    args = ["git", "-C", str(repo), "cat-file", "--batch-check=%(objectname) %(objecttype) %(objectsize)"]
    ids = sorted(object_ids)
    data = b"".join(oid + b"\n" for oid in ids)
    def lookup():
        output = subprocess.run(args, input=data, env=ENV, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, check=True).stdout
        values, missing = {}, []
        for line in output.splitlines():
            oid, kind, *size = line.split()
            if kind == b"missing":
                missing.append(oid)
            else:
                assert kind == b"blob" and len(size) == 1
                values[oid] = int(size[0])
        assert set(values) | set(missing) == set(ids)
        return values, missing
    values, missing = lookup()
    if missing:
        disk_check()
        request = b"".join(oid + b"\n" for oid in missing)
        cmd = ["git", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
               "-c", "fetch.negotiationAlgorithm=noop", "-C", str(repo), "fetch",
               "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules",
               "origin", "--stdin"]
        receipt = subprocess.run(cmd, input=request, env=ENV, stdout=subprocess.PIPE,
                                 stderr=subprocess.PIPE, timeout=300)
        if receipt.returncode:
            raise RuntimeError(f"candidate size lookup: {receipt.stderr.decode(errors='replace')}")
        disk_check()
        values, missing = lookup()
        assert not missing, f"candidate size lookup failed for {missing!r}"
    return values

def metric():
    return dict(pairs=0, rename_pairs=0, renames=0, rename_max=0,
                group_pairs=0, groups=0, group_max=0)

def add(metric, renames, groups):
    metric["pairs"] += 1
    metric["rename_pairs"] += bool(renames)
    metric["renames"] += renames
    metric["rename_max"] = max(metric["rename_max"], renames)
    metric["group_pairs"] += bool(groups)
    metric["groups"] += groups
    metric["group_max"] = max(metric["group_max"], groups)

def run(name, pin, registered, repo, control=False):
    disk_check()
    trees = Trees(repo)
    pairs = []
    candidate_ids = set()
    try:
        for old, new, old_tree, new_tree in select_pairs(repo, pin, registered, 40 if control else PAIR_LIMIT):
            count_old = trees.counts(old_tree, True)
            count_new = trees.counts(new_tree, True)
            moves, groups = find_candidates(repo, trees, old, new, old_tree, new_tree)
            candidate_ids.update(oid for _, oid in moves.keys() | groups.keys())
            pairs.append((old, new, count_old, count_new, moves, groups))
    finally:
        trees.close()
    byte_sizes = sizes(repo, candidate_ids)
    strata = {key: metric() for key in ("all", "proxy", "submodule_or_vcs", "proxy_submodule_or_vcs",
                                       "other_hidden", "proxy_other_hidden", "proxy_clear")}
    oversize = []
    population = []
    for old, new, count_old, count_new, moves, groups in pairs:
        proxy = all(entries <= ENTRY_LIMIT and files <= FILE_LIMIT
                    for entries, files, _, _, _ in (count_old, count_new))
        submodule_or_vcs = any(links or vcs for _, _, links, vcs, _ in (count_old, count_new))
        other_hidden = any(hidden for _, _, _, _, hidden in (count_old, count_new))
        classified = []
        for tag, rows in (("C3", moves), ("C4", groups)):
            kept = 0
            for (mode, oid), (removed, added) in sorted(rows.items()):
                if byte_sizes[oid] > FILE_BYTES:
                    oversize.append(dict(
                        old=old.decode(), new=new.decode(), kind=tag, mode=mode.decode(),
                        blob=oid.decode(), size=byte_sizes[oid], proxy=proxy,
                        removed=[path.decode("utf-8") for path in removed],
                        added=[path.decode("utf-8") for path in added]))
                else:
                    kept += 1
            classified.append(kept)
        add(strata["all"], *classified)
        if proxy:
            add(strata["proxy"], *classified)
        if submodule_or_vcs:
            add(strata["submodule_or_vcs"], *classified)
            if proxy:
                add(strata["proxy_submodule_or_vcs"], *classified)
        elif other_hidden:
            add(strata["other_hidden"], *classified)
            if proxy:
                add(strata["proxy_other_hidden"], *classified)
        elif proxy:
            add(strata["proxy_clear"], *classified)
        population.append(dict(old=old.decode(), new=new.decode(), old_entries=count_old[0],
                               new_entries=count_new[0], old_files=count_old[1], new_files=count_new[1],
                               proxy=proxy, submodule_or_vcs=submodule_or_vcs,
                               other_hidden=other_hidden, renames=classified[0], groups=classified[1]))
    return dict(repo=name, pin=pin, strata=strata, oversize=oversize, population=population,
                candidate_ids=len(candidate_ids))

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--control", action="store_true")
    parser.add_argument("subject", nargs="+")
    options = parser.parse_args()
    sources = inputs()
    output = ROOT / ("controls" if options.control else "counts")
    output.mkdir(exist_ok=True)
    for name in options.subject:
        _, pin, registered = sources[name]
        repo = ROOT / "repos" / name
        assert (ROOT / "fetch" / f"{name}.json").exists()
        path = output / f"{name}.json"
        if path.exists() and not options.control:
            continue
        result = run(name, pin, registered, repo, options.control)
        temp = path.with_suffix(".tmp")
        temp.write_text(json.dumps(result, sort_keys=True, separators=(",", ":")) + "\n")
        temp.replace(path)
        print(name, json.dumps(result["strata"]["all"]), json.dumps(result["strata"]["proxy"]), flush=True)
