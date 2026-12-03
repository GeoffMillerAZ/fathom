#!/usr/bin/env python3
"""Prove the T25 JSON route against an exact main binary, in both modes."""

import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import subprocess

from compare import subject_populations


POD = '{"apiVersion":"v1","kind":"Pod","metadata":{"name":"withheld"}}'
ESCAPED = r'{"apiVersio\u006e":"v1","kind":"Pod","metadata":{"name":"withheld","note":"left\/right"}}'
BUCKET = r'{"AWSTemplateFormatVersion":"2010-09-09","Metadata":{"apiVersion":"v1","kind":"Pod","note":"left\/right"},"Resources":{"Bucket":{"Type":"AWS::S3::Bucket"}}}'
COMPETING = ESCAPED[:-1] + r',"AWSTemplateFormatVersio\u006e":"2010-09-09","Resources":{"Bucket":{"Type":"AWS::S3::Bucket"}}}'
R1_COMPETING = r'{"apiVersion":"v1","kind":"Pod","metadata":{"name":"withheld"},"AWSTemplateFormatVersio\u006e":"2010-09-09","Resources":{"Bucket":{"Type":"AWS::S3::Bucket"}}}'
R2_MIXED_OBJECT = r'{ "apiVersio\u006e": "v1", "kind": "Pod", "metadata": {"name":"withheld","note":"left\/right"} }'
FOLDED = '{"ApiVersion":"v1","Kind":"Pod","AWSTemplateFormatVersion":"2010-09-09","Resources":{"Bucket":{"Type":"AWS::S3::Bucket"}}}'
CONTROLS = {
    "k8s.json": '{\n  "apiVersion": "v1",\n  "kind": "Pod",\n  "metadata": {"name": "json-pod"}\n}',
    "pod.json": POD,
    "escaped.json": ESCAPED,
    "escaped-key.json": POD.replace("apiVersion", r"apiVersio\u006e"),
    "competing.json": R1_COMPETING,
    "competing-two-escaped-keys.json": COMPETING,
    "competing-cfn-version.json": POD.replace("withheld", "sample")[:-1] + r',"AWSTemplateFormatVersion":"2010-09-09","note":"left\/right"}',
    "case-folded.json": FOLDED,
    "case-folded-uppercase.json": FOLDED.replace("ApiVersion", "APIVERSION").replace("Kind", "KIND"),
    "payload-marker.json": '{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"sample"},"data":{"AWSTemplateFormatVersion":"2010-09-09"}}',
    "cloudformation.json": BUCKET,
    "template.json": '{"AWSTemplateFormatVersion":',
    "wrapped-plain.json": "---\n" + POD + "\n...\n",
    "wrapped-escaped.json": "---\n" + ESCAPED + "\n...\n",
    "wrapped-escaped-key.json": "---\n" + POD.replace("apiVersion", r"apiVersio\u006e") + "\n",
    "wrapped-competing.json": "--- # root\n# object\n" + R1_COMPETING + "\n",
    "wrapped-bom.json": "\ufeff--- " + ESCAPED + " # trailing\n...\n",
    "wrapped-bom-competing.json": "\ufeff--- " + COMPETING + "\n...\n",
    "wrapped-competing-direct.json": "--- # head\n" + COMPETING + "\n",
    "mixed-siblings.json": "apiVersion: v1\nkind: Pod\nmetadata: {name: sample}\n---\n" + R2_MIXED_OBJECT +
                           "\n---\napiVersion: v1\nkind: Pod\nmetadata: {name: after}\n",
}


def git(repo, *args):
    return subprocess.check_output(["git", "-C", repo, *args])


def pin_json_files(repo, revision):
    entries = git(repo, "ls-tree", "-r", "-z", "--full-tree", revision)
    for entry in entries.split(b"\0"):
        if not entry:
            continue
        meta, name = entry.split(b"\t", 1)
        mode, kind, _ = meta.split()
        if not name.lower().endswith(b".json"):
            continue
        if kind != b"blob" or mode not in (b"100644", b"100755"):
            raise ValueError(f"unsupported tracked JSON entry mode {mode!r}")
        logical = name.decode("utf-8")
        path = PurePosixPath(logical)
        if path.is_absolute() or ".." in path.parts:
            raise ValueError("pin supplied a nonlocal path")
        yield logical, git(repo, "show", f"{revision}:{logical}")


