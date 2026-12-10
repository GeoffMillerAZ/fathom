"""Native expectation fixtures for Q1 to Q10, from the note's build fixtures.

Needs the digest-bound runtime: LX74H_RUNTIME names a directory holding
cue-v0.16.1 and native-lsp (runtime-artifacts.sha256 in lx74b-holdout).
Skipped without it.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

import count
import rules

RUNTIME = os.environ.get("LX74H_RUNTIME")


def receipts(sources):
    """Run the pinned language server over each source, keyed as count.py keys them."""
    runtime = Path(RUNTIME).resolve()
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp) / "root"
        requests = []
        for path, raw in sources:
            digest = hashlib.sha256(raw).hexdigest()
            key = digest + "/" + path.rsplit("/", 1)[-1]
            rel = f"{digest}/{path.rsplit('/', 1)[-1]}"
            (root / digest).mkdir(parents=True, exist_ok=True)
            (root / rel).write_bytes(raw)
            requests.append(json.dumps({"id": key, "path": rel}))
        env = {**os.environ, "CUE_REGISTRY": "none", "CUE_CACHE_DIR": str(Path(tmp) / "cache")}
        got = subprocess.run([str(runtime / "native-lsp"), "-cue", str(runtime / "cue-v0.16.1"),
                              "-root", str(root)], input="\n".join(requests) + "\n", text=True,
                             capture_output=True, env=env, check=True, timeout=120)
    return {row["id"]: row for row in map(json.loads, got.stdout.splitlines())}


def delta(before, after, path="p/x.cue", w1=False):
    raws = (before.encode(), after.encode())
    natives = count.Natives(receipts([(path, r) for r in raws if r]), str(Path(RUNTIME).resolve() / "cue-v0.16.1"))
    b, a = (natives.side(path, r) for r in raws)
    return b, a, rules.compare(b, a, w1=w1)


def entries(result):
    return sorted((k, n) for k, n, _ in result["entries"])


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class Expectation(unittest.TestCase):
    def test_leaf_under_two_ancestors(self):
        _, _, r = delta("package p\na: b: c: 1\n", "package p\na: b: c: 2\n")
        self.assertEqual(entries(r), [("changed", "a"), ("changed", "a.b"), ("changed", "a.b.c")])
        self.assertEqual(rules.innermost(r["entries"]), ["a.b.c"])

    def test_chain_wrapped_in_braces(self):
        _, _, r = delta("package p\na: b: 1\n", "package p\na: {b: 1}\n")
        self.assertEqual(entries(r), [("changed", "a")])
        self.assertEqual(r["equal"], ["a.b"])

    def test_ancestor_changed_outside_descendants(self):
        _, _, r = delta("package p\na: {b: 1}\n", "package p\na: {b: 2} & #X\n")
        self.assertEqual(entries(r), [("changed", "a"), ("changed", "a.b")])

    def test_added_field_and_struct(self):
        _, _, r = delta("package p\na: {b: 1}\n", "package p\na: {b: 1, c: 2}\n")
        self.assertEqual(entries(r), [("added", "a.c"), ("changed", "a")])
        _, _, r = delta("package p\nx: 1\n", "package p\nx: 1\na: {b: 1, c: 2}\n")
        self.assertEqual(entries(r), [("added", "a"), ("added", "a.b"), ("added", "a.c")])

    def test_marker_quote_alias(self):
        _, _, r = delta("package p\na: b: 1\n", "package p\na: b?: 1\n")
        self.assertEqual(sorted(r["entries"]), [("changed", "a", "body"), ("changed", "a.b", "signature")])
        _, _, r = delta("package p\na: 1\n", "package p\n\"a\": 1\n")
        self.assertEqual(r["entries"], [("changed", "a", "signature")])
        _, _, r = delta("package p\na: 1\n", "package p\nX=a: 1\n")
        self.assertEqual(r["entries"], [("changed", "a", "signature")])

    def test_reopened_chain_and_repeated_definition(self):
        _, _, r = delta("package p\na: b: 1\na: c: 2\n", "package p\na: b: 1\na: c: 3\n")
        self.assertEqual(entries(r), [])
        self.assertIn("a", r["repeat_names"])
        self.assertEqual(sorted(n for n, _, _ in r["refused"]), ["a.b", "a.c"])
        _, _, w = delta("package p\na: b: 1\na: c: 2\n", "package p\na: b: 1\na: c: 3\n", w1=True)
        self.assertEqual(entries(w), [("changed", "a.c")])
        _, _, r = delta("package p\n#D: {x: 1}\n#D: {y: 2}\n", "package p\n#D: {x: 1}\n#D: {y: 3}\n")
        self.assertIn("#D", r["repeat_names"])

    def test_quoted_dot_userinfo_and_hash(self):
        _, _, r = delta("package p\n\"a.b\": 1\n", "package p\na: b: 1\n")
        self.assertEqual(entries(r), [("added", "a")])
        _, _, r = delta("package p\n\"a.b\": c: 1\n", "package p\na: b: c: 2\n")
        self.assertEqual(entries(r), [("added", "a")])
        _, _, r = delta("package p\n[string]: x: y: 1\n", "package p\n[string]: x: y: 2\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\ndb: 1\n", "package p\n\"admin:pw@db\": 1\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\n#a: 1\n", "package p\n\"#a\": 1\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\ndb: 1\n", "package p\ndb=\"admin:pw@db\": 1\n")
        self.assertEqual(entries(r), [])

    def test_file_level(self):
        _, _, r = delta("package p\nx: 1\n", "package p, if false { x: 1 }\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\nx: 1\n", "package p\nif true { x: 1 }\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\nx: 1\n", "@if(x)\npackage p\nx: 1\n")
        self.assertEqual(entries(r), [])
        _, _, r = delta("package p\nimport \"strings\"\nx: 1\n", "package p\nimport (\n\tS \"strings\"\n)\n// c\nx: 2\n")
        self.assertEqual(entries(r), [("changed", "x")])

    def test_ellipsis_and_list_moves(self):
        # The pinned CUE v0.16.1 formatter refuses a struct-level `...T`, so
        # D6's first construct leaves the side unusable instead.
        _, _, r = delta("package p\na: {b: int}\n", "package p\na: {...{b: int}}\n")
        self.assertEqual(r.get("unusable"), ["incomplete"])
        b, a, r = delta("package p\na: {b: int}\n", "package p\na: {b: int}\n[{c: int}]: _\n")
        self.assertEqual(entries(r), [])
        self.assertEqual(len(a.k14), 1)
        b, a, r = delta("package p\na: {b: 1}\n", "package p\na: [{b: 1}]\n")
        self.assertEqual(entries(r), [("changed", "a")])
        self.assertEqual(r["equal"], ["a.b"])
        _, _, r = delta("package p\na: {b: 1}\na: {c: 2}\n", "package p\na: [{b: 1}]\na: {c: 2}\n")
        self.assertEqual(entries(r), [])

    def test_import_package_comment_format(self):
        _, _, r = delta("package p\nimport \"list\"\nlist: 1\n", "package p\nimport \"list\"\nlist: 2\n")
        self.assertIn("list", r["repeat_names"])
        _, _, r = delta("package p\nx: 1\n", "package q\nx: 1\n")
        self.assertTrue(r.get("owner"))
        _, _, r = delta("package p\nx: 1 // a\n", "package p\nx: 1 // b\n")
        self.assertEqual((entries(r), r["equal"]), ([], ["x"]))
        _, _, r = delta("package p\na: {b: 1, c: 2}\n", "package p\na: {\n\tb: 1\n\tc: 2\n}\n")
        self.assertEqual(entries(r), [])

    def test_side_states(self):
        b, a, r = delta("package p\nx: 1\n", "@experiment(aliasv2)\npackage p\nx: 1\n")
        self.assertEqual(r.get("unusable"), ["experiment"])
        _, _, r = delta("", "package p\nx: 1\n")
        self.assertEqual(entries(r), [("added", "x")])
        _, _, r = delta("package p\nx: 1\n", "")
        self.assertEqual(entries(r), [("removed", "x")])


if __name__ == "__main__":
    unittest.main()
