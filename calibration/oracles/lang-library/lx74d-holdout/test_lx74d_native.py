"""LX-74d FIX 1 controls for the native witness: P1 preambles and D4 public names.

The native-side tests need the verified Node and the LX-74a oracle directory
with its CommonMark package: set LX74D_NODE and LX74D_ORACLE."""
import base64
import importlib.util
import json
import os
import subprocess
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
SPEC = importlib.util.spec_from_file_location("lx74d_count", HERE / "lx74d-count.py")
COUNT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(COUNT)
NODE, ORACLE = os.environ.get("LX74D_NODE"), os.environ.get("LX74D_ORACLE")


def native(source, path="sample.md"):
    request = json.dumps({"path": path, "source": base64.b64encode(source.encode()).decode()})
    out = subprocess.run([NODE, str(HERE / "lx74d-native.cjs"), ORACLE], input=(request + "\n").encode(),
                         stdout=subprocess.PIPE, check=True).stdout
    return json.loads(out)


@unittest.skipUnless(NODE and ORACLE, "set LX74D_NODE and LX74D_ORACLE")
class NativePreamble(unittest.TestCase):
    SECTIONS = "# A\n## Repeat\nold\n# B\n## Repeat\nsame\n"

    def assert_path_usable(self, source):
        side = native(source)
        self.assertTrue(side["usable"], side["withholds"])
        self.assertTrue(side["tiled"])
        self.assertTrue(side["pathUsable"])
        self.assertEqual([s["outline"] for s in side["sections"]],
                         [["A"], ["A", "Repeat"], ["B"], ["B", "Repeat"]])

    def test_prose_preamble_leaves_paths_usable(self):
        self.assert_path_usable("An introduction before any heading.\n\n" + self.SECTIONS)

    def test_front_matter_leaves_paths_usable(self):
        self.assert_path_usable("---\ntitle: Notes\n---\n" + self.SECTIONS)

    def test_no_preamble_is_unchanged(self):
        self.assert_path_usable(self.SECTIONS)


class PublicNames(unittest.TestCase):
    """The native witness compares against the names the reader reports."""

    def test_preserved_spellings_are_distinct_path_keys(self):
        for kept, other in (("ssh://git@example.test/r", "ssh://example.test/r"),
                            ("docker://alpine@sha256:0123abcd", "docker://sha256:0123abcd")):
            self.assertEqual(COUNT.scrubbed(kept), kept)
            self.assertNotEqual(COUNT.pathkey({"outline": [kept, "Notes"]}),
                                COUNT.pathkey({"outline": [other, "Notes"]}))

    def test_credentials_are_withheld_from_public_paths(self):
        row = {"name": "Notes", "outline": ["https://alice:s3cret@example.test/A", "Notes"]}
        self.assertEqual(COUNT.public_path(row), ["https://example.test/A", "Notes"])
        self.assertEqual(COUNT.public_name({"name": "https://alice:s3cret@example.test/A"}),
                         "https://example.test/A")


if __name__ == "__main__":
    unittest.main()
