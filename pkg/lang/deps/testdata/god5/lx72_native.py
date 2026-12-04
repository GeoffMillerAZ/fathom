"""Grade the F76 model's written workspace import sites, independently of file completeness."""

from collections import Counter
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess

from native import bindings, cov_go, owner, workspace_for


MODULE_ARGS = ["-deps", "-test", "-json", "./..."]
IMPORT_FIELD = {"TestGoFiles": "TestImports", "XTestGoFiles": "XTestImports"}


def packages(record):
    if record["exit"] != 0:
        raise ValueError("recorded Go listing failed")
    return cov_go.stream(record["stdout"].encode())


def capture_named(root, module, file, cgo, raw, cache):
    name = os.path.relpath(root / file, (root / module).parent)
    try:
        rows = cov_go.native((root / module).parent, ["-json", name], cgo, raw, cache, strict=True)
    except cov_go.NativeFailure:
        return None
    return named_entry(rows)


def named_entry(rows):
    entries = [p for p in rows if p.get("ImportPath") == "command-line-arguments"]
    if len(entries) != 1 or entries[0].get("Error") or entries[0].get("InvalidGoFiles"):
        return None
    return entries[0]


def recorded_listings(root, records, f76_files, modules):
    needed = sorted({owner(file, modules) for file in f76_files})
    module_records = [record for record in records if record["args"] == MODULE_ARGS]
    if len(module_records) != len(needed):
        raise ValueError("F76 module capture count differs from its recorded scope")
    tables = {module: packages(record) for module, record in zip(needed, module_records)}
    named = {}
    for record in records:
        if record["args"] == MODULE_ARGS:
            continue
        if len(record["args"]) != 2 or record["args"][0] != "-json":
            raise ValueError("unexpected F76 Go command")
        entry = named_entry(packages(record))
        if entry is None:
            raise ValueError("F76 counted a file without a valid named-file listing")
        file = cov_go.relative(root, Path(entry["Dir"]) / Path(record["args"][1]).name)
        if file not in f76_files or file in named:
            raise ValueError("F76 named-file capture does not match its recorded scope")
        named[file] = entry
    if named.keys() != f76_files:
        raise ValueError("F76 named-file captures are incomplete")
    return tables, named


def index_packages(root, module, rows):
    targets, members, excluded = {}, {}, set()
    for row in rows:
        name = row.get("ImportPath", "")
        if row.get("ForTest") or name.endswith(".test"):
            continue
        if name not in targets or row.get("Dir"):
            targets[name] = row
        if (row.get("Module") or {}).get("GoMod") != str(root / module):
            continue
        directory = cov_go.relative(root, row.get("Dir"))
        if directory is None:
            continue
        for field in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles"):
            for basename in row.get(field, []):
                file = (Path(directory) / basename).as_posix()
                if file in members:
                    raise ValueError("native file belongs to multiple package fields")
                members[file] = field
        for basename in row.get("IgnoredGoFiles", []) + row.get("InvalidGoFiles", []):
            excluded.add((Path(directory) / basename).as_posix())
    return targets, members, excluded


def grade_site(root, site, field, named, targets):
    if named is None:
        return "no-truth", "native-named-file-error"
    if field == "CgoFiles" or named.get("CgoFiles"):
        return "no-truth", "native-cgo-attribution"
    operand = site["Operand"]
    if operand not in named.get(IMPORT_FIELD.get(field, "Imports"), []):
        return "disagree", "written-import-missing"
    mapped = named.get("ImportMap", {}).get(operand, operand)
    target = targets.get(mapped)
    if target is None or not target.get("Dir") or target.get("Error"):
        return "no-truth", "native-import-unavailable"
    if cov_go.native_import_identity(target) is None:
        return "no-truth", "native-import-identity-unavailable"
    if cov_go.relative(root, target["Dir"]) != site["Target"]:
        return "disagree", "target-directory-differs"
    return "agree", ""


def compare_mode(root, sites, modules, records, f76_truth, cgo, cache):
    recorded, named = recorded_listings(root, records, f76_truth.keys(), modules)
    raw, outcomes = [], []
    by_module = {}
    for item in sites:
        by_module.setdefault(owner(item["File"], modules), []).append(item)
    if None in by_module:
        raise ValueError("workspace model emitted a binding from outside a module")
    module_count = Counter()
    named_count = Counter()
    reused_files = set()
    for module, group in sorted(by_module.items()):
        cwd = (root / module).parent
        if workspace_for(root, cwd) != "go.work":
            raise ValueError("unexpected default workspace")
        rows = recorded.get(module)
        if rows is None:
            rows = cov_go.native(cwd, MODULE_ARGS, cgo, raw, cache, strict=True)
            module_count["captured"] += 1
        else:
            module_count["reused"] += 1
        targets, membership, excluded = index_packages(root, module, rows)
        for site in group:
            file = site["File"]
            if (field := membership.get(file)) is None:
                reason = "native-build-excluded" if file in excluded else "native-unlisted"
                outcomes.append((site, "no-truth", reason))
                continue
            if file not in named:
                named[file] = capture_named(root, module, file, cgo, raw, cache)
                named_count["captured"] += 1
            elif file in f76_truth:
                reused_files.add(file)
            if file in f76_truth and f76_truth[file].get(site["Operand"]) != {("directory", site["Target"])}:
                raise ValueError("newly complete import differs from the F76 truth control")
            result, reason = grade_site(root, site, field, named[file], targets)
            outcomes.append((site, result, reason))
    return outcomes, raw, {"ModulesReused": module_count["reused"], "ModulesCaptured": module_count["captured"],
                           "NamedFilesReused": len(reused_files), "NamedFilesCaptured": named_count["captured"]}


