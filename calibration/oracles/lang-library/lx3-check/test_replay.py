import json
import os
import tempfile
import unittest
from pathlib import Path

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

    def test_undecodable_native_batch_reply_is_ungraded_and_the_replay_continues(self):
        import sys
        from unittest.mock import patch

        class Unforeseen(Exception):
            """A decoder failure nobody anticipated."""

        deep = b"[" * (sys.getrecursionlimit() + 1)  # json.loads raises RecursionError
        wrong_shape = ('["failed", null]', '[0, true]', '[true]', '{"a": false}', '[true, null, false]')
        for label, reply in [("recursion", deep), ("short malformed", b"[tru"), ("empty", b"")] + [
                (shape, shape.encode()) for shape in wrong_shape]:
            with self.subTest(reply=label), patch("replay.invoke", return_value=reply):
                cases = [{"scratch_file": "a", "door": {}}, {"scratch_file": "b", "door": {}}]
                grade_batch(cases, ["native-oracle"])  # does not raise
                for case in cases:
                    self.assertIsNone(case["door"]["native"])
                    self.assertIn("native batch reply", case["native_problem"])
        with self.subTest(reply="unforeseen"), patch("replay.invoke", return_value=b"[true]"), \
                patch("replay.json.loads", side_effect=Unforeseen("boom")):
            cases = [{"scratch_file": "a", "door": {}}]
            grade_batch(cases, ["native-oracle"])
            self.assertIsNone(cases[0]["door"]["native"])
            self.assertIn("Unforeseen", cases[0]["native_problem"])
        # The replay continues: a bad first chunk does not grade or stop the second.
        replies = [deep, b"[" + b",".join([b"true"] * 4) + b"]"]
        with patch("replay.invoke", side_effect=replies):
            cases = [{"scratch_file": str(i), "door": {}} for i in range(100)]
            grade_batch(cases, ["native-oracle"])
        self.assertEqual([c["door"]["native"] for c in cases[:96]], [None] * 96)
        self.assertEqual([c["door"]["native"] for c in cases[96:]], [True] * 4)
        self.assertEqual(sum("native_problem" in c for c in cases), 96)
        with patch("replay.invoke", return_value=b"[false, null]"):
            cases = [{"scratch_file": "a", "door": {}}, {"scratch_file": "b", "door": {}}]
            grade_batch(cases, ["native-oracle"])
        self.assertEqual([case["door"]["native"] for case in cases], [False, None])
        self.assertTrue(all("native_problem" not in case for case in cases))

    def test_native_tool_failure_still_stops_the_replay(self):
        import subprocess
        from unittest.mock import patch

        failed = subprocess.CalledProcessError(1, ["native-oracle"])
        with patch("replay.invoke", side_effect=failed):
            with self.assertRaises(subprocess.CalledProcessError):
                grade_batch([{"scratch_file": "a", "door": {}}], ["native-oracle"])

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

    def test_tree_context_file_must_read_unobserved(self):
        """F160-R3(T): a file the tree decides reads unobserved, never a verdict from the file alone."""
        from verify_projection import check_projection

        states = {"helm": "partial"}
        case = {"path": "stack/templates/service.yaml", "dialect": "helm", "mutation": "original",
                "door": {"dialect": "helm", "observed": False, "skipped": "", "count": 0, "incomplete": False}}
        row = {"path": case["path"], "error": "", "dialect": "kubernetes", "checked": False,
               "check_state": "unobserved", "reason": "needs-tree-context", "advisory": True,
               "clean": False, "incomplete": True, "syntax_error_count": 0, "syntax_errors": []}
        check_projection(case, row, states, [], tree=True, alone="kubernetes")
        with self.assertRaisesRegex(ValueError, "dispatched syntax projection differs"):
            check_projection(case, row, states, [], tree=False)  # unobserved without a tree dependence
        for bad in ({"check_state": "partial"}, {"reason": ""}, {"checked": True}, {"clean": True},
                    {"incomplete": False}, {"advisory": False}, {"dialect": "helm"},
                    {"syntax_error_count": 1}):
            with self.subTest(bad=bad), self.assertRaisesRegex(ValueError, "dispatched syntax (projection|diagnostic)"):
                check_projection(case, {**row, **bad}, states, [], tree=True, alone="kubernetes")
        observed = {**row, "checked": True, "check_state": "partial", "reason": "", "advisory": False,
                    "clean": True, "incomplete": False}
        with self.assertRaisesRegex(ValueError, "dispatched syntax projection differs"):
            check_projection(case, observed, states, [], tree=True, alone="kubernetes")  # an r5-shaped observation of a tree file


