"""Offline counterexamples for the native lockfile comparison. Run with python3 -I."""
from pathlib import Path
import runpy
import unittest

grade = runpy.run_path(str(Path(__file__).with_name("grade.py")))
registry = "https://registry.example/a/-/a-1.0.0.tgz"
git = "git+https://example.invalid/repo"


def npm(path, version, source, signed):
    return [path + "node_modules/a", "a", version, source, signed]


class EntryChanges(unittest.TestCase):
    def test_changed_install_path_version_and_unrelated_unsigned_copy(self):
        other = npm("nested/", "2", git, False)
        want = grade["difference"]("npm", [npm("", "1", registry, True), other],
                                   [npm("", "3", git, False), other])
        self.assertEqual(want["reclassed"], [("a", "3", "registry", "git")])
        self.assertEqual(want["unsigned"], [("a", "3", 1)])
        # An unsigned copy already on side two does not prove a loss.
        self.assertEqual(grade["difference"]("npm", [other], [other])["unsigned"], [])

    def test_two_copies_one_transition_but_two_integrity_losses(self):
        old = [npm(p, "1", registry, True) for p in ("x/", "y/")]
        new = [npm(p, "1", git, False) for p in ("x/", "y/")]
        want = grade["difference"]("npm", old, new)
        self.assertEqual(want["reclassed"], [("a", "1", "registry", "git")])
        self.assertEqual(want["unsigned"], [("a", "1", 2)])

    def test_move_preserves_like_copies(self):
        old = [npm("x/", "1", registry, True), npm("y/", "1", git, False)]
        new = [npm("z/", "1", registry, True), npm("", "1", git, False)]
        want = grade["difference"]("npm", old, new)
        self.assertEqual((want["moved"], want["reclassed"], want["unsigned"]), (2, [], []))

    def test_cargo_revision_change_is_not_an_equal_commit(self):
        a = ["", "a", "1", git + "#abc", None]
        b = ["", "a", "1", git + "#def", None]
        c = ["", "a", "2", git + "#ghi", None]
        diff = grade["difference"]
        self.assertEqual(diff("cargo", [a], [b])["commits"], [("a", "1", 1)])
        self.assertEqual(diff("cargo", [a], [c])["commits"], [])
        self.assertEqual(diff("cargo", [a, b], [b, a])["commits"], [])
        self.assertEqual(diff("cargo", [a, b], [b])["commits"], [])

    def test_cargo_changed_version(self):
        want = grade["difference"]("cargo", [["", "a", "1", git, None]],
                                   [["", "a", "2", "registry+https://registry.example", None]])
        self.assertEqual(want["reclassed"], [("a", "2", "git", "registry")])
        self.assertEqual(want["unsigned"], [])


class CorpusFloors(unittest.TestCase):
    def setUp(self):
        # Forty pinned commits per project. All have five changed packages.
        self.ledger = [[project["name"], f"{index:012x}", 2, 2, 1, 0, 1]
                       for project in grade["PINS"]["projects"] for index in range(grade["PINS"]["commits"])]
        cargo = next(p["name"] for p in grade["PINS"]["projects"] if p["ecosystem"] == "cargo")
        self.cargo = [row for row in self.ledger if row[0] == cargo]

    def test_requires_graded_commits_and_changes(self):
        check = grade["corpus_shortfalls"]
        self.assertFalse(check(self.ledger))
        for row in self.cargo[:21]:
            row[-1] = 0
        self.assertTrue(check(self.ledger))  # Only 99 graded Cargo commits.
        self.cargo[20][-1] = 1
        self.assertFalse(check(self.ledger))  # Exactly 100. All three projects contribute.

    def test_missing_project_or_duplicate_commit_is_not_a_population(self):
        check = grade["corpus_shortfalls"]
        self.assertTrue(check(self.ledger[40:]))
        self.ledger[0] = self.ledger[1]
        self.assertTrue(check(self.ledger))

    def test_changes_in_ungraded_commits_do_not_count(self):
        for row in self.ledger:
            row[2:5] = [1, 0, 0]
        self.cargo[0][2], self.cargo[0][-1] = 500, 0
        self.assertIn("cargo", grade["corpus_shortfalls"](self.ledger))


if __name__ == "__main__":
    unittest.main()
