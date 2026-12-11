import os
import unittest

from replay import grade_batch, javascript_mode, read_acceptance


class JavaScriptContext(unittest.TestCase):
    def test_written_module_context(self):
        packages = {
            "package.json": b'{"type":"commonjs"}',
            "lib/esm/package.json": b'{"type":"module"}',
            "lib/auto/package.json": b'{}',
        }
        for authored, mode in (
            ("lib/main.js", "commonjs"),
            ("lib/esm/main.js", "module"),
            ("lib/auto/main.js", "auto"),
            ("lib/esm/main.cjs", "commonjs"),
            ("lib/main.mjs", "module"),
        ):
            with self.subTest(authored=authored):
                self.assertEqual(javascript_mode(authored, packages.get), mode)

    @unittest.skipUnless(os.environ.get("LX3_NODE"), "set LX3_NODE to pinned Node")
    def test_top_level_return_by_mode(self):
        node = os.environ["LX3_NODE"]
        source = b"return;\n"
        self.assertTrue(read_acceptance([node, "--check", "--input-type=commonjs", "-"], source))
        self.assertFalse(read_acceptance([node, "--check", "--input-type=module", "-"], source))


class ReplayRefusals(unittest.TestCase):
    def test_operational_native_error_never_counts_as_rejection(self):
        import subprocess
        from unittest.mock import patch

        operational = subprocess.CompletedProcess(["tofu", "fmt"], 1, b"", b"unknown flag\n")
        with patch("replay.subprocess.run", return_value=operational):
            with self.assertRaisesRegex(RuntimeError, "parse rejection"):
                read_acceptance(["tofu", "fmt"])

    def test_nested_native_parse_diagnostic_counts_as_rejection(self):
        import subprocess
        from unittest.mock import patch

        rejected = subprocess.CompletedProcess(
            ["tofu","fmt"], 2, b"",
            b"Error: Invalid expression\n\n  on <stdin> line 12, in locals:\n",
        )
        with patch("replay.subprocess.run", return_value=rejected):
            self.assertIs(read_acceptance(["tofu","fmt"]), False)

    def test_native_batch_requires_one_boolean_or_null_per_case(self):
        from unittest.mock import patch

        for reply in ('["failed", null]', '[0, true]', '[true]', '{"a": false}', '[true, null, false]'):
            with self.subTest(reply=reply), patch("replay.invoke", return_value=reply.encode()):
                cases = [{"scratch_file": "a", "door": {}}, {"scratch_file": "b", "door": {}}]
                with self.assertRaisesRegex(ValueError, "native batch"):
                    grade_batch(cases, ["native-oracle"])
                self.assertEqual([case["door"] for case in cases], [{}, {}])
        with patch("replay.invoke", return_value=b"[false, null]"):
            cases = [{"scratch_file": "a", "door": {}}, {"scratch_file": "b", "door": {}}]
            grade_batch(cases, ["native-oracle"])
        self.assertEqual([case["door"]["native"] for case in cases], [False, None])

    def test_git_sparse_selection_respects_directory_boundaries(self):
        from pathlib import Path
        import subprocess
        import tempfile
        from replay import scoped_paths

        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            subprocess.run(["git", "init", "-q", root], check=True)
            paths = ["charts/chart/Chart.yaml", "charts-extra/chart/Chart.yaml",
                     "viz/charts/chart/Chart.yaml", "viz/charts-old/chart/Chart.yaml"]
            pin = {"directory": "helm", "sparse": ["/charts/", "/viz/charts/"]}
            self.assertEqual(scoped_paths(paths, pin, root, root), [paths[0], paths[2]])


class ReceiptIntegrity(unittest.TestCase):
    def test_dropped_or_substituted_case_does_not_match_published_receipt(self):
        from hashlib import sha256
        import json
        from pathlib import Path
        from tempfile import TemporaryDirectory
        from verify_projection import load_receipts

        original = {"dialect": "python", "mutation": "original", "path": "a.py"}
        trial = {"dialect": "python", "mutation": "delete-delimiter", "path": "a.py"}
        other = {"dialect": "python", "mutation": "original", "path": "b.py"}
        cases = [original, trial, other]
        raw = json.dumps(cases).encode()
        expected = sha256(raw).hexdigest()
        with TemporaryDirectory() as name:
            root = Path(name)
            aggregate = root / "cases.json"
            aggregate.write_bytes(raw)
            self.assertEqual(load_receipts(root, expected), {"python": cases})
            for altered in ([other], [original, other], [original, trial, {**other, "path": "c.py"}]):
                aggregate.write_text(json.dumps(altered))
                with self.assertRaisesRegex(ValueError, "published receipt"):
                    load_receipts(root, expected)
            aggregate.write_bytes(raw)
            (root / "python-cases.json").write_text(json.dumps([other]))
            with self.assertRaisesRegex(ValueError, "receipt shard"):
                load_receipts(root, expected)


