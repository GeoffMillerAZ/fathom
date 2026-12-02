#!/usr/bin/env python3
"""Compare exact Kustomize file endpoints against the effective native graph."""

from collections import Counter
import json
from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import manifests
import run_native


def audit_link_sites(links, ledger):
    if set(ledger) != set(range(len(links))):
        raise RuntimeError("graph evidence must classify every emitted link site")
    counts = Counter(emitted=len(links))
    for index, link in enumerate(links):
        disposition, edge, reason = ledger[index]
        if edge != link["edge"]:
            raise RuntimeError("link evidence edge differs from its emitted row")
        if link["status"] == "unknown":
            if disposition != "unknown" or reason != link["reason"]:
                raise RuntimeError("unknown link reason differs from its emitted row")
            counts[f"unknown:{edge}:{reason}"] += 1
        elif link["status"] != "linked" or disposition not in {"matched", "ungraded", "disagreed"}:
            raise RuntimeError("unexpected link evidence disposition")
        elif reason:
            counts[f"{disposition}:{reason}"] += 1
        counts[disposition] += 1
    return counts


def reconcile_link_sites(response, score_rows, native_roots, expected):
    remaining = expected.copy()
    ledger = {}
    ungraded = []
    disagreed = []
    for site, entry in score_rows:
        edge = entry["edge"]
        if entry["status"] == "unknown":
            ledger[site] = ("unknown", edge, entry["reason"])
            continue
        pair = (entry["from"]["path"], entry["to"]["path"])
        if entry["strategy"] != "repo-path" or edge not in {"resource", "base", "component", "patch"}:
            reason = "outside-oracle-edge-scope"
        elif pair[0] not in native_roots:
            reason = "outside-effective-roots"
        else:
            if remaining[pair] > 0:
                remaining[pair] -= 1
                ledger[site] = ("matched", edge, "")
            else:
                disagreed.append(pair)
                ledger[site] = ("disagreed", edge, "no-native-endpoint")
            continue
        ungraded.append((*pair, reason))
        ledger[site] = ("ungraded", edge, reason)

    # Score rows can be filtered or regrouped. The replay's original wire
    # response is the independent denominator and occurrence order.
    counts = audit_link_sites(json.loads(response)["links"], ledger)
    return counts, +remaining, ungraded, disagreed


def compare(cache, product, output):
    output.mkdir(parents=True, exist_ok=True)
    native_dir = cache / "kustomize-r1" / "native"
    manifest_dir = cache / "kustomize-r1" / "manifests"
    recipe = manifests.recipe_body()
    receipt = json.loads((native_dir / "before-summary.json").read_bytes())
    pins = run_native.pins()["subjects"]
    if (receipt["pins_sha256"] != run_native.digest(run_native.PINS_PATH)
            or receipt["native_bin_sha256"] != run_native.NATIVE_SHA256 or receipt["phase"] != "before"):
        raise RuntimeError("native graph summary does not match the pinned oracle")
    total = Counter()
    for index, (pin, proof) in enumerate(zip(pins, receipt["subjects"], strict=True), 1):
        subject = run_native.checkout(cache, pin)
        name = run_native.slug(pin)
        expected_manifest = json.loads((manifest_dir / (name + "-before.json")).read_bytes())
        current = manifests.manifest(cache, "lx23-links", pin, recipe)
        if any(current[key] != value for key, value in expected_manifest.items()):
            raise RuntimeError("product input differs from the native input manifest")
        stem = native_dir / (name + "-before")
        if proof["subject_sha"] != pin["sha"] or proof["subpath"] != pin.get("subpath", "."):
            raise RuntimeError("native graph subject does not match the pinned tree")
        for suffix, identity in ((".json", "oracle_sha256"), (".files", "files_sha256"), (".receipt", "receipt_sha256")):
            if run_native.digest(stem.with_suffix(suffix)) != proof[identity]:
                raise RuntimeError("native graph output differs from its recorded hash")
        native = json.loads(stem.with_suffix(".json").read_bytes())
        native_roots = set(run_native.paths_file(stem.with_suffix(".files")))
        expected = Counter((r["path"], r["to_path"]) for r in native["cross_references"])
        proc = subprocess.run([product, "links", "-root", subject, "-family", "kustomize"],
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=40)
        result = json.loads(proc.stdout)
        if result["schema_version"] != 1:
            raise RuntimeError("unexpected links schema version")
        if proc.returncode and b"links tree read incomplete; see skipped paths" not in proc.stderr:
            raise RuntimeError("unexpected links failure")
        after = manifests.manifest(cache, "lx23-links-after", pin, recipe)
        if current != after:
            raise RuntimeError("product graph run changed the source input manifest")
        (output / f"subject-{index}.json").write_bytes(proc.stdout)

        counts = Counter(files_read=result["files_read"], native_pairs=expected.total(),
                         partial_tree_reads=bool(proc.returncode))
        for entry in result["skipped"]:
            counts["skipped:" + entry["reason"]] += 1
        scored, missing, ungraded, disagreed = reconcile_link_sites(
            proc.stdout, enumerate(result["links"]), native_roots, expected)
        counts.update(scored)
        (output / f"subject-{index}-residue.json").write_text(json.dumps({
            "missing": [(*pair, count) for pair, count in sorted(missing.items())],
            "disagreed": sorted(disagreed),
            "ungraded": sorted(ungraded),
            "oversized": sorted(entry["path"] for entry in result["skipped"] if entry["reason"] == "file-byte-limit"),
        }, indent=2) + "\n")
        counts["missing"] = missing.total()
        total.update(counts)
        print(index, json.dumps(counts, sort_keys=True), flush=True)
    print("pooled", json.dumps(total, sort_keys=True), flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        raise SystemExit("usage: compare_graph.py KUSTOMIZE_CACHE FATHOM_LANG SCRATCH_OUTPUT")
    compare(*(Path(arg).resolve() for arg in sys.argv[1:]))
