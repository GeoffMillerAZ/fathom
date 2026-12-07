"""Freeze either operator's two sealed subjects without opening the product."""

import argparse
import json
from pathlib import Path

from selection import changed, git


def freeze(manifest):
    submitted = manifest["subjects"]
    if len(submitted) != 2 or len({site["label"] for site in submitted}) != 2:
        raise ValueError("expected two distinct operator subject labels")
    selection = []
    for site in submitted:
        root, pin = Path(site["root"]).resolve(), site["pin"]
        if git(root, "rev-parse", f"{pin}^{{commit}}").decode().strip() != pin:
            raise ValueError(f"{site['label']}: pin must name the peeled commit")
        commits = git(root, "log", "--first-parent", "-n", "200", "--format=%H",
                      pin, "--", "*.md").decode().splitlines()
        if len(set(commits)) != 200:
            raise ValueError(f"{site['label']}: expected 200 distinct Markdown commits")
        selection.append({"name": site["label"], "pin": pin, "root": str(root),
                          "commits": commits, "files": [row for commit in commits
                                                      for row in changed(root, commit)]})
    return {"selection": selection}


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("manifest", type=Path)
    p.add_argument("out", type=Path)
    args = p.parse_args()
    with args.out.open("x") as target:
        json.dump(freeze(json.loads(args.manifest.read_bytes())), target, indent=2)
        target.write("\n")