class DispatchedProjection(unittest.TestCase):
    def test_dropped_or_substituted_python_diagnostic_is_rejected(self):
        from verify_projection import check_projection

        states = {"python": "proven"}
        case = {"path": "fixture.py", "dialect": "python", "mutation": "delete-delimiter",
                "door": {"dialect": "python", "observed": True, "skipped": "",
                         "count": 1, "incomplete": False}}
        position = {"line": 2, "column": 3, "end_line": 2, "kind": "missing", "expected": ")"}
        row = {"path": "fixture.py", "error": "", "dialect": "python", "checked": True,
               "check_state": "proven", "clean": False, "incomplete": False,
               "syntax_error_count": 1, "syntax_errors": [position]}
        check_projection(case, row, states, [position])
        for bad in ({}, {**position, "column": 4}, {**position, "kind": "error"},
                    {**position, "line": True}, {**position, "unexpected": "value"}):
            with self.subTest(bad=bad), self.assertRaisesRegex(ValueError, "syntax (diagnostic|projection)"):
                check_projection(case, {**row, "syntax_errors": [bad]}, states, [position])
        row.update(syntax_error_count=0, syntax_errors=[], clean=True)
        with self.assertRaisesRegex(ValueError, "dispatched syntax projection differs"):
            check_projection(case, row, states, [position])


class BuildKitGrade(unittest.TestCase):
    def test_single_validated_outcome(self):
        from pathlib import Path
        from types import SimpleNamespace
        from unittest.mock import patch
        from replay import NativeOperationalError, native_check

        case = {"dialect": "dockerfile"}
        args = SimpleNamespace(buildkit="fake-buildkit")
        with patch("replay.Path.read_bytes", return_value=b""):
            for raw, want in (
                (b'{"files":1,"parsed":1,"stages":3}', True),
                (b'{"files":1,"parser-rejected":1}', False),
                (b'{"files":1,"instruction-rejected":1}', False),
                (b'{"files":1,"parsed":0,"instruction-rejected":1}', False),
            ):
                with self.subTest(raw=raw), patch("replay.invoke", return_value=raw):
                    self.assertIs(native_check(case, Path("Dockerfile"), args), want)
            for raw in (
                b'{}', b'{"files":1}', b'{"files":true,"parsed":1}', b'{"files":1.0,"parsed":1}',
                b'{"files":1,"parsed":"1"}', b'{"files":1,"parsed":true}',
                b'{"files":1,"parsed":2}', b'{"files":1,"parsed":1,"instruction-rejected":1}',
                b'{"files":1,"parser-rejected":1,"instruction-rejected":1}',
                b'{"files":1,"parsed":0,"parsed":1}', b'{"files":1,"parsed":-1}', b'null',
            ):
                with self.subTest(raw=raw), patch("replay.invoke", return_value=raw):
                    with self.assertRaisesRegex(NativeOperationalError, "BuildKit"):
                        native_check(case, Path("Dockerfile"), args)


class PublishedCounts(unittest.TestCase):
    def test_single_cell_count_and_population_tampering_fail(self):
        from receipt_counts import population_format, table_header, verify_reading_counts

        tallies = {
            "go": dict(cases=4, inapplicable=1, accepted=1, rejected_originals=1,
                       false_alarms=0, rejected=1, reported=1, uncovered=0),
            "c": dict(cases=1, inapplicable=0, accepted=0, rejected_originals=0,
                      false_alarms=0, rejected=0, reported=0, uncovered=1),
        }
        states = {"go": "partial", "c": "unmeasured"}
        reading = "\n".join([
            population_format.format(5, 4, 1, 1, 1, 1),
            table_header,
            "|---|---|---|---|---|---|---|",
            "| go | Native | 1 | 0 | 1 / 1 | 0 | partial |",
            "| c | Unavailable | 0 | 0 | 0 / 0 | 1 | unmeasured |",
        ])
        verify_reading_counts(reading, tallies, states)
        for old, new in (("1 / 1", "0 / 1"), ("| 1 | unmeasured |", "| 0 | unmeasured |"),
                         ("4 applicable", "5 applicable")):
            with self.subTest(new=new), self.assertRaisesRegex(ValueError, "published"):
                verify_reading_counts(reading.replace(old, new, 1), tallies, states)

    def test_compact_receipt_is_the_projection_of_the_full_receipt(self):
        from hashlib import sha256
        from receipt_counts import compact_receipt, verify_compact_receipt

        digest = "a" * 64
        cases = {"go": [
            {"mutation": "original", "door": {"dialect": "go", "native": True, "observed": True, "count": 0}},
            {"mutation": "insert-stray", "door": {"dialect": "go", "native": False, "observed": True, "count": 1}},
            {"mutation": "truncate-token", "unavailable": "no site for this mutation"},
        ]}
        receipt = compact_receipt(cases, digest)

        def reading(content):
            return f"Count receipt SHA-256 `{sha256(content).hexdigest()}`"

        verify_compact_receipt(reading(receipt), receipt, cases, digest)
        changed = receipt.replace(b"oac", b"oad", 1)
        with self.assertRaisesRegex(ValueError, "published digest"):
            verify_compact_receipt(reading(receipt), changed, cases, digest)
        with self.assertRaisesRegex(ValueError, "differs from the full receipt"):
            verify_compact_receipt(reading(changed), changed, cases, digest)