class RawDoor(unittest.TestCase):
    def test_raw_door_differs_from_the_tree_only_in_the_withholding_hook(self):
        from build_raw_door import MARKER, SOURCE, raw_source

        source = (Path(__file__).resolve().parents[4] / SOURCE).read_text()
        raw = raw_source(source)
        self.assertEqual(raw.replace(MARKER + "\treturn false\n", MARKER, 1), source)
        with self.assertRaisesRegex(ValueError, "withholding hook"):
            raw_source(source.replace("syntaxWithheld", "other"))


class FrozenDockerfileGrades(unittest.TestCase):
    """F160-R3(N): the BuildKit adapter is not part of the replay. The Dockerfile cell keeps the grades r5 published."""

    def test_replay_has_no_buildkit_adapter(self):
        import replay

        self.assertFalse(hasattr(replay, "buildkit_grade"))
        self.assertNotIn("--buildkit", open(replay.__file__).read())

    def test_frozen_grade_is_copied_by_identity_and_never_regraded(self):
        from pathlib import Path
        from types import SimpleNamespace
        from unittest.mock import patch
        from replay import freeze_dockerfile_grades, native_check

        frozen = [
            {"dialect": "dockerfile", "origin": "o", "source_path": "p", "path": "Dockerfile", "mutation": "original",
             "sha256": "aa", "door": {"native": True}},
            {"dialect": "dockerfile", "origin": "o", "source_path": "p", "path": "Dockerfile", "mutation": "truncate-token",
             "sha256": "bb", "door": {"native": None}, "native_problem": "BuildKit did not return a valid count object"},
            {"dialect": "go", "origin": "o", "source_path": "q", "path": "a.go", "mutation": "original",
             "sha256": "cc", "door": {"native": True}},
        ]
        grades = freeze_dockerfile_grades(frozen)
        self.assertEqual(len(grades), 2)
        case = {"dialect": "dockerfile", "origin": "o", "source_path": "p", "path": "Dockerfile",
                "mutation": "original", "sha256": "aa"}
        args = SimpleNamespace(frozen_dockerfile=grades)
        with patch("replay.invoke", side_effect=AssertionError("a native tool ran")):
            self.assertIs(native_check(case, Path("Dockerfile"), args), True)
        changed = dict(case, sha256="zz")
        with self.assertRaisesRegex(ValueError, "frozen .* grade"):
            native_check(changed, Path("Dockerfile"), args)
        absent = dict(case, mutation="insert-stray")
        with self.assertRaisesRegex(ValueError, "frozen .* grade"):
            native_check(absent, Path("Dockerfile"), args)
        # A dialect named with --frozen-dialect takes its grades the same way,
        # because the host has no pinned tool for it. Others still run their tool.
        kube = {"dialect": "kubernetes", "origin": "o", "source_path": "k", "path": "app.yaml",
                "mutation": "original", "sha256": "kk"}
        both = freeze_dockerfile_grades(frozen + [dict(kube, door={"native": False})])
        args = SimpleNamespace(frozen_dockerfile=both, frozen_dialects={"dockerfile", "kubernetes"}, kubectl="kubectl")
        with patch("replay.read_acceptance", side_effect=AssertionError("a native tool ran")):
            self.assertIs(native_check(kube, Path("app.yaml"), args), False)
            with self.assertRaisesRegex(ValueError, "frozen .* grade"):
                native_check(dict(kube, sha256="zz"), Path("app.yaml"), args)
        with patch("replay.read_acceptance", return_value=True) as live:
            plain = SimpleNamespace(frozen_dockerfile=both, frozen_dialects={"dockerfile"}, kubectl="kubectl")
            with tempfile.TemporaryDirectory() as scratch:
                file = Path(scratch) / "app.yaml"
                file.write_bytes(b"x")
                self.assertIs(native_check(kube, file, plain), True)
            live.assert_called_once()
        # Copied grades are marked, so the receipt says which cells were not measured here.
        self.assertEqual(case.get("native_source"), "frozen")
        # Without a frozen receipt a copied dialect stops the replay, never a silent ungraded cell.
        with self.assertRaisesRegex(ValueError, "no --frozen-dockerfile"):
            native_check(case, Path("Dockerfile"), SimpleNamespace(frozen_dockerfile=None))

    def test_a_dockerfile_replay_needs_the_frozen_grades(self):
        from types import SimpleNamespace
        from replay import require_frozen_dockerfile

        require_frozen_dockerfile(["go", "dockerfile"], {"k": 1})
        require_frozen_dockerfile(["go", "python"], None)  # no Dockerfile case to grade
        with self.assertRaisesRegex(ValueError, "--frozen-dockerfile"):
            require_frozen_dockerfile(["go", "dockerfile"], None)
        # A frozen dialect with no frozen receipt, and a tool flag for a copied dialect, are errors.
        with self.assertRaisesRegex(ValueError, "--frozen-dialect needs"):
            require_frozen_dockerfile(["kustomize"], None, ["kustomize"], SimpleNamespace())
        with self.assertRaisesRegex(ValueError, "--kubectl is ignored"):
            require_frozen_dockerfile(["kubernetes"], {"k": 1}, ["kubernetes"], SimpleNamespace(kubectl="kubectl"))
        require_frozen_dockerfile(["kubernetes"], {"k": 1}, ["kubernetes"], SimpleNamespace(kubectl=None))


