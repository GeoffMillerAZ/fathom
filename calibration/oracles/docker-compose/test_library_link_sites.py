"""Grade every site in public fathom-lang links JSON against Compose config."""
import json
from collections import Counter, defaultdict
from copy import deepcopy
from pathlib import Path, PurePosixPath
import posixpath
import subprocess
import sys
import unittest


def collect_source(subject):
    root = CORPUS / subject
    if subject == "suite":
        root = root / "pkg/e2e/fixtures"
    inventory = sorted(file.relative_to(root).as_posix() for file in root.rglob("*")
                       if not file.is_symlink() and file.is_file()
                       and not ({".git", ".hg", ".svn"} & set(file.relative_to(root).parts)))
    siblings = REPLAY / f"{subject}-inventory.txt"
    siblings.write_text("".join(name + "\n" for name in inventory))
    yaml_files = [name for name in inventory if PurePosixPath(name).suffix in {".yaml", ".yml"}]
    files = {}
    for start in range(0, len(yaml_files), 150):
        cmd = [str(BINARY), "extract", "-root", str(root), "-siblings", str(siblings)]
        batch = subprocess.run(cmd + yaml_files[start:start + 150], capture_output=True, check=False)
        if batch.returncode not in (0, 1):
            raise ValueError(f"extract exited {batch.returncode}: {batch.stderr.decode()}")
        report = json.loads(batch.stdout)
        if report["schema_version"] != 1:
            raise ValueError("unexpected extract schema")
        files.update((entry["path"], entry) for entry in report["files"])
    if set(files) != set(yaml_files):
        raise ValueError("extract omitted source paths")
    (REPLAY / f"{subject}-public-source.json").write_text(json.dumps(files))
    return files, set(inventory)


def link_key(link):
    source, target = link["from"], link["to"]
    return (source["path"], source["key"], link["edge"], link["line"], link["status"],
            link.get("reason", ""), target["path"] if target else "", target["key"] if target else "")


def source_outcomes(files, inventory):
    def compose_target(file, kind, name=None):
        entry = files.get(file)
        if not entry:
            return "", "target-not-in-tree"
        doc = entry["result"]
        if not doc or doc["incomplete"] or doc["skipped"] or doc["dialect"] != "docker-compose":
            return "", "unreadable"
        keys = [sym["key"] for sym in doc["symbols"] or [] if sym["kind"] == kind and (name is None or sym["name"] == name)]
        if len(keys) == 1:
            return keys[0], ""
        return "", "ambiguous" if len(keys) > 1 else "target-not-in-tree"

    expected = Counter()
    for file, entry in files.items():
        doc = entry["result"]
        if not doc or doc["dialect"] != "docker-compose":
            continue
        facts = defaultdict(dict)
        for fact in doc["facts"] or []:
            facts[fact["entity"]][fact["key"]] = (fact["value"], fact["line"])
        merged = {(site["from"], site["edge"]) for site in doc["unresolved"] or []
                  if site["reason"] == "merged-configuration"}
        refs = doc["references"] or []

        def emit(owner, edge, line, reason="", target="", target_key=""):
            status = "unknown" if reason else "linked"
            expected[file, owner, edge, line, status, reason, target if not reason else "",
                     target_key if not reason else ""] += 1

        for ref in refs:
            if ref["edge"] == "includes":
                key, reason = compose_target(ref["to"], "ComposeFile")
                owner = ref["from"] or next(sym["key"] for sym in doc["symbols"] or [] if sym["kind"] == "ComposeFile")
                emit(owner, "includes", ref["line"], reason, ref["to"], key)

        for owner, values in facts.items():
            def source_kind(prefixes):
                classes = [values.get(prefix + "_class", ("", 0))[0] for prefix in prefixes]
                if doc["incomplete"] or doc["skipped"]:
                    return "unreadable"
                if "expression" in classes or any((owner, prefix) in merged for prefix in prefixes):
                    return "needs-render"
                return "unreadable" if "unknown" in classes else ""

            build = "compose.build."
            if build + "context_class" in values and values.get(build + "dockerfile_class", ("", 0))[0] != "inline":
                line = values.get(build + "dockerfile_class", values[build + "context_class"])[1]
                reason = source_kind([build + "context", build + "dockerfile"])
                refs_at_site = [r["to"] for r in refs if r["edge"] == "build_dockerfile"
                                and r["from"] == owner and r["line"] == line]
                target = refs_at_site[0] if refs_at_site else ""
                if not reason and target not in inventory:
                    reason = "target-not-in-tree"
                emit(owner, "build_dockerfile", line, reason, target)
            extends = "compose.extends."
            if extends + "service_class" in values:
                line = values.get(extends + "file", values[extends + "service_class"])[1]
                target = file
                if extends + "file" in values:
                    target = posixpath.normpath(posixpath.join(posixpath.dirname(file), values[extends + "file"][0]))
                key, reason = compose_target(target, "ComposeService", values.get(extends + "service", ("", 0))[0])
                emit(owner, "extends", line, source_kind([extends + "file", extends + "service"]) or reason, target, key)
    return expected


def check_occurrences(report, expected):
    observed = Counter(map(link_key, report["links"]))
    if observed != expected:
        raise ValueError(f"source site outcomes: missing {list((expected-observed).items())[:10]}; "
                         f"extra {list((observed-expected).items())[:10]}")


