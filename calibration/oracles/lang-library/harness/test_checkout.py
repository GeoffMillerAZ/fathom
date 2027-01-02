import tempfile
import unittest
from pathlib import Path

from checkout import checkout, git


class CheckoutTest(unittest.TestCase):
    def setUp(self):
        storage = tempfile.TemporaryDirectory()
        self.addCleanup(storage.cleanup)
        self.base = Path(storage.name).resolve()
        self.src = self.base / "producer"
        self.src.mkdir()
        git(self.src, "init", "-q", "--template=")
        (self.src / "src").mkdir()
        (self.src / "src/a").write_text("one")
        (self.src / "alias").symlink_to("src/a")
        (self.src / ".gitignore").write_text("local-only\n")
        self.rev = self.commit()
        self.dirty = self.src / "local-only"
        self.dirty.write_text("private")
        (self.src / "src/a").write_text("changed in primary")
        (self.src / "untracked").write_text("untracked")

    def commit(self):
        git(self.src, "add", "-A")
        git(
            self.src,
            "-c",
            "user.name=Fixture",
            "-c",
            "user.email=fixture@example.invalid",
            "commit",
            "-qm",
            "fixture",
        )
        return git(self.src, "rev-parse", "HEAD").decode().strip()

    def test_two_checkouts_same_commit_separate_index_no_remote_or_dirty_files(self):
        with (
            checkout(self.src, self.rev, base=self.base) as a,
            checkout(self.src, self.rev, base=self.base) as b,
        ):
            for tree in (a, b):
                tree.check()
                self.assertEqual((tree.path / "alias").read_text(), "one")
                self.assertFalse((tree.path / "untracked").exists())
                self.assertFalse((tree.path / "local-only").exists())
                self.assertFalse((tree.path / ".git/objects/info/alternates").exists())
                self.assertEqual(git(tree.path, "remote"), b"")
            (a.path / "src/a").write_text("new")
            self.assertEqual((b.path / "src/a").read_text(), "one")
            with self.assertRaises(ValueError):
                a.check()
            b.check()
            (b.path / "local-only").touch()
            with self.assertRaises(ValueError):
                b.check()
        self.assertFalse(a.path.exists())
        self.assertFalse(b.path.exists())
        self.assertEqual((self.src / "src/a").read_text(), "changed in primary")

    def test_foreign_link_and_nested_scratch_refused(self):
        with self.assertRaises(ValueError), checkout(self.src, self.rev, base=self.src):
            self.fail("nested checkout")
        (self.src / "other").symlink_to("../producer/local-only")
        rev = self.commit()
        with self.assertRaises(ValueError), checkout(self.src, rev, base=self.base):
            self.fail("escaping symlink")

    def test_ignored_mutation_and_index_concealment(self):
        with checkout(self.src, self.rev, base=self.base) as tree:
            git(tree.path, "update-index", "--assume-unchanged", "src/a")
            (tree.path / "src/a").write_text("no longer trustworthy")
            with self.assertRaises(ValueError):
                tree.check()
