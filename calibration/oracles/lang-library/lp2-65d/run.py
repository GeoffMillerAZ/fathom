#!/usr/bin/env python3
"""Grade `sbom -crypto` against the LP2-54f native record. Run it from the module root:

python3 -I calibration/oracles/lang-library/lp2-65d/run.py WORK FATHOM_LANG BASE_FATHOM_LANG SCIP_PYTHON

WORK is an empty temporary folder, the last three are built programs. It needs jsonschema 4.26.0. The subjects are a
sample of lp2-54f/subjects.json by a fixed rule: every Go subject, and the Python subject with the fewest native
sites in the LP2-54f reading, so the run ends within 20 minutes. Each is fetched at its pin into WORK, and the fixtures of pkg/lang/view/testdata/crypto are read
too. A finished case is saved in WORK and not run again. It writes record.json beside this file.
"""

import hashlib
import importlib.util
import json
import shutil
import subprocess
import sys
from pathlib import Path

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
NATIVE = HERE.parent / "lp2-54f"
FIXTURES = Path("pkg/lang/view/testdata/crypto").resolve()


def run(args, check=True, **kwargs):
    return subprocess.run([str(a) for a in args], check=check, capture_output=True, **kwargs).stdout


def validator():
    spec = importlib.util.spec_from_file_location("validate", HERE.parent / "lp2-65a" / "validate.py")
    pinned = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(pinned)
    from jsonschema import Draft7Validator
    from referencing import Registry, Resource

    schemas = {name: json.loads(pinned.read_pinned(name)) for name in pinned.PINS}
    registry = Registry().with_resources((s["$id"], Resource.from_contents(s)) for s in schemas.values())
    return Draft7Validator(schemas["bom-1.6.schema.json"], registry=registry)


def native_sites(work, dialect, root):
    """The native sites of one tree, and the files the oracle judged (None for all)."""
    if dialect == "go":
        files = work / "files.txt"
        out = run(["go", "run", NATIVE / "oracle.go", root, files], env={**__import__("os").environ, "CGO_ENABLED": "0"})
        judged = set(files.read_text().split())
    else:
        index = work / "index.scip"
        run([SCIP, "index", "--cwd", root, "--project-name", "subject", "--project-version", "1", "--output", index], cwd=root)
        out = run([sys.executable, "-I", NATIVE / "oracle.py", root, index])
        judged = None
    sites = []
    for s in json.loads(out):
        data = (root / s["path"]).read_bytes()[: s["start"]]
        sites.append({"path": s["path"], "line": data.count(b"\n") + 1, "column": len(data) - data.rfind(b"\n"),
                      "class": s["class"], "algorithm": s.get("algorithm", ""), "key_size": s.get("key_size", 0)})
    return sites, judged


def document(program, root, *flags):
    return run([program, "sbom", *flags, "-root", root], check=False)


def without_provenance(raw):
    doc = json.loads(raw)
    props = doc["metadata"]["properties"]
    header = json.loads(props.pop()["value"])
    lines = [line for line in raw.split(b"\n") if b"reader_identity" not in line]
    return b"\n".join(lines), header["reader_identity"]["options_digest"], header["trees"]


def grade(work, dialect, root):
    raw = document(PROGRAM, root, "-crypto")
    doc = json.loads(raw)
    errors = list(VALIDATOR.iter_errors(doc))
    again = document(PROGRAM, root, "-crypto")
    plain, before = without_provenance(document(PROGRAM, root)), without_provenance(document(BASE, root))
    skipped, unknown = set(), {}
    for p in doc["metadata"]["properties"]:
        if p["name"] == "fathom:coverage-stop":
            stop = json.loads(p["value"])
            if stop["reason"].startswith("crypto-") and stop["reason"] != "crypto-unmeasured-dialect":
                skipped.add(stop.get("path"))
        elif p["name"] == "fathom:crypto-unknown":
            item = json.loads(p["value"])
            unknown[item["reason"]] = item["count"]
    engine = set()
    assets = [c for c in doc["components"] if c["type"] == "cryptographic-asset"]
    for c in assets:
        size = int(c["cryptoProperties"].get("algorithmProperties", {}).get("parameterSetIdentifier", 0))
        engine |= {(c["name"], size, o["location"], o["line"], o["offset"]) for o in c["evidence"]["occurrences"]}
    native, judged = native_sites(work, dialect, root)
    read = [s for s in native if s["path"] not in skipped]
    want = {(s["algorithm"], s["key_size"], s["path"], s["line"], s["column"]) for s in read if s["algorithm"]}
    got = {k for k in engine if judged is None or k[2] in judged}
    return {
        "native": len(read), "native_named": len(want), "native_unnamed": sum(not s["algorithm"] for s in read),
        "occurrences": len(engine), "judged": len(got), "missing": len(want - got), "extra": len(got - want),
        "components": len(assets), "algorithms": sorted({c["name"] for c in assets}), "unknown": unknown,
        "skipped_files": len(skipped), "schema_errors": len(errors), "rerun_equal": raw == again,
        "plain_equal": plain == before, "sha256": hashlib.sha256(raw).hexdigest(),
    }, native


def fixtures(work):
    """The fixtures graded in one tree, with the native sites the Go test compares."""
    record = {"sites": []}
    for dialect, name in (("go", "calls.go"), ("python", "calls.py")):
        root = work / ("fixture-" + dialect)
        root.mkdir(exist_ok=True)
        shutil.copy(FIXTURES / name, root / name)
        if dialect == "go":
            (root / "go.mod").write_text("module example.invalid/fixture\n\ngo 1.26\n")
        sites, _ = native_sites(work, dialect, root)
        record["sites"] += sites
    record["sites"].sort(key=lambda s: (s["path"], s["line"], s["column"]))
    return record


def main(work):
    results = work / "results"
    results.mkdir(parents=True, exist_ok=True)
    pinned = json.loads((NATIVE / "subjects.json").read_text())
    subjects = [s for s in pinned if s["dialect"] == "go" or s["subject"] == "paramiko"]
    record = {"subjects": [], "fixture_sites": fixtures(work)["sites"]}
    for s in subjects:
        saved = results / (s["subject"] + ".json")
        if not saved.exists():
            root = work / "trees" / s["subject"]
            if not root.exists():
                root.mkdir(parents=True)
                run(["git", "init", "-q", root])
                run(["git", "-C", root, "fetch", "-q", "--depth", "1", "https://github.com/" + s["repository"], s["revision"]])
                run(["git", "-C", root, "checkout", "-q", "FETCH_HEAD"])
            result, _ = grade(work, s["dialect"], root.resolve())
            saved.write_text(json.dumps({"subject": s["subject"], "dialect": s["dialect"], **result}))
        record["subjects"].append(json.loads(saved.read_text()))
        print(saved.read_text(), flush=True)
    (HERE / "record.json").write_text(json.dumps(record, indent=1) + "\n")


if __name__ == "__main__":
    work, PROGRAM, BASE, SCIP = (Path(a).resolve() for a in sys.argv[1:])
    VALIDATOR = validator()
    main(work)