class NativeProvenance(unittest.TestCase):
    """The reading names which native grades the run measured and which it copied."""

    cases = {
        "go": [{"door": {"native": True}}],
        "kubernetes": [{"door": {"native": False}, "native_source": "frozen"}, {"unavailable": "no site"}],
        "c": [{"door": {"native": None}}],
    }

    def test_the_reading_names_exactly_the_marked_dialects(self):
        from receipt_counts import copied_format, measured_format, native_provenance, verify_native_disclosure

        self.assertEqual(native_provenance(self.cases), (["go"], ["kubernetes"]))
        good = f"{measured_format.format('go')}\n{copied_format.format('kubernetes')}\n"
        verify_native_disclosure(good, self.cases)
        for label, reading in {
            "no disclosure": "",
            "a copied dialect listed as measured": good.replace("go.", "go, kubernetes.", 1),
            "a dropped copied dialect": good.replace("kubernetes.", ".", 1),
            "a duplicated line": good + good,
        }.items():
            with self.assertRaisesRegex(ValueError, "provenance", msg=label):
                verify_native_disclosure(reading, self.cases)
        mixed = {"go": [{"door": {"native": True}, "native_source": "frozen"}, {"door": {"native": True}}]}
        with self.assertRaisesRegex(ValueError, "mixes"):
            native_provenance(mixed)


