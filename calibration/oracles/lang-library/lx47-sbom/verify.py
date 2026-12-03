#!/usr/bin/env python3
"""Replay authored sites, CycloneDX validation, and offline OSV ingestion."""

import argparse
from collections import Counter
import hashlib
import importlib.metadata
import json
import os
from pathlib import Path
import platform
import re
import subprocess
from zipfile import ZipFile

from jsonschema import Draft7Validator
from packageurl import PackageURL
from referencing import Registry, Resource


SCHEMA_DIR = Path(__file__).with_name("schema")
SCHEMAS = {
    "bom-1.6.schema.json": "18f57f7482593bad9f21b4feed09084640cbeff419d62ad5090c5ceccca5b37d",
    "jsf-0.82.schema.json": "8bae002c25e723db7ee1f26afde680ae1a2b1a8f6b4b4b0fd65dc3becb090aae",
    "spdx.schema.json": "c41917196639055e9f9670811bac23ef777732144f3ff5a2f39686f61580dbe6",
}
OSV_VERSION = "2.7.1"
OSV_BINARIES = {
    ("Darwin", "arm64"): "b22c02877a811c8f78956e8643efa554932b7378f590d13f8e97d4e9448a29f3",
    ("Darwin", "x86_64"): "b8420d5485ba792626315f1bf9a5a2046e971d38eea75bf9090c38852dbc3b1b",
    ("Linux", "aarch64"): "983d22fbad9724514e3fcc6acc83b5fa64c5ffa6b0d9f510028f22c1b223ff81",
    ("Linux", "x86_64"): "fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8",
}


def read_pinned(path, digest):
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"pin mismatch for {path.name}")
    return data


def registered_subjects(manifest):
    registered = json.loads(Path(__file__).with_name("registered-subjects.json").read_bytes())
    subjects = {row["subject"]: row for row in manifest}
    names = {row["subject"] for row in registered}
    if len(subjects) != len(manifest):
        raise ValueError("duplicate subject in replay manifest")
    missing = sorted(names - subjects.keys())
    extra = sorted(subjects.keys() - names)
    if missing or extra:
        raise ValueError(f"registered replay subjects differ: missing={missing}, extra={extra}")
    ordered = []
    for original in registered:
        entry = subjects[original["subject"]]
        if entry["revision"] != original["revision"] or bool(entry.get("fixture")) != original["fixture"]:
            raise ValueError(f"registered revision or fixture kind differs for {entry['subject']}")
        if "selection" in entry:
            canonical = json.dumps(entry["selection"], sort_keys=True, separators=(",", ":"), ensure_ascii=True)
            digest = hashlib.sha256(canonical.encode()).hexdigest()
        else:
            digest = None
        if digest != original.get("selection_sha256"):
            raise ValueError(f"registered source scope differs for {entry['subject']}")
        ordered.append({**entry, "required_inventory_stop": original.get("required_inventory_stop")})
    return ordered


def read_command(binary, verb, root):
    env = {**os.environ, "GOMAXPROCS": "2"}
    proc = subprocess.run([binary, verb, "-root", root], env=env, capture_output=True, timeout=55)
    if proc.returncode and (proc.returncode != 1 or b"tree read incomplete;" not in proc.stderr):
        raise RuntimeError(f"{verb} exit {proc.returncode}: {proc.stderr.decode()}")
    return proc.stdout, proc.returncode


def identity(entry):
    return (entry["kind"], entry["reference"], entry["pin_class"], json.dumps(entry["source"], sort_keys=True))


SECRET_LITERAL = re.compile(
    r"\b(?:AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36,}|xox[baprs]-[A-Za-z0-9-]{10,})\b"
    r"|-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----",
    re.ASCII,
)

def evidence_strings(entry):
    source = entry["source"]
    return [source["path"], source["entity"], source["fact"],
            *(entry.get(key, "") for key in ("registry", "repository", "constraint"))]


