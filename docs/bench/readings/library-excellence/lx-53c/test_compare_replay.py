import unittest

from compare_replay import candidate_expectation, membership_pair


class CompareReplayTests(unittest.TestCase):
    def test_wrong_keyword_receipt_is_rejected_against_source(self):
        source = b"declare let Ambient: number;"
        offset = source.index(b"Ambient")
        keyword_start = source.index(b"let")
        candidate = {
            "name": "Ambient",
            "start_byte": offset,
            "keyword": "const",
            "keyword_start_byte": keyword_start,
            "keyword_end_byte": keyword_start + len("const"),
        }
        with self.assertRaisesRegex(ValueError, "native keyword does not match source bytes"):
            candidate_expectation(
                candidate, source, {"const": "JSConst", "let": "JSConst", "var": "JSConst"}
            )

        candidate["keyword"] = "let"
        candidate["keyword_end_byte"] = keyword_start + len("let")
        keyword, kind, line = candidate_expectation(
            candidate, source, {"const": "JSConst", "let": "JSConst", "var": "JSConst"}
        )
        self.assertEqual((keyword, kind, line), ("let", "JSConst", 1))

    def test_missing_native_keyword_is_rejected(self):
        source = b"declare const Ambient: string;"
        offset = source.index(b"Ambient")
        candidate = {"name": "Ambient", "start_byte": offset}
        with self.assertRaises(KeyError):
            candidate_expectation(candidate, source, {"const": "JSConst"})

    def test_duplicate_cannot_replace_omitted_frozen_membership(self):
        frozen = {("pool", "a.ts"): "sha-a", ("pool", "b.ts"): "sha-b"}
        bad = [
            {"pool": "pool", "path": "a.ts", "source_sha256": "sha-a"},
            {"pool": "pool", "path": "a.ts", "source_sha256": "sha-a"},
        ]
        with self.assertRaises(ValueError):
            membership_pair(bad, bad, frozen)

    def test_valid_membership_set_is_bound_to_frozen_hashes(self):
        frozen = {("pool", "a.ts"): "sha-a", ("pool", "b.ts"): "sha-b"}
        rows = [
            {"pool": "pool", "path": "a.ts", "source_sha256": "sha-a"},
            {"pool": "pool", "path": "b.ts", "source_sha256": "sha-b"},
        ]
        before, after = membership_pair(rows, rows, frozen)
        self.assertEqual(set(before), set(frozen))
        self.assertEqual(set(after), set(frozen))


if __name__ == "__main__":
    unittest.main()
