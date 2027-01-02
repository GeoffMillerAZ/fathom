#!/usr/bin/env python3
"""Compare source-declaration counts and grade scalar resource spans on the pinned subjects."""

from collections import Counter, defaultdict
import json
import re
from pathlib import Path
import subprocess
import sys
import tempfile

def product_projection(r):
    if not r or r["dialect"] != "kustomize" or r["skipped"]:
        return None
    indexes = defaultdict(set)
    transforms = set()
    for key in [v["key"] for v in r["facts"]] + [u["edge"] for u in r["unresolved"]]:
        if not key.startswith("kustomize."):
            continue
        arr = key.split(".")
        if arr[1] == "transform" and arr[2] in ("namePrefix", "nameSuffix", "namespace"):
            transforms.add(arr[2])
        elif len(arr) > 2 and arr[2].isdigit():
            indexes[arr[1]].add(arr[2])
    out = {kind: len(ids) for kind, ids in indexes.items()}
    out["identity-transforms"] = len(transforms)
    return out

RESOURCE_EDGE = re.compile(r"kustomize[.](resources|bases|components)[.][0-9]+")
RESOURCE_PATH = re.compile(r"kustomize[.](resources|bases|components)[.][0-9]+[.]path")
IDENTITY_TRANSFORM = re.compile(r"kustomize[.]transform[.](namePrefix|nameSuffix|namespace)")
REMOTE_PATH = re.compile(r"(?i)^(?:[a-z][a-z0-9+.-]*::|[a-z][a-z0-9+.-]*://|git@|github[.]com[/:]|gitlab[.]com[/:]|bitbucket[.]org[/:])")


def exact_records(truth, result):
    expected_paths = Counter()
    expected_remote = Counter()
    for item in truth["ScalarResourceSpans"]:
        key = f"kustomize.{item['Field']}.{item['Index']}"
        value = item["Name"]
        if REMOTE_PATH.match(value):
            expected_remote[key, item["Line"], "remote"] += 1
        else:
            expected_paths[key + ".path", value, item["Line"]] += 1

    actual_paths = Counter((fact["key"], fact["value"], fact["line"])
                           for fact in result["facts"] if RESOURCE_PATH.fullmatch(fact["key"]))
    actual_remote = Counter((edge["edge"], edge["line"], edge["reason"])
                             for edge in result["unresolved"]
                             if RESOURCE_EDGE.fullmatch(edge["edge"]) and edge["reason"] == "remote")
    expected_transforms = Counter(truth["Transforms"].items())
    actual_transforms = Counter((match[1], fact["value"]) for fact in result["facts"]
                                 if (match := IDENTITY_TRANSFORM.fullmatch(fact["key"])))
    selectors = {item["Prefix"]: item["Fields"] for item in truth["PatchSelectors"]}
    expected_selectors = Counter((prefix + "." + key, value)
                                 for prefix, fields in selectors.items() for key, value in fields.items())
    actual_selectors = Counter((fact["key"], fact["value"]) for fact in result["facts"]
                               if fact["key"].rpartition(".")[0] in selectors)
    return (
        ("patch-selector-value", expected_selectors, actual_selectors),
        ("path-record", expected_paths, actual_paths),
        ("remote-record", expected_remote, actual_remote),
        ("transform-value", expected_transforms, actual_transforms),
    )


def pinned_files(cache, pin):
    key = pin["repository"].replace("/", "--") + "--" + pin["sha"][:12]
    checkout = cache / "git-subjects" / key
    root = checkout / pin.get("subpath", ".")
    revision = subprocess.check_output(["git", "-C", checkout, "rev-parse", "HEAD"]).decode().strip()
    dirty = subprocess.check_output(["git", "-C", checkout, "status", "--porcelain", "--untracked-files=all"])
    if revision != pin["sha"] or dirty:
        raise RuntimeError("expected a clean pinned subject")
    wanted = {"kustomization.yaml", "kustomization.yml", "Kustomization"}
    files = []
    for row in filter(None, subprocess.check_output(["git", "-C", checkout, "ls-tree", "-r", "-z", pin["sha"]]).split(b"\0")):
        meta, path = row.split(b"\t", 1)
        file = checkout / path.decode()
        if file.name in wanted and file.is_relative_to(root) and meta.split()[0] in (b"100644", b"100755"):
            files.append((file.relative_to(root).as_posix(), meta.split()[2].decode()))
    files.sort()
    return checkout, root, files