class PublishedCounts(unittest.TestCase):
    """F160-R3(C): nothing reads a count out of the published reading. The whole
    table is regenerated from the receipts and compared byte for byte with the
    text between two marker lines."""

    tallies = {
        "go": dict(cases=5, inapplicable=1, accepted=1, rejected_originals=1,
                   false_alarms=0, accepted_mutant_errors=1, rejected=1, reported=1, uncovered=0),
        "c": dict(cases=1, inapplicable=0, accepted=0, rejected_originals=0,
                  false_alarms=0, accepted_mutant_errors=0, rejected=0, reported=0, uncovered=1),
    }

    def reading(self):
        from receipt_counts import BEGIN_MARKER, END_MARKER, render_table

        return "\n".join(["Prose before.", BEGIN_MARKER, render_table(self.tallies).rstrip("\n"),
                          END_MARKER, "Prose after.", ""])

    def test_python_waits_for_a_later_population(self):
        from receipt_counts import check_state, render_table, tallies_from_compact

        batch = "oac" * 200 + "mrd" * 450 + "mrc" * 50 + "mac"
        receipt = json.dumps({"dialects": {"go": [batch], "python": [batch]}})
        tallies = tallies_from_compact(receipt)
        self.assertEqual(check_state(tallies["python"]), "proven")
        rendered = render_table(tallies).splitlines()
        self.assertIn("| go | 200 | 0 | 0 | 450 / 500 | 0 | proven |", rendered)
        self.assertIn("| python | 200 | 0 | 0 | 450 / 500 | 0 | partial |", rendered)

    def test_the_table_is_regenerated_from_the_receipts(self):
        from receipt_counts import verify_reading_counts

        reading = self.reading()
        self.assertIn("| c | 0 | 0 | 0 | 0 / 0 | 1 | unmeasured |", reading)
        self.assertIn("| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |", reading)
        verify_reading_counts(reading, self.tallies)

    def test_accepted_mutants_affect_proven_only(self):
        import json

        from receipt_counts import check_state, tallies_from_compact

        for originals, mutant, state in (
            (200, "mad", "partial"),
            (200, "mac", "proven"),
            (199, "mac", "partial"),
        ):
            with self.subTest(originals=originals, mutant=mutant):
                compact = json.dumps({"dialects": {"go": ["oac" * originals + "mrd" * 500 + mutant]}})
                tally = tallies_from_compact(compact)["go"]
                self.assertEqual(check_state(tally), state)
                self.assertEqual(tally["accepted_mutant_errors"], int(mutant == "mad"))
                self.assertEqual((tally["accepted"], tally["reported"], tally["rejected"]), (originals, 500, 500))

    def test_the_rendered_text_is_pinned_and_shared_with_the_generator(self):
        from receipt_counts import render_table

        # internal/langcapgen's TestRenderSyntaxTable pins the same literal.
        self.assertEqual(render_table(self.tallies), (
            "Replay population: 6 cases, 5 applicable, 1 with no edit site, 1 accepted originals, "
            "1 rejected originals, 1 rejected mutants.\n\n"
            "| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |\n"
            "|---|---:|---:|---:|---:|---:|---|\n"
            "| c | 0 | 0 | 0 | 0 / 0 | 1 | unmeasured |\n"
            "| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |\n"))

    def test_controls_each_fail(self):
        from receipt_counts import END_MARKER, verify_reading_counts

        reading = self.reading()
        row = "| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |"
        controls = {
            "changed digit": reading.replace("1 / 1", "0 / 1", 1),
            "changed digit in the population": reading.replace("5 applicable", "6 applicable", 1),
            "removed row": reading.replace(row + "\n", "", 1),
            "appended row without a leading pipe, inside the block": reading.replace(
                END_MARKER, row[1:] + "\n" + END_MARKER, 1),
            "appended row without a leading pipe, past the block": reading.replace(
                END_MARKER + "\n", END_MARKER + "\n" + row[1:] + "\n", 1),
            "appended row with its pipe, past the block": reading.replace(
                END_MARKER + "\n", END_MARKER + "\n" + row + "\n", 1),
            "duplicated row": reading.replace(row + "\n", row + "\n" + row + "\n", 1),
            "a second table elsewhere": reading + "\n" + row + "\n",
            "a second population line": reading + "\nReplay population: 0 cases.\n",
            "no markers": reading.replace(END_MARKER, "").replace(
                "<!-- lx3-syntax-table:begin -->", ""),
            "a second begin marker": reading.replace("Prose after.", "<!-- lx3-syntax-table:begin -->\nProse after."),
            "an edited state": reading.replace("| partial |", "| proven |", 1),
            "a blank line before the table": reading.replace(
                "<!-- lx3-syntax-table:begin -->\n", "<!-- lx3-syntax-table:begin -->\n\n", 1),
            "a blank line after the table": reading.replace(
                END_MARKER, "\n" + END_MARKER, 1),
            "an indented population line past the block": reading + "\n  Replay population: 0 cases.\n",
        }
        for label, text in controls.items():
            with self.subTest(label), self.assertRaisesRegex(ValueError, "published syntax table"):
                verify_reading_counts(text, self.tallies)

    def test_published_reading_is_the_table_of_its_committed_receipt(self):
        from pathlib import Path
        from receipt_counts import render_table, tallies_from_compact, verify_reading_counts

        readings = Path(__file__).resolve().parents[4] / "docs/bench/readings/library-excellence"
        compact = (readings / "lx-3-check-cases.json").read_bytes()
        verify_reading_counts((readings / "lx-3-check.md").read_bytes().decode(), tallies_from_compact(compact))
        self.assertEqual(sum(row["cases"] for row in tallies_from_compact(compact).values()), 24839)

    def test_compact_receipt_is_the_projection_of_the_full_receipt(self):
        from hashlib import sha256
        from receipt_counts import compact_receipt, tallies_from_compact, verify_compact_receipt
        from replay import tally

        digest = "a" * 64
        cases = {"go": [
            {"mutation": "original", "door": {"dialect": "go", "native": True, "observed": True, "count": 0}},
            {"mutation": "insert-stray", "door": {"dialect": "go", "native": False, "observed": True, "count": 1}},
            {"mutation": "duplicate-operator", "door": {"dialect": "go", "native": True, "observed": True, "count": 1}},
            {"mutation": "truncate-token", "unavailable": "no site for this mutation"},
        ]}
        receipt = compact_receipt(cases, digest)
        self.assertEqual(dict(tally([dict(case, dialect="go") for case in cases["go"]], cases)),
                         tallies_from_compact(receipt))

        def reading(content):
            return f"Count receipt SHA-256 `{sha256(content).hexdigest()}`"

        verify_compact_receipt(reading(receipt), receipt, cases, digest)
        changed = receipt.replace(b"oac", b"oad", 1)
        with self.assertRaisesRegex(ValueError, "published digest"):
            verify_compact_receipt(reading(receipt), changed, cases, digest)
        with self.assertRaisesRegex(ValueError, "differs from the full receipt"):
            verify_compact_receipt(reading(changed), changed, cases, digest)


