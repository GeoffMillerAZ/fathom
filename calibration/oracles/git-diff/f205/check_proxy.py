import json
import sys

from acquire import ROOT, git, inputs

checked = 0
for name in inputs():
    receipt = ROOT / "counts" / f"{name}.json"
    assert receipt.exists(), name
    rows = json.loads(receipt.read_bytes())["population"]
    samples = [row for row in rows if not row["submodule_or_vcs"] and not row["other_hidden"]]
    if not samples:
        continue
    for row in (samples[0], samples[-1]):
        for side in ("old", "new"):
            repo = ROOT / "repos" / name
            listing = git(repo, "ls-tree", "-r", "-t", "-z", row[side]).stdout
            metadata = [line.split(b"\t", 1)[0].split() for line in listing.split(b"\0") if line]
            assert len(metadata) == row[side + "_entries"], (name, row[side])
            assert sum(mode in (b"100644", b"100755", b"120000") for mode, *_ in metadata) == row[side + "_files"], (name, row[side])
            checked += 1
print(f"PASS independent git ls-tree -r -t comparison on {checked} roots from clear pairs.")
