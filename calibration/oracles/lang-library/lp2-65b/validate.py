#!/usr/bin/env python3
"""Validate CycloneDX 1.6 documents and write the digest record that the Go test checks.

Usage: python3 -I validate.py DOCS_DIR

Each DOCS_DIR/NAME.json is one document from pkg/lang/export's import fixture and from the
subjects. The script exits non-zero on the first document the pinned schema rejects, and writes records.json beside this file only when every document passes.
"""

import hashlib
import json
import sys
from pathlib import Path

from jsonschema import Draft7Validator
from referencing import Registry, Resource


HERE = Path(__file__).resolve().parent
SCHEMA_DIR = HERE.parent / "lx47-sbom" / "schema"
PINS = {
    "bom-1.6.schema.json": "18f57f7482593bad9f21b4feed09084640cbeff419d62ad5090c5ceccca5b37d",
    "jsf-0.82.schema.json": "8bae002c25e723db7ee1f26afde680ae1a2b1a8f6b4b4b0fd65dc3becb090aae",
    "spdx.schema.json": "c41917196639055e9f9670811bac23ef777732144f3ff5a2f39686f61580dbe6",
}


def read_pinned(name):
    data = (SCHEMA_DIR / name).read_bytes()
    if hashlib.sha256(data).hexdigest() != PINS[name]:
        raise ValueError(f"pin mismatch for {name}")
    return data


def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: python3 -I validate.py DOCS_DIR")
    docs_dir = Path(sys.argv[1])
    schemas = {name: json.loads(read_pinned(name)) for name in PINS}
    registry = Registry().with_resources(
        (doc["$id"], Resource.from_contents(doc)) for doc in schemas.values()
    )
    schema = schemas["bom-1.6.schema.json"]
    Draft7Validator.check_schema(schema)
    validator = Draft7Validator(schema, registry=registry)

    documents = []
    for path in sorted(docs_dir.glob("*.json")):
        raw = path.read_bytes()
        errors = sorted(validator.iter_errors(json.loads(raw)), key=lambda e: list(e.path))
        if errors:
            first = errors[0]
            location = "/".join(str(part) for part in first.absolute_path)
            raise SystemExit(f"{path.stem}: schema rejects the document at {location}: {first.message}")
        documents.append({"name": path.stem, "sha256": hashlib.sha256(raw).hexdigest()})

    record = {
        "validator": "validate.py",
        "jsonschema": "4.26.0",
        "schema": "bom-1.6.schema.json",
        "schema_sha256": PINS["bom-1.6.schema.json"],
        "documents": documents,
    }
    (HERE / "records.json").write_text(json.dumps(record, indent=2) + "\n")
    print(f"validated {len(documents)} documents")


if __name__ == "__main__":
    main()