def materialize(root, files):
    root.mkdir(parents=True)
    names = []
    for name, raw in files:
        target = root / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(raw)
        names.append(name)
    if len(names) != len(set(names)):
        raise ValueError("duplicate fixture path")
    return sorted(names)


def report(binary, root, paths, values):
    modes = ["-values"] if values else []
    run = subprocess.run([binary, "resources", "-root", root, *modes, *paths],
                         capture_output=True, timeout=90)
    if run.returncode not in (0, 1):
        raise ValueError(f"unexpected differential exit {run.returncode}")
    files = json.loads(run.stdout)["files"]
    if [file["path"] for file in files] != paths:
        raise ValueError("differential lost or reordered a source path")
    return run.returncode, run.stdout, run.stderr


def compare(main_binary, candidate, root, paths):
    digest = hashlib.sha256()
    for values in (False, True):
        for i in range(0, len(paths), 64):
            batch = paths[i:i + 64]
            expected = report(main_binary, root, batch, values)
            actual = report(candidate, root, batch, values)
            if actual != expected:
                expected_files, actual_files = [json.loads(output[1])["files"] for output in (expected, actual)]
                paths_changed = [a["path"] for a, b in zip(expected_files, actual_files, strict=True) if a != b]
                raise ValueError(f"main wire differs on {root.name} with values={values}: {paths_changed}")
            digest.update(bytes([expected[0]]))
            digest.update(expected[1])
            digest.update(expected[2])
    return {"files": len(paths), "views": 2 * len(paths), "wire_sha256": digest.hexdigest()}


def cloudformation_goldens(repo):
    fixtures = repo / "internal/extractor/dialects/cloudformation/testdata"
    for golden in sorted(fixtures.glob("*.golden.json")):
        source = golden.with_name(golden.name.removesuffix(".golden.json"))
        yield source.name, source.read_bytes()
    source = repo / "cmd/fathom-lang/testdata/golden/src/cfn.yaml"
    yield source.name, source.read_bytes()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("baseline", "candidate", "artifacts", "repo", "scratch"):
        parser.add_argument(f"--{name}", required=True, type=Path)
    parser.add_argument("--escalate-fixture", type=Path, help="the exact ESCALATE-58 JSON witness")
    args = parser.parse_args()
    proof, scratch, repo = args.artifacts.resolve() / "lx21", args.scratch.resolve(), args.repo.resolve()
    baseline, candidate = args.baseline.resolve(strict=True), args.candidate.resolve(strict=True)
    pins = json.loads((proof / "pins-with-scopes.json").read_text())
    if [pin["sha"] for pin in pins] != list(subject_populations):
        raise ValueError("the T25 differential requires all six pins")
    receipts = {}
    for i, (pin, expected_count) in enumerate(zip(pins, (14, 7, 90, 5, 18, 9), strict=True), 1):
        subject = scratch / f"pin-{i}"
        paths = materialize(subject, pin_json_files(proof / "corpus" / str(i), pin["sha"]))
        if len(paths) != expected_count:
            raise ValueError(f"unexpected JSON population at pin {i}")
        receipts[subject.name] = {"revision": pin["sha"], **compare(baseline, candidate, subject, paths)}
    goldens = scratch / "cloudformation-goldens"
    receipts[goldens.name] = compare(baseline, candidate, goldens, materialize(goldens, cloudformation_goldens(repo)))
    fixtures = {name: src.encode() for name, src in CONTROLS.items()}
    if args.escalate_fixture is not None:
        fixtures["escalate-58.json"] = args.escalate_fixture.read_bytes()
        if not fixtures["escalate-58.json"]:
            raise ValueError("empty ESCALATE-58 fixture")
    controls = scratch / "json-controls"
    receipts[controls.name] = compare(baseline, candidate, controls, materialize(controls, fixtures.items()))
    receipts[controls.name]["exact_escalate_58"] = args.escalate_fixture is not None
    if args.escalate_fixture is not None:
        receipts[controls.name]["exact_escalate_58_sha256"] = hashlib.sha256(fixtures["escalate-58.json"]).hexdigest()
    wire = json.dumps(receipts, indent=2, sort_keys=True) + "\n"
    (scratch / "comparison.json").write_text(wire)
    print(wire, end="")
    if args.escalate_fixture is None:
        raise SystemExit("preview only: exact ESCALATE-58 fixture required for T25 delivery")


if __name__ == "__main__":
    main()