def withheld_reason(entry):
    ref = entry["reference"]
    if not ref:
        return "reference-withheld"
    kind = entry["kind"]
    locator = kind in {"terraform-module", "terraform-provider", "helm-chart"}
    if (SECRET_LITERAL.search(ref) or "***" in ref or "?" in ref or
            (locator and any(delimiter in ref for delimiter in "@#")) or
            (kind == "image" and "#" in ref) or
            (not locator and (ref.count("@") > 1 or "://" in ref))):
        return "credential-shaped-reference"
    if any(SECRET_LITERAL.search(value) for value in evidence_strings(entry)):
        return "credential-shaped-evidence"
    return ""


def safe_stop(value):
    projected = dict(value)
    if SECRET_LITERAL.search(projected["path"]):
        del projected["path"]
    if SECRET_LITERAL.search(projected["reason"]):
        projected["reason"] = "credential-shaped-evidence"
    return projected


def withholding_receipt(entry, reason):
    site = entry["source"]
    location = {"line": site["line"]}
    if site["path"] and not SECRET_LITERAL.search(site["path"]):
        location["path"] = site["path"]
    return {"source": location, "reason": reason}


def written_version(entry):
    reference = entry["reference"]
    if entry["kind"] == "github-actions-use" and entry["pin_class"] in {"tag", "commit"}:
        return reference.split("@", 1)[1]
    if entry["kind"] == "image" and entry.get("repository"):
        name, _, digest = reference.partition("@")
        if name.startswith("/".join(filter(None, (entry.get("registry"), entry["repository"])))):
            _, tag_separator, tag = name.rsplit("/", 1)[-1].partition(":")
            return tag if tag_separator else digest
    return ""


def project(bom, inventory, required_stop=None):
    entries = inventory["inputs"]
    expected = Counter(identity(e) for e in entries if not withheld_reason(e))
    seen = Counter()
    source = {identity(e): e for e in entries}
    versions = set()
    counts = Counter(components=len(bom["components"]))
    for component in bom["components"]:
        props = {p["name"]: p["value"] for p in component["properties"]}
        sites = [json.loads(p["value"]) for p in component["properties"] if p["name"] == "fathom:source-site"]
        assert len(sites) == int(props["fathom:input-sites"]) > 0
        assert all(site["line"] > 0 for site in sites)
        occurrences = {(row["location"], row["line"]) for row in component["evidence"]["occurrences"]}
        assert occurrences == {(site["path"], site["line"]) for site in sites}
        rows = [(props["fathom:source-kind"], props["fathom:reference"], props["fathom:pin-class"],
                 json.dumps(site, sort_keys=True)) for site in sites]
        seen.update(rows)
        assert {written_version(source[row]) for row in rows} == {component.get("version", "")}
        if "purl" not in component:
            assert props["fathom:purl-reason"]
            counts["purls_withheld"] += 1
            continue
        assert "fathom:purl-reason" not in props
        raw = component["purl"]
        package = PackageURL.from_string(raw)
        assert package.to_string() == raw, raw
        counts["purls"] += 1
        counts["purls/" + package.type] += 1
        entry = source[rows[0]]
        if package.type == "docker":
            assert entry["kind"] == "image" and entry["registry"]
            assert package.qualifiers["repository_url"] == entry["registry"]
            assert "/".join(filter(None, (package.namespace, package.name))) == entry["repository"]
        elif package.type == "github":
            locator, ref = entry["reference"].split("@", 1)
            owner, repo, *subpath = locator.split("/")
            assert (package.namespace, package.name) == (owner.lower(), repo.lower())
            assert (package.subpath or "") == "/".join(subpath)
            if entry["pin_class"] in {"commit", "tag"}:
                assert package.version == ref.removeprefix("refs/tags/")
                versions.add((raw, component["version"]))
            else:
                assert not package.version
        else:
            assert package.type == "generic" and entry["kind"] == "helm-chart"
            assert package.name == entry["reference"] and not package.version
    assert seen == expected, (seen - expected, expected - seen)
    metadata = [p for p in bom["metadata"]["properties"] if p["name"] == "fathom:withheld"]
    expected_withheld = [
        withholding_receipt(e, reason) for e in entries if (reason := withheld_reason(e))
    ]
    observed_withheld = [json.loads(p["value"]) for p in metadata]
    assert Counter(json.dumps(row, sort_keys=True) for row in observed_withheld) == Counter(
        json.dumps(row, sort_keys=True) for row in expected_withheld
    ), "withholding locations or reasons differ from inventory"
    recorded = [p["value"] for p in bom["metadata"]["properties"] if p["name"] == "fathom:withheld-count"]
    assert recorded == [str(len(metadata))]
    expected_stops = [row for row in (inventory["skipped"] or []) if row["reason"] != "vcs-metadata"]
    observed_stops = [
        json.loads(p["value"]) for p in bom["metadata"]["properties"] if p["name"] == "fathom:coverage-stop"
    ]
    assert all(safe_stop(stop) in observed_stops for stop in expected_stops), "inventory stop missing from bill"
    if required_stop is not None:
        assert inventory["files_read"] == 0 and required_stop in expected_stops, "registered inventory stop absent"
        assert required_stop in observed_stops, "registered inventory stop missing from bill"
    if metadata or observed_stops:
        assert bom["compositions"] == [{"aggregate": "incomplete"}]
    return counts, versions


