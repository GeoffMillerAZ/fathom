import json
import unittest

from native_preflight import preflight
from prepare import document, snapshot
from skip_gate import predicted_skip


class NativeSkipTests(unittest.TestCase):
    def test_gate(self):
        for raw, expected in (
            (b"", None),
            ("é".encode() * 250, None),
            ("é".encode() * 251, "generated"),
            (b"x" * 499 + b"\n", None),
            (b"x" * 500 + b"\n", "generated"),
            (b"x\n" * 32768 + b"x" * 65536, None),
            (b"x" * 65536 + b"\n" + b"x\n" * 32768, "generated"),
            (b"# Code generated product DO NOT EDIT.\n", "generated"),
            (b"\n" * 7 + b"# @generated\n", "generated"),
            (b'print("# @generated")\n', None),
            (b"\n" * 2048 + b"# @generated\n", None),
            (b"x" * 7999 + b"\0", "binary"),
            (b"x\n" * 4000 + b"\0", None),
            (b"x\n" * 1048577, "oversize"),
        ):
            with self.subTest(length=len(raw), expected=expected):
                self.assertEqual(predicted_skip(raw), expected)

    def test_skipped_pair_leaves_every_offered_population(self):
        skip = snapshot(b"# @generated\ndef excluded():\n    pass\n", None)
        empty = ({"skip":None,"refused":False,"unusable":False,"fields":[]}, [])
        row = document("fixture","c","x.py",skip,empty)
        result = preflight([json.dumps(row)])
        self.assertEqual(row["entries"], [])
        self.assertEqual(result["counts"], {"skip:before:generated":1,"skip:revisions":1})


if __name__ == "__main__":
    unittest.main()
