"""Grade every public Actions link and validate its source and target identity."""
from collections import Counter, defaultdict
from copy import deepcopy
from pathlib import Path, PurePosixPath
import posixpath
import sys
import unittest

from test_library_source_records import SUBJECTS, public_files, public_uses, read_json, require_equal, symbol


def native_endpoints(oracle, comparable):
    return Counter({
        (edge["path"], f"{PurePosixPath(edge['path']).stem}.{edge['from']}", edge["to_path"]): 1
        for edge in oracle["cross_references"]
        if PurePosixPath(edge["to_path"]).parent == PurePosixPath(".github/workflows")
        and edge["path"] in comparable and edge["to_path"] in comparable
    })


def link_identity(link):
    return link["from"]["path"], link["from"]["key"], link["edge"], link["line"]


def readable(entry):
    return bool(entry and not entry["error"] and not entry["result"]["skipped"]
                and not entry["result"]["incomplete"] and entry["result"]["dialect"] == "github-actions")


def action_paths(raw):
    directory = posixpath.normpath(raw[2:])
    return [posixpath.join(directory, name).removeprefix("./") for name in ("action.yml", "action.yaml")]


def expected_outcome(files, site, raw, disclosure):
    source, _, edge, _ = site
    if not readable(files[source]) or disclosure in {"invalid-uses", "local-path-spelling"}:
        return "unknown", "unreadable", None
    if disclosure == "uses-expression":
        return "unknown", "needs-render", None
    if not raw.startswith(("./", "$/")):
        return "unknown", "remote", None
    if edge == "uses_action":
        candidates = [path for path in action_paths(raw) if path in files]
        if len(candidates) > 1:
            return "unknown", "ambiguous", None
    else:
        candidates = [raw[2:]] if raw[2:] in files else []
    if not candidates:
        return "unknown", "target-not-in-tree", None
    target = candidates[0]
    if not readable(files[target]):
        return "unknown", "unreadable", None
    if edge == "calls_workflow" and not any(
        fact["key"] == "gha.workflow_call" and fact["value"] == "declared"
        for fact in files[target]["result"]["facts"] or []
    ):
        return "unknown", "target-not-in-tree", None
    return "linked", "", target


def grade(report, files, endpoints):
    sources = defaultdict(list)
    for path, entry in files.items():
        if not entry["error"]:
            for identity, raw, disclosure in public_uses(entry["result"]):
                sources[(path, *identity)].append((raw, disclosure))
    require_equal(Counter(map(link_identity, report["links"])),
                  Counter({site: len(uses) for site, uses in sources.items()}), "link site identities")
    outcomes = Counter((site, *expected_outcome(files, site, raw, disclosure))
                       for site, uses in sources.items() for raw, disclosure in uses)
    observed = Counter((link_identity(link), link["status"], link.get("reason", ""),
                        link["to"]["path"] if link["to"] is not None else None)
                       for link in report["links"])
    require_equal(observed, outcomes, "source site outcomes")

    reasons, matched = Counter(), Counter()
    for link in report["links"]:
        if link["family"] != "github-actions":
            raise ValueError(f"unexpected link family {link['family']}")
        site = link_identity(link)
        edge, status, target = link["edge"], link["status"], link["to"]
        if status == "unknown":
            if target is not None or link.get("checks"):
                raise ValueError(f"unknown link has definite endpoint or checks: {site}")
            reasons[edge, link["reason"]] += 1
            continue
        if status != "linked" or target is None or link.get("reason"):
            raise ValueError(f"invalid linked row: {site}")

        file = files.get(target["path"])
        if not readable(file):
            raise ValueError(f"link to unreadable target: {site}")
        result = file["result"]
        kind = "GHAWorkflow" if edge == "calls_workflow" else "GHAActionDef"
        key = symbol(result, kind)["key"]
        if target["key"] != key:
            raise ValueError(f"target key {target['key']} is not declared as {key}: {site}")

        if edge == "calls_workflow":
            endpoint = (site[0], site[1], target["path"])
            matched[endpoint] += 1
            reasons[edge, "oracle-agreeing" if matched[endpoint] <= endpoints[endpoint] else "disagreed"] += 1
        else:
            reasons[edge, "outside-native-loader"] += 1
    require_equal(matched, endpoints, "native file endpoints")
    if sum(reasons.values()) != len(report["links"]):
        raise ValueError("one or more emitted sites were not graded")
    return reasons


