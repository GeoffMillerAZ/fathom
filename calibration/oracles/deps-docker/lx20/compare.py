#!/usr/bin/env python3
"""Compare Dockerfile semantic family counts per file on the frozen dependency corpus."""
from hashlib import sha256
from pathlib import Path
import collections
import json
import re
import subprocess
import sys

base, native_bin, lang_bin = map(lambda p: Path(p).resolve(), sys.argv[1:])

pins = json.loads(Path("calibration/oracles/deps-docker/pins.json").read_bytes())
pattern = re.compile(pins["selection"])
families = ("stages", "from-stage", "from-defaulted", "from-unknown", "copy-from",
            "copy-from-prior-stage", "mount-from", "mount-from-prior-stage", "global-arg",
            "stage-arg", "env", "heredocs")
def counts_of(result):
    counts = collections.Counter()
    if not result or result["dialect"] != "dockerfile" or result["skipped"]:
        counts["unrouted"] = 1
        return counts
    counts["incomplete"] = int(result["incomplete"])
    for fact in result["facts"]:
        key, value = fact["key"], fact["value"]
        if key == "docker.stage.index":
            counts["stages"] += 1
        elif key.startswith("docker.arg."):
            counts["stage-arg" if fact["entity"] else "global-arg"] += 1
        elif key.startswith("docker.env."):
            counts["env"] += 1
        elif key.startswith("docker.heredoc.") and key.endswith(".name"):
            counts["heredocs"] += 1
        elif key == "image.value_class":
            if value == "defaulted":
                counts["from-defaulted"] += 1
            elif value in ("expression", "unknown"):
                counts["from-unknown"] += 1
    for ref in result["references"]:
        if ref["edge"] in ("docker.copy_from", "docker.mount_from"):
            kind = ref["edge"].removeprefix("docker.").replace("_", "-")
            counts[kind] += 1
            if ref["to_key"]:
                counts[kind + "-prior-stage"] += 1
        elif ref["edge"] == "docker.from_stage" and ref["to_key"]:
            counts["from-stage"] += 1
    for unknown in result["unresolved"]:
        if unknown["edge"] in ("docker.copy_from", "docker.mount_from"):
            counts[unknown["edge"].removeprefix("docker.").replace("_", "-")] += 1
    return counts


pooled = collections.Counter()
for pin in pins["subjects"]:
    root = base / "corpus" / "first" / pin["name"]
    listing = subprocess.check_output(["git", "-C", root, "ls-files", "--stage", "-z"])
    files = []
    for row in filter(None, listing.split(b"\0")):
        meta, item = row.split(b"\t", 1)
        name = item.decode()
        if meta.split()[0] in (b"100644", b"100755") and pattern.fullmatch(Path(name).name):
            files.append(name)
    files.sort()
    digest = sha256(("\0".join(files) + "\0").encode()).hexdigest()
    assert len(files) == pin["files"] and digest == pin["selection_sha256"]
    assert subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"]).decode().strip() == pin["commit"]
    response = subprocess.run([lang_bin, "extract", "-in-process", "-root", root, *files],
                              stdout=subprocess.PIPE, check=True)
    product = {row["path"]: counts_of(row["result"]) for row in json.loads(response.stdout)["files"]}
    counts = collections.Counter(selected=len(files))
    mismatch = {}
    for name in files:
        native = json.loads(subprocess.check_output([native_bin, root/name]))
        factual = product[name]
        if not native.get("parsed"):
            counts["native-rejected"] += 1
            continue
        if factual.get("unrouted"):
            counts["not-routed"] += 1
            continue
        counts["comparable"] += 1
        if factual.get("incomplete"):
            counts["product-incomplete"] += 1
        for family in families:
            a,b = native.get(family,0), factual.get(family,0)
            counts[family+".native"] += a
            counts[family+".product"] += b
            if a!=b:
                counts[family+".differing-files"] += 1
                mismatch.setdefault(name, {})[family] = [a,b]
    (base/f"{pin['name']}-mismatches.json").write_text(json.dumps(mismatch, sort_keys=True, indent=2))
    print(json.dumps(counts,sort_keys=True))
    pooled.update(counts)
print("pooled", json.dumps(pooled,sort_keys=True))