def native_actions(directory, root, bom, tools):
    oracle = Path(__file__).with_name("actions.mjs")
    proc = subprocess.run(["node", oracle, tools, root], capture_output=True, timeout=90, check=True)
    (directory/"workflow-parser.json").write_bytes(proc.stdout)
    (directory/"workflow-parser.stderr.log").write_bytes(proc.stderr)
    native = json.loads(proc.stdout)
    expected = {row["name"] for row in native["names"]}
    accepted = set(native["accepted"])
    observed = Counter()
    for component in bom["components"]:
        if not component.get("purl", "").startswith("pkg:github/"):
            continue
        if any(site["location"] in accepted for site in component["evidence"]["occurrences"]):
            package = PackageURL.from_string(component["purl"])
            observed[f"{package.namespace}/{package.name}"] += 1
    missing = sorted(expected - observed.keys())
    extra = sorted(observed.keys() - expected)
    aggregate = bom["compositions"][0]["aggregate"]
    (directory/"workflow-comparison.json").write_text(json.dumps({
        "expected": sorted(expected), "observed": dict(sorted(observed.items())),
        "missing": missing, "extra": extra, "aggregate": aggregate,
    }, indent=2) + "\n")
    return Counter(
        native_workflows_accepted=len(accepted), native_workflows_rejected=len(native["rejected"]),
        br4_subjects=bool(expected), br4_false_complete=bool(missing) and aggregate == "complete",
        br5_components=sum(observed.values()), br5_matches=sum(observed[name] for name in expected),
    )


def schema_negative_controls(validator, bom):
    # Mutate one shipped field at a time. Semantics such as path and line
    # agreement are covered separately by the source projection check.
    for field, value in (
        ("$schema", {}), ("bomFormat", "other-format"), ("specVersion", 1.6),
        ("version", "one"), ("metadata", []), ("components", {}),
        ("compositions", [{"aggregate": "measured"}]),
    ):
        assert not validator.is_valid({**bom, field: value}), field
    if bom["components"]:
        first, *rest = bom["components"]
        for field, value in (("name", 0), ("type", "unknown"), ("evidence", [])):
            invalid = {**bom, "components": [{**first, field: value}, *rest]}
            assert not validator.is_valid(invalid), field
        return 10
    return 7


def assert_no_credential_bytes(wire, inventory):
    tokens = [
        match.group() for row in inventory["inputs"]
        for value in [row["reference"], *evidence_strings(row)]
        for match in SECRET_LITERAL.finditer(value)
    ]
    assert tokens, "credential fixtures did not reach the inventory boundary"
    assert all(token.encode() not in wire for token in tokens), "credential shape in bill bytes"


