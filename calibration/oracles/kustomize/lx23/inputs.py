#!/usr/bin/env python3
"""Compare typed inputs per pinned Kustomization. Print aggregate counts only."""

from collections import Counter, defaultdict
import json
from pathlib import Path
import subprocess
import sys

from compare import pinned_files, product_projection, read_pinned_pair


def image_parts(image):
    yield image.get("name", ""), "untagged"
    if "newName" in image:
        yield image["newName"], "untagged"
    if "newTag" in image:
        yield "image:" + image["newTag"], "tag"
    if "digest" in image:
        yield "image@" + image["digest"], "digest"


def parse_images(truth, parser):
    names = sorted({value for doc in truth for r in (doc["Inputs"] or []) if "Image" in r
                    for value, _ in image_parts(r["Image"])})
    parsed = json.loads(subprocess.check_output([parser], input=json.dumps(names).encode()))
    return {name: parts["pin_class"] for name, parts in zip(names, parsed, strict=True)}


def expected_rows(rows, classes, path):
    owners = Counter((r["Image"].get("name"), r["Line"]) for r in rows if r["Field"] == "images")
    expected = Counter()
    for row in rows:
        field, line = row["Field"], row["Line"]
        owner = Path(path).name
        pin = "unknown"
        if "Image" in row:
            kind = "image"
            image = row["Image"]
            if field == "images":
                owner = image["name"]
            ambiguous = field == "images" and owners[owner, line] > 1
            if not ambiguous and "tagSuffix" not in image and all(
                    classes[value] == want for value, want in image_parts(image)):
                if "digest" in image:
                    if image["digest"].startswith("sha256:"):
                        pin = "digest"
                elif "newTag" in image:
                    pin = "tag"
        elif row.get("Remote"):
            kind = "kustomize-remote"
        else:
            kind = "helm-chart"
        expected[kind, "kustomize." + field, line, "kustomization." + owner, pin, row.get("Chart", "")] += 1
    return expected


def actual_row(row):
    site = row["source"]
    return row["kind"], site["fact"], site["line"], site["entity"], row["pin_class"], row["reference"]


def grade(paths, truth, extraction, inventory, parser):
    products = {f["path"]: f["result"] for f in extraction["files"]}
    if (inventory["files_read"] != len(paths) or len(extraction["files"]) != len(paths)
            or set(products) != set(paths)):
        raise ValueError("unexpected file population")
    skipped = {s["path"] for s in inventory["skipped"]}
    observed = defaultdict(Counter)
    for item in inventory["inputs"]:
        path = item["source"]["path"]
        if path not in products:
            raise ValueError("unexpected inventory path")
        observed[path][actual_row(item)] += 1
    classes = parse_images(truth, parser)
    counts = Counter(selected=len(paths))
    for path, doc in zip(paths, truth, strict=True):
        product = products[path]
        if not doc["Decoded"]:
            counts["native_rejected"] += 1
            counts["ungraded_inputs"] += observed[path].total()
        elif (path in skipped or not product_projection(product) or product.get("incomplete")):
            counts["outside_dispatch"] += 1
        else:
            expected = expected_rows(doc["Inputs"], classes, path)
            actual = observed[path]
            counts["matched"] += expected == actual
            counts["with_inputs"] += bool(expected)
            counts["matched_records"] += (expected & actual).total()
            counts["missing"] += (expected - actual).total()
            counts["extra"] += (actual - expected).total()
            for (kind, _, _, _, pin, _) in expected.elements():
                counts[kind + "." + pin] += 1
    return counts


def main(cache, native, parser, cli):
    pins = json.loads(Path("calibration/oracles/kustomize/pins.json").read_bytes())
    pooled = Counter()
    for index, pin in enumerate(pins["subjects"], 1):
        pair = read_pinned_pair(*pinned_files(cache, pin), native, cli, inventory=True)
        counts = grade(*pair, parser)
        print(index, json.dumps(counts, sort_keys=True))
        pooled.update(counts)
    print("pooled", json.dumps(pooled, sort_keys=True))
    if pooled["missing"] or pooled["extra"] or not pooled["matched_records"]:
        raise SystemExit(1)


if __name__ == "__main__":
    if len(sys.argv) != 5:
        raise SystemExit("usage: inputs.py KUSTOMIZE_CACHE NATIVE_ORACLE IMAGE_ORACLE FATHOM_LANG")
    main(*(Path(arg).resolve() for arg in sys.argv[1:]))
