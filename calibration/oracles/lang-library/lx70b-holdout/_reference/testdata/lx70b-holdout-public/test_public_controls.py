import copy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from grade import PLATFORMS, grade
from pin_provider import choose, selected_provider
from run_native import freeze_native, verify_native


def fixture():
    registration = {"subjects": [
        {"subject": "alpha", "provider": "provider"},
        {"subject": "beta", "provider": "provider"},
    ]}
    native = {}
    product = {"Subjects": []}
    for name in ("alpha", "beta"):
        pairs = [
            {"File": f"consumer/f{i}.go", "Import": "example.test/provider/p",
             "Directory": "provider/p", "Class": "qualified", "Names": ["X"]}
            for i in range(150)
        ]
        truth = [{"File": p["File"], "Import": p["Import"], "Directory": p["Directory"],
                  "Variants": [{"Package": "consumer", "Names": ["X"]}]} for p in pairs]
        native[name] = {platform: {"Pairs": copy.deepcopy(truth)} for platform in PLATFORMS}
        rows = [{"directory": "provider/p", "written_names": [{"name": "X", "consumer_files": 150}],
                 "unknown_files": 0, "side_effect_imports": 0}]
        product["Subjects"].append({"Name": name, "Provider": "provider", "Pairs": pairs,
                                    "Published": copy.deepcopy(rows), "Observed": rows,
                                    "Withheld": "", "Error": ""})
    return registration, native, product


class PublicControls(unittest.TestCase):
    def test_provider_rule(self):
        entries = [("100644", "a/x.go"), ("100644", "b/x.go")]
        self.assertEqual(selected_provider(entries), "a")  # lexical tie
        entries += [("100644", "b/sub/y.go"), ("100644", "a/testdata/z.go"),
                    ("100644", "a/_hidden/q.go"), ("100644", "a/vendor/v.go"),
                    ("120000", "a/link/r.go")]
        self.assertEqual(selected_provider(entries), "b")
        self.assertIsNone(selected_provider([( "100644", "go.mod"), ("100644", "readme.md")]))
        self.assertIsNone(selected_provider([("100644", "nested/go.mod"), ("100644", "nested/p/a.go")]))

    def test_changed_tag_is_not_a_fallback_condition(self):
        with patch("pin_provider.git", side_effect=[b"commit\n", b"0" * 40 + b"\n"]):
            with self.assertRaisesRegex(ValueError, "different commit"):
                choose(Path("unused"), "alpha", "v1", "1" * 40)

    def test_positive(self):
        aggregate, cases = grade(*fixture())
        self.assertEqual(aggregate["verdict"], "PASS")
        self.assertEqual((aggregate["graded"], aggregate["different"]), (300, 0))
        self.assertEqual(cases, [])

    def test_refused_pair_never_counts_as_agreement(self):
        reg, native, product = fixture()
        product["Subjects"][0]["Pairs"][0].update(Class="dot-import", Names=None)
        product["Subjects"][0]["Observed"][0]["written_names"][0]["consumer_files"] = 149
        product["Subjects"][0]["Observed"][0]["unknown_files"] = 1
        product["Subjects"][0]["Published"] = product["Subjects"][0]["Observed"]
        aggregate, _ = grade(reg, native, product)
        self.assertEqual((aggregate["verdict"], aggregate["graded"]), ("INCONCLUSIVE", 299))
        self.assertEqual(aggregate["subjects"]["alpha"]["refused"], {"dot-import": 1})

    def test_unresolved_raw_pair_stays_in_denominator(self):
        reg, native, product = fixture()
        product["Subjects"][0]["Pairs"].append({"File": "consumer/unresolved.go",
            "Import": "example.test/provider/p", "Directory": "provider/p",
            "Class": "reader-unresolved", "Names": None, "Observed": False})
        aggregate, _ = grade(reg, native, product)
        self.assertEqual(aggregate["verdict"], "PASS")
        self.assertEqual(aggregate["raw_importing_pairs"], 301)
        self.assertEqual(aggregate["admitted"], 300)

    def test_blank_import_is_an_empty_name_set(self):
        reg, native, product = fixture()
        p = product["Subjects"][0]["Pairs"][0]
        p.update(Class="side-effect", Names=[], Blank=1)
        native["alpha"] = {arm: copy.deepcopy(receipt) for arm, receipt in native["alpha"].items()}
        for receipt in native["alpha"].values():
            receipt["Pairs"][0]["Variants"][0]["Names"] = []
        row = product["Subjects"][0]["Observed"][0]
        row["written_names"][0]["consumer_files"] = 149
        row["side_effect_imports"] = 1
        product["Subjects"][0]["Published"] = product["Subjects"][0]["Observed"]
        aggregate, _ = grade(reg, native, product)
        self.assertEqual(aggregate["verdict"], "PASS")

    def test_changed_name_is_miss(self):
        reg, native, product = fixture()
        product["Subjects"][0]["Pairs"][0]["Names"] = ["Y"]
        row = product["Subjects"][0]["Observed"][0]["written_names"]
        row[0]["consumer_files"] = 149
        row.append({"name": "Y", "consumer_files": 1})
        product["Subjects"][0]["Published"] = product["Subjects"][0]["Observed"]
        aggregate, cases = grade(reg, native, product)
        self.assertEqual((aggregate["verdict"], aggregate["different"]), ("MISS", 1))
        self.assertEqual(len(cases), 1)

    def test_missing_truth_is_not_agreement(self):
        reg, native, product = fixture()
        native["alpha"] = {}
        aggregate, _ = grade(reg, native, product)
        self.assertEqual(aggregate["subjects"]["alpha"]["graded"], 0)
        self.assertEqual(aggregate["verdict"], "INVALID")

    def test_withheld_names_cannot_be_published(self):
        reg, native, product = fixture()
        product["Subjects"][0]["Withheld"] = "unproven"
        aggregate, _ = grade(reg, native, product)
        self.assertEqual(aggregate["issues"]["withheld-published-names"], 1)
        product["Subjects"][0]["Published"] = []
        aggregate, _ = grade(reg, native, product)
        self.assertEqual(aggregate["verdict"], "PASS")
        self.assertEqual(aggregate["subjects"]["alpha"]["public_graded"], 0)

    def test_omitted_public_row_is_invalid(self):
        reg, native, product = fixture()
        product["Subjects"][0]["Published"] = []
        aggregate, cases = grade(reg, native, product)
        self.assertEqual(aggregate["verdict"], "INVALID")
        self.assertEqual(aggregate["issues"]["published-observer-differs"], 1)
        self.assertEqual(len(cases), 1)

    def test_one_byte_native_mutation_rejected(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            registration = root / "registration.json"
            stamp = root / "oracle-stamp.json"
            registration.write_text(json.dumps({"subjects": [
                {"subject": "alpha"}, {"subject": "beta"}]}))
            stamp.write_text('{"race":true}\n')
            for name in ("alpha", "beta"):
                for platform in PLATFORMS:
                    stem = f"{name}-{platform}"
                    (root / f"{stem}.json").write_text('{"Pairs":[]}\n')
                    (root / f"{stem}.exit.json").write_text('{"exit":0}\n')
            freeze_native(root, registration, stamp)
            self.assertEqual(len(verify_native(root, registration)), 64)
            receipt = root / "alpha-darwin-arm64.json"
            content = bytearray(receipt.read_bytes())
            content[1] = ord('!')
            receipt.write_bytes(content)
            with self.assertRaisesRegex(ValueError, "native receipt differs"):
                verify_native(root, registration)


if __name__ == "__main__":
    unittest.main()
