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

    def test_cargo_changed_version(self):
        want = grade["difference"]("cargo", [["", "a", "1", git, None]],
                                   [["", "a", "2", "registry+https://registry.example", None]])
        self.assertEqual(want["reclassed"], [("a", "2", "git", "registry")])
        self.assertEqual(want["unsigned"], [])


if __name__ == "__main__":
    unittest.main()
