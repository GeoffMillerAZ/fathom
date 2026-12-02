"""Compare per-file standalone extract records to the pinned Actions parser."""
from collections import Counter
import json
from pathlib import Path
import re
import sys
import unittest

SUBJECTS = ("workflows", "cli", "framework")
USES_EDGES = {"calls_workflow", "uses_action"}


def read_json(path):
    return json.loads(path.read_text())


def public_files(replay, subject):
    report = read_json(replay / f"{subject}-public-source.json")
    if report["schema_version"] != 1:
        raise ValueError("unexpected standalone extract schema")
    files = {entry["path"]: entry for entry in report["files"]}
    if len(files) != len(report["files"]):
        raise ValueError("duplicate standalone file results")
    return files


def symbol(result, kind, name=None):
    symbols = [s for s in result["symbols"] or [] if s["kind"] == kind and (name is None or s["name"] == name)]
    if len(symbols) != 1:
        raise ValueError(f"expected one {kind} symbol named {name}, got {len(symbols)}")
    return symbols[0]


def site_class(value, workflow):
    if not isinstance(value, str) or "${{" in value:
        return "unknown"
    if value.startswith(("./", "$/")):
        if not workflow or workflow_path(value[2:]):
            return "local"
        return "unknown"
    if not workflow and value.startswith(".\\"):
        return "local"
    if not workflow and value.startswith("docker://") and len(value) > len("docker://"):
        return "container"
    location, sep, version = value.partition("@")
    if not sep or not version or "@" in version or any(c.isspace() for c in version):
        return "unknown"
    parts = location.split("/", 2)
    if len(parts) < 2 or any(not re.fullmatch(r"[A-Za-z0-9_.-]+", p) for p in parts[:2]):
        return "unknown"
    if workflow and (len(parts) != 3 or not workflow_path(parts[2])):
        return "unknown"
    if re.fullmatch(r"[0-9a-fA-F]{40}", version):
        return "commit"
    for namespace, pin in (("refs/tags/", "tag"), ("refs/heads/", "branch")):
        if version.startswith(namespace) and len(version) > len(namespace):
            return pin
    return "unknown"


def workflow_path(path):
    return re.fullmatch(r"\.github/workflows/[^/\\]+\.ya?ml", path) is not None


def permission_records(owner, prefix, declaration):
    if declaration is None:
        return
    grants = declaration["grants"]
    yield owner, prefix, "map" if isinstance(grants, dict) else grants, declaration["line"]
    for record in declaration["records"]:
        yield owner, f'{prefix}.{record["name"]}.grant', record["value"], record["line"]


def contract_records(root, entry):
    decl = entry["declaration"]
    if decl is None:
        return
    prefix = "gha.workflow_call"
    yield root, prefix, "declared", entry["declaration_line"]
    for topic in ("input", "secret"):
        for field in decl[topic + "s"]:
            key = f'{prefix}.{topic}.{field["name"]}'
            yield root, key + ".present", "declared", field["line"]
            if field["required"]:
                yield root, key + ".required", "true", field["required_line"]
            if topic == "input":
                yield root, key + ".type", field["type"], field["type_line"]
                if field["has_default"]:
                    yield root, key + ".default", field["default_class"], field["default_line"]
    for out in decl["output_sites"]:
        yield root, f'{prefix}.output.{out["name"]}.present', "declared", out["line"]


def supplied_records(owner, call):
    for site in call["input_sites"]:
        yield owner, f'gha.with.{site["name"]}.class', "<supplied>", site["line"]
    for site in call["secret_sites"]:
        yield owner, f'gha.secret.{site["name"]}.present', "supplied", site["line"]
    if call["inherited"]:
        yield owner, "gha.secrets.mode", "inherit", call["inherit_line"]


def use_records(owner, uses, workflow):
    for site in uses:
        yield owner, "gha.uses.pin_class", site_class(site["value"], workflow), site["line"]


def compare_records(result, native):
    workflow = "jobs" in native
    roots = "GHAWorkflow" if workflow else "GHAActionDef"
    root = symbol(result, roots, native["name"])["key"]
    expected, sites = Counter(), Counter()
    if workflow:
        expected.update(permission_records(root, "gha.workflow.permissions", native["permissions"]))
        expected.update(contract_records(root, native))
        jobs = native["jobs"]
        emitted = Counter((s["name"], s["line"]) for s in result["symbols"] or [] if s["kind"] == "GHAJob")
        require_equal(emitted, Counter((job["id"], job["job_line"]) for job in jobs), "job declarations")
        for job in jobs:
            owner = symbol(result, "GHAJob", job["id"])["key"]
            expected.update(permission_records(owner, "gha.job.permissions", job["permissions"]))
            caller = job["contract"]
            expected.update(use_records(owner, job["uses"], caller is not None))
            if caller is not None:
                expected.update(supplied_records(owner, caller))
            edge = "calls_workflow" if caller is not None else "uses_action"
            sites.update((owner, edge, site["line"]) for site in job["uses"])
    else:
        expected.update(use_records(root, native["uses"], False))
        sites.update((root, "uses_action", site["line"]) for site in native["uses"])

    actual = Counter()
    for f in result["facts"] or []:
        key, value = f["key"], f["value"]
        if key.startswith("gha.with.") and key.endswith(".class"):
            value = "<supplied>"
        elif not (key.startswith(("gha.workflow.permissions", "gha.job.permissions", "gha.workflow_call.", "gha.secret."))
                  or key in {"gha.workflow_call", "gha.secrets.mode", "gha.uses.pin_class"}):
            continue
        actual[f["entity"], key, value, f["line"]] += 1
    require_equal(actual, expected, "source records")
    require_equal(Counter(site for site, _, _ in public_uses(result)), sites, "uses identities")