class TestLibraryLinkSites(unittest.TestCase):
    maxDiff = None

    @classmethod
    def setUpClass(cls):
        cls.sources = {subject: collect_source(subject) for subject in EXPECTED}

    def test_pinned_public_links(self):
        for subject, expected in EXPECTED.items():
            with self.subTest(subject=subject):
                report = read_json(REPLAY / f"{subject}-public-links.json")
                native = read_json(ORACLE / f"{subject}.json")
                check_occurrences(report, source_outcomes(*self.sources[subject]))
                self.assertEqual(report["schema_version"], 1)
                other_skips = {
                    (row["path"], row["reason"]) for row in report["skipped"]
                    if row["reason"] not in {"binary", "generated", "unclassified", "vcs-metadata"}
                }
                self.assertEqual(len(other_skips), expected[0])
                for path, reason in other_skips:
                    self.assertEqual(reason, "unreadable")
                    self.assertTrue(PurePosixPath(path).name.startswith("tsconfig"))
                    self.assertEqual(PurePosixPath(path).suffix, ".json")

                native_endpoints = {
                    (edge["path"], f"{PurePosixPath(edge['path']).stem}.{edge['from']}", edge["to_path"])
                    for edge in native["cross_references"]
                }
                classified = Counter()
                attested = Counter()
                sites = set()
                for link in report["links"]:
                    self.assertEqual(link["family"], "docker-compose")
                    edge, status = link["edge"], link["status"]
                    site = (link["from"]["path"], link["from"]["key"], edge, link["line"])
                    self.assertGreater(link["line"], 0)
                    self.assertNotIn(site, sites)
                    sites.add(site)
                    if status == "unknown":
                        self.assertIsNone(link["to"])
                        classified[(edge, link["reason"])] += 1
                        continue

                    self.assertEqual(status, "linked")
                    self.assertIsNotNone(link["to"])
                    self.assertNotIn("reason", link)
                    target = link["to"]
                    if edge == "build_dockerfile":
                        self.assertEqual(target["key"], "")
                    elif edge == "includes":
                        filename = PurePosixPath(target["path"])
                        self.assertEqual(target["key"], f"{filename.stem}.{filename.name}")
                    else:
                        self.assertEqual(edge, "extends")
                        self.assertEqual(subject, "suite")
                        # The pinned config's common.yaml declares this service.
                        self.assertEqual((target["path"], target["key"]), ("publish/common.yaml", "common.foo"))
                    endpoint = (link["from"]["path"], link["from"]["key"], target["path"])
                    if endpoint in native_endpoints:
                        attested[endpoint] += 1
                        classified[(edge, "oracle-agreeing")] += 1
                    else:
                        classified[(edge, "outside-native-endpoint-scope")] += 1

                self.assertEqual(attested, Counter({endpoint: 1 for endpoint in native_endpoints}))
                self.assertEqual(classified, expected[1])
                self.assertEqual(sum(classified.values()), len(report["links"]))
                agreeing = sum(attested.values())
                print(f"{subject} resolved_link_sites={agreeing}/{len(report['links'])} "
                      f"native_file_endpoints={len(native_endpoints)} split={dict(sorted(classified.items()))}")


    def test_outcome_path_and_line_mutations(self):
        original = read_json(REPLAY / "suite-public-links.json")
        expected = source_outcomes(*self.sources["suite"])
        for mutation in ("unknown swap", "ungrounded paths", "line shift"):
            with self.subTest(mutation=mutation), self.assertRaisesRegex(ValueError, "source site outcomes"):
                report = deepcopy(original)
                rows = report["links"]
                if mutation == "unknown swap":
                    one, two = [row for row in rows if row["status"] == "unknown"][:2]
                    one["reason"], two["reason"] = two["reason"], one["reason"]
                elif mutation == "ungrounded paths":
                    row = next(r for r in rows if r["from"]["path"] == "build-dependencies/classic.yaml"
                               and r["edge"] == "build_dockerfile")
                    row["from"]["path"], row["to"]["path"] = "invented/compose.yaml", "invented/Dockerfile"
                else:
                    for row in rows:
                        row["line"] += 10000
                check_occurrences(report, expected)


def read_json(path):
    return json.loads(path.read_text())


EXPECTED = {
    "samples": (3, {("build_dockerfile", "oracle-agreeing"): 36}),
    "suite": (0, {
        ("build_dockerfile", "oracle-agreeing"): 35,
        ("build_dockerfile", "outside-native-endpoint-scope"): 5,
        ("build_dockerfile", "needs-render"): 1,
        ("build_dockerfile", "target-not-in-tree"): 1,
        ("extends", "oracle-agreeing"): 1,
        ("includes", "oracle-agreeing"): 2,
    }),
}


if __name__ == "__main__":
    if len(sys.argv) != 5:
        sys.exit(f"usage: {sys.argv[0]} REPLAY_DIR ORACLE_DIR FATHOM_LANG CORPUS_DIR")
    REPLAY, ORACLE, BINARY, CORPUS = (Path(arg).resolve() for arg in sys.argv[1:])
    unittest.main(argv=[sys.argv[0]])
