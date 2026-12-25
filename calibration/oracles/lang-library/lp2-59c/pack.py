"""Pack a label sheet, or print it back. usage: python3 -I pack.py pack|unpack DIR

The sheet of DIR is stored in two files. sheet.tsv holds the pair rows without the commit, which subjects.json
names. keys.tsv holds the written and read rows, one line for each repository, kind and label. `unpack` prints the
bytes that digests.txt of DIR records. `pack` reads a full sheet.tsv, as label.py writes it, and replaces it."""

import collections
import hashlib
import json
import pathlib
import sys

HEAD = "repository\tcommit\tkind\tkey\twriter\tline\treader\tline\tlabel\n"


def pack(here):
    pairs, keys = [], collections.defaultdict(list)
    for line in (here / "sheet.tsv").read_text().splitlines()[1:]:
        repository, _, kind, key, *rest = line.split("\t")
        if kind == "pair":
            pairs.append("\t".join([repository, key, *rest]) + "\n")
        else:
            keys[repository, kind, rest[-1]].append(key)
    (here / "sheet.tsv").write_text("repository\tkey\twriter\tline\treader\tline\tlabel\n" + "".join(pairs))
    lines = ["\t".join([*at, ",".join(found)]) + "\n" for at, found in sorted(keys.items())]
    (here / "keys.tsv").write_text("repository\tkind\tlabel\tkeys\n" + "".join(lines))


def unpack(here):
    """The full sheet, in the order sheet.py writes it."""
    subjects = json.loads((here / "subjects.json").read_text())
    order = {s["repository"]: (i, s["revision"]) for i, s in enumerate(subjects)}
    rows = []
    for line in (here / "sheet.tsv").read_text().splitlines()[1:]:
        repository, key, *rest = line.split("\t")
        rows.append([repository, order[repository][1], "pair", key, *rest])
    for line in (here / "keys.tsv").read_text().splitlines()[1:]:
        repository, kind, label, found = line.split("\t")
        rows += [[repository, order[repository][1], kind, key, "", "", "", "", label] for key in found.split(",")]
    # The hash is of the row before its label was filled.
    rows.sort(key=lambda r: (order[r[0]][0], r[3], hashlib.sha256("\t".join(r[:8]).encode()).hexdigest()))
    return HEAD + "".join("\t".join(r) + "\n" for r in rows)


if __name__ == "__main__":
    action, folder = sys.argv[1], pathlib.Path(sys.argv[2])
    if action == "pack":
        pack(folder)
    else:
        sys.stdout.write(unpack(folder))