def check_convergence_fixture(subject, wire, bom, inventory):
    if subject == "cold-written-pins":
        versions = {c.get("version"): c for c in bom["components"]}
        commit = "0123456789abcdef0123456789abcdef01234567"
        assert versions.keys() == {commit, "refs/tags/#build"}
        assert versions["refs/tags/#build"]["purl"] == "pkg:github/example/build@%23build"
        workflow = versions[commit]
        assert "purl" not in workflow
        assert {"name": "fathom:purl-reason", "value": "locator-form-not-admitted"} in workflow["properties"]
        assert any(p["name"] == "fathom:reference" and p["value"].endswith("/ci+lint.yml@" + commit)
                   for p in workflow["properties"])
    else:
        assert_no_credential_bytes(wire, inventory)
        names = [c["name"] for c in bom["components"]]
        expected = {
            "cold-credential-aws": ["example.test/ordinary/module"],
            "cold-credential-provider": ["example.test/team/example"],
        }
        assert names == expected.get(subject, [])
        properties = bom["metadata"]["properties"]
        disclosed = [json.loads(p["value"]) for p in properties if p["name"] == "fathom:withheld"]
        assert len(disclosed) == 1
        if subject == "cold-credential-provider":
            assert disclosed[0] == {"source": {"path": "main.tf", "line": 3}, "reason": "credential-shaped-reference"}
        if subject == "cold-credential-path":
            assert disclosed[0] == {"source": {"line": 2}, "reason": "credential-shaped-evidence"}
        assert bom["compositions"] == [{"aggregate": "incomplete"}]


def check_cold_fixture(wire, bom, inventory):
    # The original cold controls exercise literal shape at the public boundary.
    assert_no_credential_bytes(wire, inventory)
    properties = bom["metadata"]["properties"]
    assert any(p["name"] == "fathom:withheld" and
               json.loads(p["value"])["reason"] == "credential-shaped-reference" for p in properties)
    components = {row["name"]: row for row in bom["components"]}
    by_tag = components["build"]
    assert by_tag["version"] == "refs/tags/build#1"
    assert by_tag["purl"] == "pkg:github/example/build@build%231"
    commit = "0123456789abcdef0123456789abcdef01234567"
    by_commit = components[".github"]
    assert by_commit["version"] == commit
    assert by_commit["purl"] == f"pkg:github/example/.github@{commit}#.github/workflows/reuse.yml"
    digest = "0" * 63 + "1"
    image = components["team/base"]
    assert image["version"] == "blake3:" + digest
    assert image["hashes"] == [{"alg": "BLAKE3", "content": digest}]
    assert image["purl"] == f"pkg:docker/team/base@blake3:{digest}?repository_url=registry.example"