def public_uses(result):
    for reference in result["references"] or []:
        if reference["edge"] in USES_EDGES:
            yield (reference["from"], reference["edge"], reference["line"]), reference["raw"] or reference["to"], ""
    for unresolved in result["unresolved"] or []:
        if unresolved["edge"] in USES_EDGES and unresolved["reason"] in {"no-target", "invalid-uses", "uses-expression", "local-path-spelling"}:
            yield (unresolved["from"], unresolved["edge"], unresolved["line"]), unresolved["raw"], unresolved["reason"]


def require_equal(actual, expected, what):
    if actual != expected:
        missing, extra = expected - actual, actual - expected
        raise ValueError(f"{what}: missing {list(missing.items())[:12]}; extra {list(extra.items())[:12]}")


class TestPublicSourceRecords(unittest.TestCase):
    def test_pinned_records(self):
        totals = Counter()
        failures = []
        for subject in SUBJECTS:
            files = public_files(REPLAY, subject)
            native = read_json(REPLAY / f"{subject}-records.json")
            selected = set((ORACLE / f"{subject}-selected.txt").read_text().splitlines())
            accepted = set((ORACLE / f"{subject}-accepted.txt").read_text().splitlines())
            self.assertEqual(set(files), selected)
            self.assertEqual(set(native), accepted)
            counts = Counter(selected=len(selected), native_rejected=len(selected - accepted))
            for path in sorted(selected):
                entry = files[path]
                self.assertFalse(entry["error"], path)
                result = entry["result"]
                if result["skipped"] == "generated":
                    counts["outside_dispatch"] += 1
                    continue
                if path not in accepted:
                    continue
                try:
                    self.assertFalse(result["incomplete"], path)
                    compare_records(result, native[path])
                except (AssertionError, ValueError) as error:
                    failures.append(f"{subject}/{path}: {error}")
                    continue
                counts["matched"] += 1
                jobs = native[path].get("jobs", [])
                counts["jobs"] += len(jobs)
                counts["permissions"] += (native[path].get("permissions") is not None) + sum(
                    job["permissions"] is not None for job in jobs)
                counts["uses"] += len(native[path].get("uses", [])) + sum(len(job["uses"]) for job in jobs)
                counts["declarations"] += native[path].get("declaration") is not None
                counts["calls"] += sum(job["contract"] is not None for job in jobs)
            print(f"{subject} {dict(sorted(counts.items()))}")
            totals.update(counts)
        print(f"total {dict(sorted(totals.items()))}")
        self.assertFalse(failures, "\n".join(failures))
        self.assertEqual(totals, {
            "selected": 158, "native_rejected": 1, "outside_dispatch": 16, "matched": 141,
            "jobs": 321, "permissions": 115, "uses": 606, "declarations": 18, "calls": 218,
        })

    def test_permission_name_pin_corruptions(self):
        for field, suffix in (("gha.workflow.permissions", ".grant"), ("gha.with.", ".class"), ("gha.uses.pin_class", "")):
            mutated = False
            for subject in SUBJECTS:
                native = read_json(REPLAY / f"{subject}-records.json")
                for path, entry in public_files(REPLAY, subject).items():
                    result = entry["result"]
                    if path not in native or result["skipped"] or result["incomplete"]:
                        continue
                    for fact in result["facts"] or []:
                        if fact["key"].startswith(field) and fact["key"].endswith(suffix):
                            with self.subTest(field=field):
                                if field == "gha.with.":
                                    fact["key"] = "gha.with.fabricated.class"
                                else:
                                    fact["value"] = "fabricated"
                                with self.assertRaisesRegex(ValueError, "source records: missing"):
                                    compare_records(result, native[path])
                            mutated = True
                            break
                    if mutated:
                        break
                if mutated:
                    break
            self.assertTrue(mutated, field)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(f"usage: {sys.argv[0]} REPLAY_DIR ORACLE_DIR")
    REPLAY, ORACLE = map(Path, sys.argv[1:])
    unittest.main(argv=[sys.argv[0]])