class ExactReadingBytes(unittest.TestCase):
    """F165 delta: the verifier reads the published reading as bytes, so a row that ends in CRLF is not translated away."""

    def test_a_crlf_row_in_the_published_reading_fails(self):
        import tempfile
        import verify_projection
        from receipt_counts import BEGIN_MARKER, END_MARKER, render_table, verify_reading_counts

        tallies = PublishedCounts.tallies
        table = render_table(tallies).rstrip("\n")
        row = "| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |"
        text = "\n".join(["Prose.", BEGIN_MARKER, table, END_MARKER, "After.", ""])
        with tempfile.TemporaryDirectory() as name:
            path = Path(name) / "reading.md"
            path.write_bytes(text.replace(row, row + "\r").encode())  # only the Go row ends in CRLF
            read = verify_projection.load_reading(path)
            self.assertIn(row + "\r\n", read)
            with self.assertRaisesRegex(ValueError, "published syntax table"):
                verify_reading_counts(read, tallies)
            path.write_bytes(text.encode())
            verify_reading_counts(verify_projection.load_reading(path), tallies)  # the intact bytes pass
        for label, bad in {
            "changed digit": text.replace("1 / 1", "0 / 1", 1),
            "removed row": text.replace(row + "\n", "", 1),
            "appended row": text.replace(END_MARKER, row[1:] + "\n" + END_MARKER, 1),
        }.items():
            with self.subTest(label), self.assertRaisesRegex(ValueError, "published syntax table"):
                verify_reading_counts(bad, tallies)


class FrozenIdentity(unittest.TestCase):
    """F165 delta: the frozen grade key is the full case identity, dialect included."""

    base = {"origin": "o", "source_path": "p", "path": "x.yaml", "mutation": "original", "sha256": "aa"}

    def test_two_dialects_with_one_remaining_key_keep_their_own_grades(self):
        from types import SimpleNamespace
        from unittest.mock import patch
        from replay import freeze_dockerfile_grades, native_check

        frozen = [dict(self.base, dialect="kubernetes", door={"native": True}),
                  dict(self.base, dialect="kustomize", door={"native": False})]
        grades = freeze_dockerfile_grades(frozen)
        self.assertEqual(len(grades), 2)
        args = SimpleNamespace(frozen_dockerfile=grades, frozen_dialects={"kubernetes", "kustomize"})
        with patch("replay.invoke", side_effect=AssertionError("a native tool ran")):
            self.assertIs(native_check(dict(self.base, dialect="kubernetes"), Path("x.yaml"), args), True)
            self.assertIs(native_check(dict(self.base, dialect="kustomize"), Path("x.yaml"), args), False)

    def test_a_duplicate_full_identity_is_an_error(self):
        from replay import freeze_dockerfile_grades

        one = dict(self.base, dialect="kubernetes", door={"native": True})
        for other in (one, dict(one, door={"native": False})):
            with self.subTest(other=other), self.assertRaisesRegex(ValueError, "duplicate frozen grade"):
                freeze_dockerfile_grades([one, other])