def scan(scanner, directory, known_versions, env):
    command = [scanner, "scan", "source", "--offline", "--allow-no-lockfiles", "--all-packages",
               "--format", "json", "-L", directory / "bom.json"]
    result = subprocess.run(command, cwd=directory, env=env, capture_output=True, timeout=45)
    (directory/"osv.stderr.log").write_bytes(result.stderr)
    (directory/"osv.json").write_bytes(result.stdout)
    assert result.returncode == 0, result.stderr.decode()
    report = json.loads(result.stdout)
    observed = {
        (package["purl"], package["version"])
        for result in report.get("results") or []
        for row in result.get("packages") or []
        for package in [row["package"]]
        if package.get("ecosystem") == "GitHub Actions" and package.get("version")
    }
    assert observed == known_versions, (observed, known_versions)
    return len(observed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("fathom-lang", "tools", "actions-tools", "scratch", "subjects"):
        parser.add_argument("--"+name, required=True, type=Path)
    args = parser.parse_args()
    indexed = registered_subjects(json.loads(args.subjects.read_bytes()))
    assert importlib.metadata.version("jsonschema") == "4.26.0"
    assert importlib.metadata.version("packageurl-python") == "0.17.6"
    tools = args.tools.resolve()
    scanner = tools/"osv-scanner"
    read_pinned(scanner, OSV_BINARIES[platform.system(), platform.machine()])
    assert f"osv-scanner version: {OSV_VERSION}" in subprocess.check_output([scanner, "--version"], text=True)
    schemas = {name: json.loads(read_pinned(SCHEMA_DIR/name, digest)) for name,digest in SCHEMAS.items()}
    registry = Registry().with_resources((doc["$id"], Resource.from_contents(doc)) for doc in schemas.values())
    schema = schemas["bom-1.6.schema.json"]
    Draft7Validator.check_schema(schema)
    validator = Draft7Validator(schema, registry=registry)
    scratch = args.scratch.resolve()
    scratch.mkdir(parents=True, exist_ok=False)
    empty_db = scratch/"db/osv-scalibr/GitHub Actions/all.zip"
    empty_db.parent.mkdir(parents=True)
    with ZipFile(empty_db, "w"):
        pass
    env = {**os.environ, "OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY": str(scratch/"db")}
    totals = Counter()
    fixtures = Counter()
    for subject in indexed:
        root = Path(subject["root"])
        if "selection" in subject:
            selected = subject["selection"]
            actual = {p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()}
            assert actual == selected.keys(), (actual - selected.keys(), selected.keys() - actual)
            for name, digest in selected.items():
                assert hashlib.sha256((root/name).read_bytes()).hexdigest() == digest
        else:
            revision = subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"], text=True).strip()
            assert revision == subject["revision"]
            assert not subprocess.check_output(["git", "-C", root, "status", "--porcelain"]), subject["subject"]
        inventory, exit_code = read_command(args.fathom_lang, "inventory", root)
        wire, exit_bom = read_command(args.fathom_lang, "sbom", root)
        assert exit_bom == exit_code, subject["subject"]
        for _ in range(2):
            assert read_command(args.fathom_lang, "sbom", root) == (wire, exit_bom)
        assert not SECRET_LITERAL.search(wire.decode()), "credential shape in bill bytes"
        bom = json.loads(wire)
        validator.validate(bom)
        negatives = schema_negative_controls(validator, bom)
        assert "dependencies" not in bom
        inventory_doc = json.loads(inventory)
        part, versions = project(bom, inventory_doc, subject["required_inventory_stop"])
        if subject["subject"] == "cold-format-fixture":
            check_cold_fixture(wire, bom, inventory_doc)
        if subject["subject"] == "cold-written-pins" or subject["subject"].startswith("cold-credential-"):
            check_convergence_fixture(subject["subject"], wire, bom, inventory_doc)
        directory = scratch/subject["subject"]
        directory.mkdir()
        (directory/"bom.json").write_bytes(wire)
        part["osv_actions_versions"] = scan(scanner, directory, versions, env)
        part["documents"] = 1
        part["schema_negative_rejections"] = negatives
        if subject.get("fixture"):
            fixtures.update(part)
        else:
            part.update(native_actions(directory, root, bom, args.actions_tools))
            totals.update(part)
        print(subject["subject"], subject["revision"], json.dumps(dict(part), sort_keys=True), flush=True)
    print("total", json.dumps(dict(totals), sort_keys=True))
    print("fixtures", json.dumps(dict(fixtures), sort_keys=True))
    assert totals["documents"] >= 20 and totals["schema_negative_rejections"] >= 10
    assert totals["components"] >= 300 and totals["purls"] >= 200
    assert all(fixtures["purls/" + kind] >= 10 for kind in ("docker", "github", "generic"))
    assert totals["br4_subjects"] >= 5 and totals["br4_false_complete"] == 0
    assert totals["br5_components"] >= 200 and totals["br5_matches"] * 100 >= totals["br5_components"] * 98
    assert totals["osv_actions_versions"] >= 20


if __name__ == "__main__":
    main()