class TestLibraryLinkSites(unittest.TestCase):
    maxDiff = None

    def test_pinned_public_links(self):
        for subject, expected in EXPECTED.items():
            with self.subTest(subject=subject):
                report, files, endpoints, comparable = replay(subject)
                self.assertEqual(report["schema_version"], 1)
                self.assertEqual(report["files_read"], len(files))
                self.assertEqual(len(comparable), expected[0])
                self.assertEqual(Counter(row["reason"] for row in report["skipped"]), expected[1])
                classified = grade(report, files, endpoints)
                print(f"{subject} native_file_endpoints={sum(endpoints.values())} "
                      f"resolved_link_sites={sum(endpoints.values())}/{len(report['links'])} "
                      f"split={dict(sorted(classified.items()))}")
                self.assertEqual(classified, expected[2])

    def test_link_identity_corruptions(self):
        original, files, endpoints, _ = replay("framework")
        first = next(i for i, l in enumerate(original["links"]) if l["status"] == "linked")
        a, b = [i for i, l in enumerate(original["links"]) if l.get("reason") == "remote"
                and l["edge"] == "calls_workflow"][:2]
        for mutation, diagnostic in (
            ("omission", "link site identities"),
            ("reason omission", "link site identities"),
            ("target", "target key"),
            ("line", "link site identities"),
            ("duplicate", "link site identities"),
        ):
            with self.subTest(mutation=mutation), self.assertRaisesRegex(ValueError, diagnostic):
                report = deepcopy(original)
                rows = report["links"]
                if mutation == "omission":
                    del rows[a]
                elif mutation == "reason omission":
                    report["links"] = [row for row in rows if row.get("reason") != "remote"]
                elif mutation == "target":
                    rows[first]["to"]["key"] = "fabricated"
                elif mutation == "line":
                    rows[first]["line"] += 1
                else:
                    rows[b] = rows[a]
                grade(report, files, endpoints)


    def test_status_cannot_move_between_sites(self):
        report, files, endpoints, _ = replay("framework")
        rows = report["links"]
        linked = next(row for row in rows if row["from"]["path"].endswith("/_bazel-build-test.yml") and row["line"] == 81)
        unreadable = next(row for row in rows if row["from"]["path"].endswith("/linux-test/action.yml") and row["line"] == 65)
        self.assertEqual(linked["status"], "linked")
        self.assertEqual(unreadable["reason"], "unreadable")
        linked["status"], unreadable["status"] = unreadable["status"], linked["status"]
        linked["to"], unreadable["to"] = unreadable["to"], linked["to"]
        linked["reason"] = unreadable.pop("reason")
        with self.assertRaisesRegex(ValueError, "source site outcomes"):
            grade(report, files, endpoints)


def replay(subject):
    report = read_json(REPLAY / f"{subject}-public-links.json")
    oracle = read_json(ORACLE / f"{subject}-xrefs.json")
    accepted = set((ORACLE / f"{subject}-accepted.txt").read_text().splitlines())
    files = public_files(REPLAY, subject)
    comparable = accepted - {s["path"] for s in report["skipped"] if s["reason"] == "generated"}
    return report, files, native_endpoints(oracle, comparable), comparable


EXPECTED = {
    "workflows": (9, {}, {("uses_action", "remote"): 13}),
    "cli": (15, {}, {("uses_action", "remote"): 44}),
    "framework": (117, {"generated": 16, "unreadable": 1}, {
        ("calls_workflow", "oracle-agreeing"): 170,
        ("calls_workflow", "remote"): 48,
        ("uses_action", "remote"): 249,
        ("uses_action", "target-not-in-tree"): 7,
        ("uses_action", "unreadable"): 13,
        ("uses_action", "outside-native-loader"): 75,
    }),
}


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(f"usage: {sys.argv[0]} REPLAY_DIR ORACLE_DIR")
    REPLAY, ORACLE = map(Path, sys.argv[1:])
    unittest.main(argv=[sys.argv[0]])