class PinnedBinaries(unittest.TestCase):
    """F165 delta (I1): a graded dialect runs the binary given by flag, never one found on PATH."""

    def args(self, **given):
        from types import SimpleNamespace

        names = ("tofu actions compose kubectl helm kustomize python cfn_python java javaparser roslyn "
                 "js_node typescript dotnet").split()
        return SimpleNamespace(**{name: given.get(name) for name in names})

    def test_the_batch_commands_use_the_given_node_and_dotnet(self):
        from replay import batch_commands

        args = self.args(js_node="/pin/node", dotnet="/pin/dotnet", actions="/pin/actions",
                         typescript="/pin/ts", roslyn="/pin/Parse.dll")
        commands = batch_commands(args)
        self.assertEqual(commands["github-actions"][0], "/pin/node")
        self.assertEqual(commands["typescript"][0], "/pin/node")
        self.assertEqual(commands["csharp"][0], "/pin/dotnet")

    def test_a_decoy_node_on_path_is_never_used(self):
        import tempfile
        from unittest.mock import patch
        from replay import batch_commands, grade_batch

        with tempfile.TemporaryDirectory() as name:
            decoy = Path(name) / "node"
            decoy.write_text("#!/bin/sh\necho decoy >&2\nexit 7\n")
            decoy.chmod(0o755)
            real = Path(name) / "real"
            real.mkdir()
            pinned = real / "node"
            pinned.write_text("#!/bin/sh\necho '[true]'\n")
            pinned.chmod(0o755)
            args = self.args(js_node=str(pinned), actions="a", typescript="t")
            with patch.dict(os.environ, {"PATH": name}):
                commands = batch_commands(args)
                case = {"scratch_file": "f", "door": {}}
                grade_batch([case], commands["typescript"])
            self.assertIs(case["door"]["native"], True)  # the pinned binary answered, the decoy would exit 7

    def test_a_missing_tool_flag_for_a_graded_dialect_is_an_error(self):
        from replay import require_tools

        full = self.args(tofu="/t", actions="/a", compose="/c", kubectl="/k", helm="/h", kustomize="/ku",
                         python="/p", cfn_python="/cp", java="/j", javaparser="/jp", roslyn="/r",
                         js_node="/n", typescript="/ts", dotnet="/d")
        every = ["go", "java", "csharp", "python", "javascript", "typescript", "terraform", "docker-compose",
                 "kubernetes", "helm", "kustomize", "cloudformation", "github-actions", "c", "cpp", "rust"]
        require_tools(every, set(), full, check_files=False)
        for flag, dialect in (("js_node", "typescript"), ("js_node", "github-actions"), ("js_node", "javascript"),
                              ("dotnet", "csharp"), ("roslyn", "csharp"), ("actions", "github-actions"),
                              ("kubectl", "kubernetes")):
            args = self.args(**{k: v for k, v in vars(full).items() if k != flag})
            with self.subTest(flag=flag, dialect=dialect), self.assertRaisesRegex(ValueError, f"--{flag.replace('_', '-')}"):
                require_tools([dialect], set(), args, check_files=False)
        # A copied dialect needs no tool, and an absent dialect is not asked for one.
        require_tools(["csharp"], {"csharp"}, self.args(), check_files=False)
        require_tools(["go", "c"], set(), self.args(), check_files=False)

    def test_node_and_dotnet_must_be_paths_never_names_looked_up_on_path(self):
        from replay import require_tools

        full = self.args(actions="/a", typescript="/ts", roslyn="/r", js_node="node", dotnet="/d")
        with self.assertRaisesRegex(ValueError, "--js-node .* path"):
            require_tools(["typescript"], set(), full, check_files=False)

    def test_a_directory_is_not_an_executable_file(self):
        import tempfile
        from replay import require_tools

        with tempfile.TemporaryDirectory() as name:
            full = self.args(actions="/a", typescript="/ts", roslyn="/r", js_node="/bin/sh", dotnet=name)
            with self.assertRaisesRegex(ValueError, "--dotnet is not an executable file"):
                require_tools(["csharp"], set(), full)

    def test_main_refuses_a_graded_dialect_without_its_binary(self):
        import subprocess
        import sys
        import tempfile

        here = Path(__file__).with_name("replay.py")
        with tempfile.TemporaryDirectory() as name:
            run = subprocess.run(
                [sys.executable, str(here), "--repo", name, "--pins", name, "--scratch", name,
                 "--door", name, "--dialect", "csharp", "--roslyn", "/x/Parse.dll"],
                capture_output=True, text=True, cwd=name)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("--dotnet", run.stderr)


