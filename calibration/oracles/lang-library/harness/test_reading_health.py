import unittest

from reading_health import inspect_reading


def measure(files, errors):
    return {"files": files, "tenancy": {"files_with_error": errors}}


def case():
    return {
        "dialect": "x",
        "tenancy": {"files_with_error": 3},
        "subjects": [measure(20, 2), measure(40, 1)],
    }


class ReadingTests(unittest.TestCase):
    def test_boundary_is_pooled_and_does_not_hide_subjects(self):
        row = case()
        out = inspect_reading(row)
        self.assertEqual(out["pooled"], "within")
        self.assertEqual(out["above_subjects"], [0])
        self.assertEqual(out["files"], 60)
        for den, expected in ((39, "above"), (41, "within")):
            row["subjects"][1]["files"] = den
            self.assertEqual(inspect_reading(row)["pooled"], expected)

    def test_omission_is_distinct_from_zero(self):
        row = case()
        row["subjects"] = [measure(20, None)]
        row["tenancy"] = {}
        self.assertEqual(inspect_reading(row)["pooled"], "unknown")
        row["subjects"] = [measure(20, 0)]
        row["tenancy"]["files_with_error"] = 0
        self.assertEqual(inspect_reading(row)["pooled"], "within")
        row["subjects"] = []
        with self.assertRaises(ValueError):
            inspect_reading(row)

    def test_bad_or_inconsistent_counts_cannot_score(self):
        for key, value in (
            ("files", True),
            ("files", 1),
            ("files", -1),
            ("files", 0),
            ("files_with_error", False),
            ("files_with_error", 1),
            ("files_with_error", 2.0),
            ("files_with_error", None),
        ):
            row = case()
            dest = row["subjects"][0]
            if key == "files":
                dest[key] = value
            else:
                dest["tenancy"][key] = value
            with self.assertRaises(ValueError):
                inspect_reading(row)
        for value in (None, False, 3.0, 4):
            row = case()
            row["tenancy"]["files_with_error"] = value
            with self.assertRaises(ValueError):
                inspect_reading(row)


class BindingTests(unittest.TestCase):
    def test_reading_path_grade_and_dialect(self):
        from pathlib import Path
        from tempfile import TemporaryDirectory
        from reading_health import summarize
        from snapshot import canonical, digest

        with TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            data = canonical(case())
            name = "reading.json"
            (root / name).write_bytes(data)
            pins = {name: digest(data)}
            row = {"key": "level/x/L1", "state": "proven", "evidence": {"reading": name}}
            rows = [dict(row, key="level/x/L2"), row, dict(row, key="level/x/L3", state="unknown")]
            original = summarize(root, rows, [], pins)
            self.assertEqual(original["x"]["levels"], ["L1", "L2"])
            self.assertIsNone(original["x"]["engine"])
            for changed in (
                rows + [row],
                rows + [dict(row, key="level/x/L4", evidence={"reading": "different"})],
                [dict(row, key="level/y/L1")],
                [dict(row, evidence={"reading": "../" + name})],
            ):
                with self.assertRaises(ValueError):
                    summarize(root, changed, [], pins)
            (root / name).write_bytes(data + b" ")
            with self.assertRaisesRegex(ValueError, "reading changed"):
                summarize(root, rows, [], pins)