def site_key(site):
    return site["File"], site["Line"], site["Operand"]


def summarize(outcomes):
    counts = Counter((result, reason) for _, result, reason in outcomes)
    return {
        "Agree": counts["agree", ""],
        "Disagreements": {reason: count for (result, reason), count in sorted(counts.items()) if result == "disagree"},
        "WithoutTruth": {reason: count for (result, reason), count in sorted(counts.items()) if result == "no-truth"},
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("f76_campaign", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    f76 = args.f76_campaign.resolve()
    output = args.output.resolve()
    pin_dir = Path(cov_go.__file__).parent
    native_pin = json.loads((pin_dir / "cov_go_pins.json").read_text())
    pin = next(p for p in json.loads((pin_dir / "god_holdout_pins.json").read_text())["subjects"]
               if p["subject"] == "etcd")
    binary = Path(shutil.which("go"))
    if hashlib.sha256(binary.read_bytes()).hexdigest() != native_pin["go_sha256"]:
        raise ValueError("native executable digest mismatch")
    if subprocess.check_output(["go", "version"], env=cov_go.environment("0")).decode().split()[2] != native_pin["go_version"]:
        raise ValueError("native version mismatch")
    f76_row = next(row for row in json.loads((f76 / "observations.json").read_text()) if row["Subject"] == pin["subject"])
    f76_aggregate = json.loads((f76 / "aggregate.json").read_text())
    source = f76 / pin["subject"]
    root = source / "primary"
    tracked, selected, before = cov_go.freeze(root, pin)
    aggregate_row = next(row for row in f76_aggregate["Subjects"] if row["Subject"] == pin["subject"])
    if before["manifest_sha256"] != aggregate_row["ManifestSHA256"]:
        raise ValueError("comparison input differs from the F76 tracked manifest")
    sites = json.loads((output / "sites.json").read_text())
    if len(sites) != f76_row["ImportsNewlyBound"] or len(set(map(site_key, sites))) != len(sites):
        raise ValueError("LX-72 sites differ from the F76 binding population")
    complete_files = {row["path"] for row in f76_row["NewlyComplete"]}
    if any(s["Complete"] != (s["File"] in complete_files) for s in sites):
        raise ValueError("LX-72 completeness partition differs from F76")
    if not {item["File"] for item in sites} <= set(selected):
        raise ValueError("LX-72 has a site outside the frozen selection")
    modules = {name for name in tracked if Path(name).name == "go.mod"}
    modes = [ctx["CGO_ENABLED"] for ctx in native_pin["contexts"]]
    graded, by_mode = {}, {}
    for cgo in modes:
        recorded = json.loads((source / f"native-cgo{cgo}.json").read_text())
        truth = json.loads((source / f"truth-cgo{cgo}.json").read_text())
        if cov_go.digest(truth) != aggregate_row["Native"][cgo]["TruthSHA256"]:
            raise ValueError("F76 adapted truth digest mismatch")
        f76_truth = {file["Path"]: bindings(file["Edges"]) for file in truth["truth"]}
        if f76_truth.keys() != complete_files:
            raise ValueError("F76 complete-file truth coverage differs")
        outcomes, raw, reuse = compare_mode(root, sites, modules, recorded, f76_truth, cgo, source / "native-cache")
        (output / f"native-extra-cgo{cgo}.json").write_bytes(cov_go.encoded(raw))
        (output / f"outcomes-cgo{cgo}.json").write_bytes(cov_go.encoded(outcomes))
        by_mode[cgo] = summarize(outcomes) | reuse
        print(f"cgo={cgo} {json.dumps(by_mode[cgo], sort_keys=True)}", flush=True)
        per_site = {site_key(site): (result, reason) for site, result, reason in outcomes}
        if per_site.keys() != set(map(site_key, sites)):
            raise ValueError("LX-72 comparison did not cover the pinned population")
        graded[cgo] = per_site
    if cov_go.freeze(root, pin)[2] != before:
        raise ValueError("native run changed F76 frozen input")
    classifications = Counter()
    disagreements = Counter()
    for site in sites:
        pair = [graded[cgo][site_key(site)] for cgo in modes]
        wrong = {reason for result, reason in pair if result == "disagree"}
        if wrong:
            classifications["Disagree"] += 1
            disagreements.update(wrong)
        elif any(result == "agree" for result, _ in pair):
            classifications["Agree"] += 1
        else:
            classifications["WithoutTruth"] += 1
    comparable = classifications["Agree"] + classifications["Disagree"]
    verdict = "MISS" if disagreements else "GO" if comparable >= 500 else "INCONCLUSIVE"
    summary = {
        "Verdict": verdict,
        "GateFloor": 500,
        "Sites": len(sites),
        "Agree": classifications["Agree"],
        "Disagree": classifications["Disagree"],
        "WithoutTruth": classifications["WithoutTruth"],
        "DisagreementShapes": dict(sorted(disagreements.items())),
        "Modes": by_mode,
        "NativeVersion": native_pin["go_version"],
        "NativeSHA256": native_pin["go_sha256"],
        "DefaultWorkspaceMode": f76_aggregate["DefaultWorkspaceMode"],
        "SubjectCommit": pin["commit"],
        "ManifestSHA256": before["manifest_sha256"],
        "F76AggregateSHA256": cov_go.digest(f76_aggregate),
    }
    (output / "aggregate.json").write_bytes(cov_go.encoded(summary))
    print(f"LX-72 {verdict}. {comparable}/{len(sites)} graded; "
          f"{classifications['Disagree']} disagree. Aggregate SHA-256 {cov_go.digest(summary)}.")


if __name__ == "__main__":
    main()