class WithheldWire(unittest.TestCase):
    """LX-53b N-D2: a withheld dialect's extract and rows carry the tree-sitter door's count and no position.

    The wire proof admits exactly that count and nothing else: everything else stays byte-identical."""

    @staticmethod
    def extract(results):
        import json

        files = [{"path": p, "error": "", "result": r} for p, r in results]
        return (json.dumps({"schema_version": 1, "files": files}, indent=2) + "\n").encode()

    @staticmethod
    def rows(results):
        import json

        lines = [{"row": "header", "rows_version": 2, "schema_version": 1}]
        for path, r in results:
            line = {"row": "file", "path": path, "error": "", "dialect": r["dialect"], "incomplete": r["incomplete"],
                    "has_result": True, "null_arrays": []}
            line.update({k: r[k] for k in ("syntax_error_count",) if k in r})
            lines.append(line)
            for i, site in enumerate(r.get("syntax_errors", [])):
                lines.append({"row": "syntax_error", "path": path, "i": i, **site})
            for i, symbol in enumerate(r["symbols"]):
                lines.append({"row": "symbol", "path": path, "i": i, **symbol})
        return b"".join(json.dumps(l, separators=(",", ":")).encode() + b"\n" for l in lines)

    @staticmethod
    def result(**extra):
        r = {"dialect": "typescript", "skipped": "", "symbols": [{"name": "<module>", "line": 1}],
             "incomplete": False, "notes": []}
        r.update(extra)
        return r

    def base(self):
        return [("bad.ts", self.result()), ("clean.ts", self.result())]

    def candidate(self, **flagged):
        return [("bad.ts", self.result(**({"syntax_error_count": 2} | flagged))), ("clean.ts", self.result())]

    counts = {"bad.ts": 2, "clean.ts": 0}

    def admit(self, before, after, counts=None):
        from verify_projection import withheld_wire

        for render, rows in ((self.extract, False), (self.rows, True)):
            withheld_wire(render(before), render(after), counts or self.counts, rows)

    def test_the_door_count_is_admitted_and_nothing_else(self):
        self.admit(self.base(), self.candidate())
        self.admit(self.base(), self.base(), {"bad.ts": 0, "clean.ts": 0})

    def test_a_planted_count_difference_fails(self):
        """Control 1: the admitted count is exact, the raw door's own."""
        for label, after, counts in (
            ("one more", self.candidate(syntax_error_count=3), None),
            ("one fewer", self.candidate(syntax_error_count=1), None),
            ("count dropped", self.base(), None),
            ("count on the wrong file", self.candidate(), {"bad.ts": 0, "clean.ts": 2}),
        ):
            for render, rows in ((self.extract, False), (self.rows, True)):
                from verify_projection import withheld_wire

                with self.subTest(label, rows=rows), self.assertRaisesRegex(ValueError, "withheld count differs"):
                    withheld_wire(render(self.base()), render(after), counts or self.counts, rows)

    def test_a_listed_position_fails(self):
        """Control 2: a withheld file lists no position."""
        from verify_projection import withheld_wire

        site = {"line": 1, "column": 0, "end_line": 1, "kind": "error"}
        after = self.candidate(syntax_errors=[site])
        for render, rows in ((self.extract, False), (self.rows, True)):
            with self.subTest(rows=rows), self.assertRaisesRegex(ValueError, "withheld file lists a position"):
                withheld_wire(render(self.base()), render(after), self.counts, rows)

    def test_a_printed_zero_count_fails(self):
        """Control 3: a withheld file with no unfit node prints no count."""
        from verify_projection import withheld_wire

        after = [self.candidate()[0], ("clean.ts", self.result(syntax_error_count=0))]
        for render, rows in ((self.extract, False), (self.rows, True)):
            with self.subTest(rows=rows), self.assertRaisesRegex(ValueError, "withheld file prints a zero count"):
                withheld_wire(render(self.base()), render(after), self.counts, rows)

    def test_any_other_change_fails(self):
        from verify_projection import withheld_wire

        moved = self.candidate()
        moved[0][1]["symbols"][0]["line"] = 2
        smuggled = self.candidate()
        smuggled[1][1]["symbols"][0]["syntax_error_count"] = 2
        for label, after in (("a moved symbol", moved), ("a count key elsewhere", smuggled),
                             ("an incomplete read", [("bad.ts", self.result(syntax_error_count=2, incomplete=True)),
                                                     self.candidate()[1]])):
            for render, rows in ((self.extract, False), (self.rows, True)):
                with self.subTest(label, rows=rows), self.assertRaisesRegex(ValueError, "wire projection changed"):
                    withheld_wire(render(self.base()), render(after), self.counts, rows)

    def test_check_output_is_byte_identical_to_base(self):
        """Control 4: check output for a withheld file does not change, and still withholds."""
        import json

        from verify_projection import withheld_check

        row = {"path": "bad.ts", "checked": False, "check_state": "ceiling", "reason": "grammar-false-alarms",
               "syntax_error_count": 0, "syntax_errors": []}
        same = json.dumps({"files": [row]}, indent=2).encode()
        withheld_check(same, same, ["bad.ts"])
        changed = json.dumps({"files": [row]}, indent=1).encode()
        with self.assertRaisesRegex(ValueError, "withheld check output changed"):
            withheld_check(same, changed, ["bad.ts"])
        counted = json.dumps({"files": [row | {"syntax_error_count": 2}]}, indent=2).encode()
        with self.assertRaisesRegex(ValueError, "withholding failed"):
            withheld_check(counted, counted, ["bad.ts"])


