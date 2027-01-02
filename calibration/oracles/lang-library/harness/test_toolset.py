"""Exercise tool identity without invoking an arbitrary candidate."""

import os
import tempfile
import unittest
from pathlib import Path

from toolset import pin


class ToolsetTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.a, self.b = self.root / "a", self.root / "b"
        self.a.write_bytes(b"grader1")
        self.b.write_bytes(b"kit1")
        self.a.chmod(0o700)
        self.b.chmod(0o700)
        self.home = self.root / "queue"
        self.home.mkdir(mode=0o700)

    def test_resumed_tools_must_match_the_coordinator(self):
        pair = pin(self.home, self.a, self.b)
        self.assertEqual(pair, pin(self.home, self.a, self.b))
        self.assertNotEqual(pair.bench, self.a)
        self.assertNotEqual(pair.kit, self.b)
        self.a.write_bytes(b"grader2")
        self.assertEqual(pair.bench.read_bytes(), b"grader1")
        with self.assertRaises(ValueError):
            pin(self.home, self.a, self.b)
        self.a.write_bytes(b"grader1")
        self.b.write_bytes(b"kit2")
        with self.assertRaises(ValueError):
            pin(self.home, self.a, self.b)

    def test_exchange_during_a_batch(self):
        pair = pin(self.home, self.a, self.b)
        pair.check()
        original = pair.kit.stat()
        fake = self.root / "fake"
        fake.write_bytes(b"kit2")
        fake.chmod(0o500)
        os.utime(fake, ns=(original.st_atime_ns, original.st_mtime_ns))
        fake.replace(pair.kit)
        with self.assertRaises(ValueError):
            pair.check()
        with self.assertRaises(ValueError):
            pin(self.home, self.a, self.b)

    def test_symlink_and_mixed_queue(self):
        other = self.root / "link"
        other.symlink_to(self.b)
        with self.assertRaises(ValueError):
            pin(self.home, self.a, other)
        with self.assertRaises(ValueError):
            pin(self.home, self.a, self.a)

    def test_invalid_first_tool_can_be_corrected(self):
        def validation(bench, kit):
            self.assertNotEqual(bench, self.a)
            if bench.read_bytes() != b"grader2":
                raise ValueError("wrong revision")

        with self.assertRaisesRegex(ValueError, "wrong revision"):
            pin(self.home, self.a, self.b, validate=validation)
        self.assertFalse((self.home / "tools").exists())
        self.a.write_bytes(b"grader2")
        pin(self.home, self.a, self.b, validate=validation).check()

    def test_publication_is_complete_or_absent(self):
        from unittest.mock import patch

        from grade import publish

        path = self.home / "reports.jsonl"
        content = b'{"id":1}\n{"id":2}\n'
        with patch("grade.os.link", side_effect=OSError("interrupted")):
            with self.assertRaises(OSError):
                publish(path, content)
        self.assertFalse(path.exists())
        publish(path, content)
        publish(path, content)
        self.assertEqual(path.read_bytes(), content)
        with self.assertRaises(ValueError):
            publish(path, b'{"id":2}\n')
