"""Focused native instrument controls, with no reader or private subjects."""
from collections import Counter
import contextlib
import io
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from controls import SEED, varied
from holdout import Input, add_bar, aggregate, check_mutations, compare_b2, get_population, native, original_population, preflight_for_emit
from pairs import send
import random


VALID = b"def keep(x):\n    return (x,  1)\n"


class InstrumentTests(unittest.TestCase):
    def test_zero_length_tracked_source_is_admitted_and_has_a_census_event(self):
        with tempfile.TemporaryDirectory() as scratch:
            root = Path(scratch).resolve()
            repo = root / "subject"
            repo.mkdir()

            def git(*args, data=None):
                return subprocess.check_output(
                    ["git", "-C", repo, "-c", "user.name=Fixture",
                     "-c", "user.email=fixture@example.invalid", *args], input=data
                )

            git("init", "-q")
            (repo / "empty.py").write_bytes(b"")
            git("add", "empty.py")
            git("commit", "-q", "-m", "synthetic zero-length source")
            commit = git("rev-parse", "HEAD").decode().strip()
            manifest = root / "pins.json"
            manifest.write_text(json.dumps({"subjects": [{"root": "subject", "commit": commit}]}))

            _, population, slots = get_population(manifest)
            admissions, counts, refused = original_population(population)
            self.assertEqual(slots, [{"slot": 1, "files": 1}])
            self.assertEqual(len(population), 1)
            item = population[0]
            self.assertIn(item, admissions)
            self.assertEqual(counts[1]["admitted_files"], 1)
            self.assertEqual(sum(admissions[item].values()), 0)
            self.assertEqual(refused, {})

            source, candidates, reason = native(item.bytes())
            self.assertIsNone(reason)
            self.assertEqual(candidates, ())
            with contextlib.redirect_stdout(io.StringIO()) as stdout:
                send("B2", item.path, source, source, [])
            event = json.loads(stdout.getvalue())
            self.assertEqual(event["path"], "empty.py")
            self.assertEqual(event["before"], "")
            self.assertEqual(event["after"], "")
            self.assertEqual(event["comparisons"], [])

    def test_original_refusals_are_classified(self):
        _, _, reason = native(b"def bad(:\n")
        self.assertEqual(reason, "syntax")
        _, _, reason = native(b"\xef\xbb\xbf" + VALID)
        self.assertEqual(reason, "native-source")
        _, candidates, reason = native(VALID)
        self.assertIsNone(reason)
        self.assertEqual(len(candidates), 1)

    def test_refused_formatter_input_does_not_stop_next_input(self):
        source, _, reason = native(VALID)
        self.assertIsNone(reason)
        first, second = (Input(1, Path("."), f"{name}.py".encode(), "") for name in ("first", "second"))
        bar = add_bar({}, "B2")
        refused = subprocess.CompletedProcess([], 2, b"", b"mock file refusal")
        okay = subprocess.CompletedProcess([], 0, VALID, b"")
        with patch("holdout.subprocess.run", side_effect=(refused, okay)):
            with contextlib.redirect_stdout(io.StringIO()) as stdout:
                compare_b2(first, source, bar, False, "ruff")
                compare_b2(second, source, bar, False, "ruff")
        self.assertEqual(stdout.getvalue(), "")
        self.assertEqual(bar["excluded_inputs"], {"ruff-refused": 1})
        self.assertEqual(bar["paired_files"], {second})
        eligible, report, _ = aggregate({"B2": bar}, {i: Counter(function=1) for i in (first, second)}, {})
        self.assertEqual(eligible, 2)
        self.assertEqual(report["B2"]["eligible_in_known_excluded_files"], 1)
        self.assertEqual(report["B2"]["known_excluded_eligible_share"], 0.5)
        self.assertFalse(report["B2"]["meets_pooled_floor"])

    def test_b6_continuation_uses_authored_depth(self):
        source, candidates, reason = native(VALID)
        self.assertIsNone(reason)
        mutated = varied("B6", source, candidates[0], random.Random(SEED))
        self.assertIn(b" # ordinary control comment\n" + b" " * 8, mutated)
        _, restored, reason = native(mutated)
        self.assertIsNone(reason)
        self.assertEqual(candidates[0].regions, restored[0].regions)


    def test_mutation_refusal_discards_earlier_cases_in_that_file(self):
        first = Input(1, Path("."), b"first.py", "first")
        sibling = Input(1, Path("."), b"sibling.py", "sibling")
        mixed = VALID + b"class Other:\n    pass\n"
        source_for = {first: mixed, sibling: VALID}
        state = Counter()

        def change(_bar, source, _decl, _rng):
            if source.src == mixed:
                state["mixed"] += 1
                if state["mixed"] == 2:
                    return b"def bad(:\n"
            return source.src

        with patch.object(Input, "bytes", lambda obj: source_for[obj]):
            with patch("holdout.varied", side_effect=change):
                with patch("holdout.send") as send:
                    bars = {}
                    check_mutations([first, sibling], {first: {}, sibling: {}}, bars, "B3", True)
        self.assertEqual(state["mixed"], 2)
        self.assertEqual(bars["B3"]["excluded_files"], {first})
        self.assertEqual(bars["B3"]["bars"]["attainment"], {"function": 1})
        self.assertEqual([call.args[1] for call in send.call_args_list], ["sibling.py"])

    def test_campaign_exclusion_is_the_union_with_unknown_bounds(self):
        files = [Input(1, Path("."), f"{i}.py".encode(), str(i)) for i in range(100)]
        outside = Input(1, Path("."), b"refused.py", "refused")
        admissions = {item: Counter(function=1) for item in files}
        bars = {}
        add_bar(bars, "B2")["excluded_files"].add(files[0])
        add_bar(bars, "B3")["excluded_files"].add(files[1])
        add_bar(bars, "B5")["excluded_files"].add(files[0])
        add_bar(bars, "B6")
        add_bar(bars, "B8")
        _, _, campaign = aggregate(bars, admissions, {})
        self.assertTrue(campaign["two_percent_rule_proven"])
        self.assertEqual(campaign["known_excluded_eligible"], 2)
        _, _, campaign = aggregate(bars, admissions, {outside: ("syntax", 1)})
        self.assertFalse(campaign["two_percent_rule_proven"])
        self.assertEqual(campaign["unknown_excluded_eligible_upper_bound"], 1)
        bars["B6"]["excluded_files"].add(files[2])
        _, _, campaign = aggregate(bars, admissions, {})
        self.assertFalse(campaign["two_percent_rule_proven"])
        self.assertEqual(campaign["known_excluded_eligible"], 3)

    def test_emission_requires_matching_preflight_with_proven_exclusion_bound(self):
        receipt = {
            "mode": "native-only-dry",
            "manifest_sha256": "manifest",
            "tools_sha256": {"python": "python"},
            "instrument_sha256": "instrument",
            "bars": {bar: {} for bar in ("B2", "B3", "B5", "B6", "B8")},
            "campaign": {"upper_bound_numerator": 2, "upper_bound_denominator": 100,
                         "two_percent_rule_proven": True},
        }
        with tempfile.TemporaryDirectory() as scratch:
            path = Path(scratch) / "dry.json"
            path.write_text(json.dumps(receipt))
            with self.assertRaisesRegex(ValueError, "does not match"):
                preflight_for_emit(path, "different", {"python": "python"}, "instrument")
            self.assertEqual(preflight_for_emit(path, "manifest", {"python": "python"}, "instrument"), receipt)
            receipt["campaign"]["upper_bound_numerator"] = 3
            path.write_text(json.dumps(receipt))
            with self.assertRaisesRegex(ValueError, "two-percent exclusion rule is unproved"):
                preflight_for_emit(path, "manifest", {"python": "python"}, "instrument")

    def test_invalid_filename_is_counted_and_healthy_sibling_runs(self):
        with tempfile.TemporaryDirectory() as scratch:
            root = Path(scratch).resolve()
            repo = root / "subject"
            repo.mkdir()
            def git(*args, data=None):
                return subprocess.check_output(
                    ["git", "-C", repo, "-c", "user.name=Fixture",
                     "-c", "user.email=fixture@example.invalid", *args], input=data
                )
            git("init", "-q")
            (repo / "healthy.py").write_bytes(VALID)
            git("add", "healthy.py")
            oid = git("hash-object", "-w", "--stdin", data=VALID).strip()
            git("update-index", "-z", "--index-info", data=b"100644 " + oid + b"\tbad_\xff.py\0")
            pin = git("commit-tree", git("write-tree").strip(), "-m", "synthetic")
            git("update-ref", "HEAD", pin.strip())
            manifest = root / "pins.json"
            manifest.write_text(f'{{"subjects":[{{"root":"subject","commit":"{pin.decode().strip()}"}}]}}')
            _, population, slots = get_population(manifest)
            admissions, counts, original_refusals = original_population(population)
            self.assertEqual(slots, [{"slot": 1, "files": 2}])
            self.assertEqual(counts[1]["refused:filename-encoding"], 1)
            self.assertEqual(len(original_refusals), 1)
            self.assertEqual([i.path for i in admissions], ["healthy.py"])


if __name__ == "__main__":
    unittest.main()