FAKE_CLI = '''
import json, sys
from pathlib import Path

config = json.loads(Path(__file__).with_suffix(".json").read_text())
verb, args = sys.argv[1], sys.argv[2:]
rows = "-rows" in args
paths = [a for a in args[2:] if a not in ("-rows", "-strict")]
if verb == "check":
    if not config["check"]:
        sys.stderr.write("unknown verb check\\n")
        sys.exit(2)
    files = [{"path": p, "checked": False, "check_state": "ceiling", "reason": "grammar-false-alarms",
              "syntax_error_count": 0, "syntax_errors": []} for p in paths]
    sys.stdout.write(json.dumps({"files": files}, indent=2) + "\\n")
    sys.exit(0)
counts = config["counts"]
if rows:
    out = [{"row": "header"}]
    for p in paths:
        line = {"row": "file", "path": p}
        if counts.get(p):
            line["syntax_error_count"] = counts[p]
        out += [line, {"row": "symbol", "path": p, "i": 0}]
    sys.stdout.write("".join(json.dumps(l, separators=(",", ":")) + "\\n" for l in out))
else:
    files = []
    for p in paths:
        result = {"dialect": config["dialect"], "notes": []}
        if counts.get(p):
            result["syntax_error_count"] = counts[p]
        files.append({"path": p, "error": "", "result": result})
    sys.stdout.write(json.dumps({"schema_version": 1, "files": files}, indent=2) + "\\n")
'''


class WithheldWireRun(unittest.TestCase):
    """verify_wire end to end on fake CLIs: the extract baseline needs no check verb, and only the
    tree-sitter door's withheld dialects admit a count."""

    def cli(self, root, name, dialect, counts, check):
        import json
        import stat
        import sys

        path = Path(root) / name
        path.write_text(f"#!{sys.executable}\n" + FAKE_CLI)
        path.chmod(path.stat().st_mode | stat.S_IXUSR)
        path.with_suffix(".json").write_text(json.dumps({"dialect": dialect, "counts": counts, "check": check}))
        return str(path)

    def run_wire(self, dialect, raw, printed, base_check=False, check_base=False):
        from verify_projection import verify_wire

        cases = [({"path": p, "origin": "o", "mutation": "original", "dialect": dialect,
                   "door": {"native": True, "observed": True, "count": n, "dialect": dialect}}, b"x\n", [])
                 for p, n in raw.items()]
        observations = [{"dialect": dialect, "count": n} for n in raw.values()]
        with tempfile.TemporaryDirectory() as root:
            base = self.cli(root, "base", dialect, {}, base_check)
            candidate = self.cli(root, "candidate", dialect, printed, True)
            return verify_wire(base, candidate, Path(root) / "tree", cases, observations, True,
                               base if check_base else None)

    def test_the_extract_baseline_needs_no_check_verb(self):
        report = self.run_wire("typescript", {"bad.ts": 2, "clean.ts": 0}, {"bad.ts": 2})
        self.assertEqual(report, {"withheld": 2, "withheld_flagged": 1})
        with self.assertRaisesRegex(ValueError, "unexpected check exit"):
            self.run_wire("typescript", {"bad.ts": 2}, {"bad.ts": 2}, check_base=True)
        self.run_wire("typescript", {"bad.ts": 2}, {"bad.ts": 2}, base_check=True, check_base=True)

    def test_a_dockerfile_door_count_is_admitted(self):
        self.run_wire("dockerfile", {"Dockerfile": 1}, {"Dockerfile": 1})

    def test_a_planted_count_on_a_document_or_native_ceiling_fails(self):
        """Control: a withheld dialect the tree-sitter door does not read keeps no count, whatever the raw door says."""
        for dialect, path in (("cmake", "CMakeLists.txt"), ("templ", "page.templ")):
            with self.subTest(dialect):
                self.run_wire(dialect, {path: 3}, {})
                with self.assertRaisesRegex(ValueError, "withheld count differs"):
                    self.run_wire(dialect, {path: 3}, {path: 3})
