#!/usr/bin/env python3
"""Validate the fixture in-toto Statements and write the digest record that the Go test checks.

Usage: python3 -I validate.py STATEMENTS_DIR

Install the pinned reference first: pip install in-toto-attestation==0.9.3

STATEMENTS_DIR holds fixture-NN.json, dumped by
  FATHOM_LP2_65C_DUMP=STATEMENTS_DIR go test ./pkg/lang/export -run TestDumpStatementFixtures
The script checks each Statement with the reference package, checks the subject paths and digests against
hashlib, and runs one seeded fault per required field. It writes records.json beside this file only when every
statement passes and every fault is rejected.

The reference package accepts a subject with a digest and no name, so the script also requires a name and a
64-hex sha256 on every subject. A fault caught only by that local check is marked local-check.
"""

import hashlib
import importlib.metadata
import json
import re
import sys
from pathlib import Path

from google.protobuf import json_format
import in_toto_attestation.v1.statement_pb2 as statement_pb2
from in_toto_attestation.v1.statement import Statement


HERE = Path(__file__).resolve().parent
REFERENCE = "in-toto-attestation==0.9.3"
HEX64 = re.compile(r"^[0-9a-f]{64}$")


def fixture_subjects():
    """The subjects of fixture k, with the bytes statementFixtures in statement_test.go writes."""
    for k in range(20):
        files = []
        for j in range(10 + k):
            body = f"fixture {k} file {j}\n".encode()
            files.append((f"tree-{k:02d}/file-{j:03d}.txt", hashlib.sha256(body).hexdigest()))
        yield f"fixture-{k:02d}", files


def reference_accepts(raw):
    pb = statement_pb2.Statement()  # type: ignore[attr-defined]
    json_format.Parse(raw.decode(), pb)
    Statement.copy_from_pb(pb).validate()


def local_checks(doc):
    if not isinstance(doc.get("predicate"), dict):
        raise ValueError("predicate is not an object")
    for subject in doc.get("subject", []):
        if not isinstance(subject.get("name"), str) or subject["name"] == "":
            raise ValueError("subject has no name")
        digest = subject.get("digest", {}).get("sha256")
        if not isinstance(digest, str) or not HEX64.match(digest):
            raise ValueError("subject has no 64-hex sha256")


def seeded_faults():
    """One mutation per required field. Each returns the mutated document."""

    def drop(*path):
        def mutate(doc):
            node = doc
            for key in path[:-1]:
                node = node[key]
            del node[path[-1]]
            return doc

        return mutate

    def empty_subject(doc):
        doc["subject"] = []
        return doc

    return {
        "_type": drop("_type"),
        "subject": empty_subject,
        "subject.name": drop("subject", 0, "name"),
        "subject.digest.sha256": drop("subject", 0, "digest", "sha256"),
        "predicateType": drop("predicateType"),
        "predicate": drop("predicate"),
    }


def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: python3 -I validate.py STATEMENTS_DIR")
    if importlib.metadata.version("in-toto-attestation") != "0.9.3":
        raise SystemExit("install in-toto-attestation==0.9.3")
    statements_dir = Path(sys.argv[1])

    statements = []
    for name, files in fixture_subjects():
        raw = (statements_dir / f"{name}.json").read_bytes()
        doc = json.loads(raw)
        try:
            reference_accepts(raw)
            local_checks(doc)
        except (ValueError, json_format.ParseError) as err:
            raise SystemExit(f"{name}: rejected: {type(err).__name__}")
        got = [{"path": s["name"], "sha256": s["digest"]["sha256"]} for s in doc["subject"]]
        want = [{"path": p, "sha256": d} for p, d in files]
        if got != want:
            raise SystemExit(f"{name}: subjects differ from the outside SHA-256 digests")
        listing = "".join(f"{p}\t{d}\n" for p, d in files)
        statements.append({
            "name": name,
            "sha256": hashlib.sha256(raw).hexdigest(),
            "subjects_sha256": hashlib.sha256(listing.encode()).hexdigest(),
        })

    faults = []
    valid = json.loads((statements_dir / "fixture-00.json").read_bytes())
    for field, mutate in seeded_faults().items():
        doc = mutate(json.loads(json.dumps(valid)))
        try:
            reference_accepts(json.dumps(doc).encode())
        except (ValueError, json_format.ParseError):
            faults.append({"field": field, "rejected": True, "by": "reference"})
            continue
        try:
            local_checks(doc)
        except ValueError:
            faults.append({"field": field, "rejected": True, "by": "local-check"})
            continue
        raise SystemExit(f"fault in {field} was accepted")

    record = {
        "validator": "validate.py",
        "reference": REFERENCE,
        "statements": statements,
        "faults": faults,
    }
    (HERE / "records.json").write_text(json.dumps(record, indent=2) + "\n")
    print(f"validated {len(statements)} statements")


if __name__ == "__main__":
    main()