def read_pinned_pair(checkout, root, files, native, cli, *, inventory=False):
    # Use the same verified bytes for both tools. Only selected Kustomizations
    # are needed, since this proof covers source declarations.
    with tempfile.TemporaryDirectory(prefix="lx23-pinned-") as directory:
        snapshot = Path(directory)
        for file, blob in files:
            pinned = subprocess.check_output(["git", "-C", checkout, "cat-file", "blob", blob])
            if (root / file).read_bytes() != pinned:
                raise RuntimeError("input bytes differ from pinned subject")
            output = snapshot / file
            output.parent.mkdir(exist_ok=True, parents=True)
            output.write_bytes(pinned)
        paths = [file for file, _ in files]
        truth = json.loads(subprocess.check_output([native, *(snapshot / f for f in paths)]))
        command = [cli, "extract", "-in-process", "-root", snapshot, *paths]
        result = json.loads(subprocess.check_output(command))
        if inventory:
            report = json.loads(subprocess.check_output([cli, "inventory", "-root", snapshot]))
            return paths, truth, result, report
    return paths, truth, result


def main(cache, native, cli):
    pins = json.loads(Path("calibration/oracles/kustomize/pins.json").read_bytes())
    total = Counter()
    for i, pin in enumerate(pins["subjects"], 1):
        checkout, root, files = pinned_files(cache, pin)
        files, truth, result = read_pinned_pair(checkout, root, files, native, cli)
        data_by_path = {file["path"]: file["result"] for file in result["files"]}
        if len(result["files"]) != len(files) or set(data_by_path) != set(files):
            raise RuntimeError("product response does not match the pinned file population")
        observed = {file: product_projection(result) for file, result in data_by_path.items()}
        counts = Counter(selected=len(files))
        for file, t in zip(files, truth, strict=True):
            product = observed[file]
            if not t["Decoded"]:
                counts["native-decode-refused"] += 1
            elif product is None:
                counts["outside-dispatch"] += 1
                counts["outside-dispatch:" + Path(file).name] += 1
            else:
                counts["compared"] += 1
                agrees = True
                for family, expected in t["Entries"].items():
                    count = product.get(family, 0)
                    counts[family + ":native"] += expected
                    counts[family + ":product"] += count
                    if expected != count:
                        counts[family + ":disagreements"] += 1
                        agrees = False

                spans = Counter((sym["name"], sym["line"], sym["end_line"])
                                for sym in data_by_path[file]["symbols"] if sym["kind"] == "KustomizeResource")
                native_spans = Counter((item["Name"], item["Line"], item["Line"])
                                       for item in t["ScalarResourceSpans"])
                counts["resource-span-comparable"] += native_spans.total()
                counts["resource-span-exact"] += (native_spans & spans).total()
                counts["resource-span-native-ungraded"] += t["ResourceSpanUngraded"]
                counts["all-counts-agree"] += agrees
                for kind, expected, actual in exact_records(t, data_by_path[file]):
                    counts[kind + ":matched"] += (expected & actual).total()
                    counts[kind + ":missing"] += (expected - actual).total()
                    counts[kind + ":extra"] += (actual - expected).total()
        print(i, json.dumps(counts, sort_keys=True))
        total.update(counts)
    print("pooled", json.dumps(total, sort_keys=True))


if __name__ == "__main__":
    if len(sys.argv) != 4:
        raise SystemExit("usage: compare.py KUSTOMIZE_CACHE NATIVE_ORACLE FATHOM_LANG")
    main(*(Path(arg).resolve() for arg in sys.argv[1:]))
