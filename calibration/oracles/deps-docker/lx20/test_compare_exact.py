import os
import re
from pathlib import Path
import subprocess
import tempfile
import unittest
from collections import Counter, defaultdict
from dataclasses import replace
from hashlib import sha1, sha256

from tag_sites import check as check_tag_sites
from compare_exact import Row, grade, native_rows, read_product, product_rows


class TagSiteTests(unittest.TestCase):
    def test_tags_match_authored_positions_and_preserve_the_rest(self):
        source = b"FROM alpine:3 AS build\nFROM scratch\n"
        ref = {"edge": "call", "from": "build", "to": "alpine", "line": 0, "to_key": ""}

        def file(*refs):
            return {"error": "", "result": {"dialect": "dockerfile", "skipped": "",
                                              "references": list(refs)}}

        before = file(ref)
        tag = {**ref, "line": 1}
        counts = check_tag_sites(source, before, file(tag))
        self.assertEqual(counts, Counter(files=1, read=1, located=1, untagged_scratch=1))
        for changed in (file(), file({**tag, "line": 2}), file({**tag, "to_key": "build"})):
            with self.assertRaises(ValueError):
                check_tag_sites(source, before, changed)
        with self.assertRaises(ValueError):
            check_tag_sites(source.replace(b"scratch", b"busybox"), before, file(tag))
        with self.assertRaises(ValueError):
            check_tag_sites(source, file(ref, ref), file(tag, tag))


class ExactGradingTests(unittest.TestCase):
    def test_same_family_count_cannot_hide_identity_value_or_line_change(self):
        native = Counter({Row("fact", "0", "image.tag", "stable", 3): 1})
        reference = next(iter(native))
        for update in ({"stage": "1"}, {"value": "edge"}, {"line": 4}):
            with self.subTest(update=update):
                totals = Counter()
                self.assertFalse(grade(native, Counter({replace(reference, **update): 1}),
                                       totals, defaultdict(Counter)))
                self.assertEqual(totals, {"matched": 0, "missing": 1, "extra": 1})
        self.assertTrue(grade(native, native, Counter(), defaultdict(Counter)))

    def test_product_stage_links_use_resolved_symbol_identity(self):
        result = {
            "dialect": "dockerfile", "skipped": "",
            "facts": [
                {"entity": "file.start", "key": "docker.stage.index", "value": "0", "line": 1},
                {"entity": "file.finish", "key": "docker.stage.index", "value": "1", "line": 2},
            ],
            "references": [
                {"from": "file.finish", "to": "start", "to_key": "file.start", "edge": "docker.copy_from", "line": 3, "raw": "", "strategy": ""},
                {"from": "file.finish", "to": "start", "to_key": "", "edge": "docker.copy_from", "line": 4, "raw": "", "strategy": ""},
            ],
            "unresolved": [],
        }
        observed = product_rows(result)
        self.assertIn(Row("reference", "1", "docker.copy_from", "0", 3, public_to="start"), observed)
        self.assertIn(Row("reference", "1", "docker.copy_from", "", 4, public_to="start"), observed)


    def test_pinned_blob_mutation_fails(self):
        from compare_exact import verify_blob

        pinned = b"FROM scratch\n"
        oid = sha1(b"blob " + str(len(pinned)).encode() + b"\0" + pinned).hexdigest()
        with tempfile.TemporaryDirectory() as scratch:
            path = Path(scratch) / "Dockerfile"
            path.write_bytes(pinned)
            verify_blob(path, oid)
            path.write_bytes(b"FROM scratch AS changed\n")
            with self.assertRaisesRegex(RuntimeError, "pinned Git blob"):
                verify_blob(path, oid)

    def test_replaced_commit_cannot_change_pinned_tree(self):
        from compare_exact import selection

        with tempfile.TemporaryDirectory() as scratch:
            root = Path(scratch).resolve()
            path = root / "Dockerfile"
            git = ["git", "-C", root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.org"]
            subprocess.check_call([*git, "init", "-q"])

            def commit(data):
                path.write_bytes(data)
                subprocess.check_call([*git, "add", path.name])
                tree = subprocess.check_output([*git, "write-tree"], text=True).strip()
                commit = subprocess.check_output(
                    [*git, "commit-tree", tree, "-m", "test: select fixture bytes"], text=True,
                ).strip()
                subprocess.check_call([*git, "update-ref", "HEAD", commit])
                return commit

            original = b"FROM scratch\n"
            changed = b"FROM scratch AS changed\n"
            pinned = commit(original)
            replacement = commit(changed)
            subprocess.check_call([*git, "switch", "-q", "--detach", pinned])
            pin = {
                "commit": pinned,
                "files": 1,
                "selection_sha256": sha256(b"Dockerfile\0").hexdigest(),
            }
            selector = re.compile("Dockerfile")
            self.assertEqual(selection(root, pin, selector), {path.name: original})

            subprocess.check_call([*git, "replace", pinned, replacement])
            path.write_bytes(changed)
            with self.assertRaisesRegex(RuntimeError, "pinned Git blob"):
                selection(root, pin, selector)

    def test_new_rejection_cannot_change_frozen_population(self):
        from compare_exact import verify_disposition

        fixtures = {sha256(b"rejected/Dockerfile").hexdigest(): "native-instruction"}
        verify_disposition("rejected/Dockerfile", "native-instruction", fixtures)
        verify_disposition("routed/Dockerfile", "comparable", fixtures)
        with self.assertRaisesRegex(RuntimeError, "fixed disposition"):
            verify_disposition("routed/Dockerfile", "native-instruction", fixtures)
        with self.assertRaisesRegex(RuntimeError, "fixed disposition"):
            verify_disposition("rejected/Dockerfile", "comparable", fixtures)

    def test_public_reference_and_unknown_spellings_are_graded(self):
        from copy import deepcopy

        result = {
            "dialect": "dockerfile", "skipped": "",
            "facts": [
                {"entity": "file.seed", "key": "docker.stage.index", "value": "0", "line": 1},
                {"entity": "file.final", "key": "docker.stage.index", "value": "1", "line": 2},
            ],
            "references": [
                {"from": "file.final", "to": "seed", "to_key": "file.seed",
                 "edge": "docker.copy_from", "line": 3, "raw": "", "strategy": ""},
            ],
            "unresolved": [
                {"from": "file.final", "edge": "docker.mount_from", "line": 4,
                 "raw": "", "reason": "stage-image-or-context"},
            ],
        }
        reference = product_rows(result)
        for key in ("to", "raw", "strategy"):
            with self.subTest(field=key):
                changed = deepcopy(result)
                changed["references"][0][key] = "changed"
                self.assertFalse(grade(reference, product_rows(changed), Counter(), defaultdict(Counter)))
        changed = deepcopy(result)
        changed["unresolved"][0]["raw"] = "changed"
        self.assertFalse(grade(reference, product_rows(changed), Counter(), defaultdict(Counter)))


    @unittest.skipUnless(os.getenv("DOCKER_NATIVE_EXACT") and os.getenv("DOCKER_LANG_BIN"),
                         "set absolute paths to pinned native and fathom-lang binaries")
    def test_independent_native_fixture_and_mutations(self):
        fixture = Path(__file__).resolve().parents[4] / "pkg/lang/testdata/lx20/Dockerfile"
        oracle = Path(os.environ["DOCKER_NATIVE_EXACT"]).resolve(strict=True)
        lang = Path(os.environ["DOCKER_LANG_BIN"]).resolve(strict=True)
        truth = native_rows(oracle, fixture)
        self.assertIsNotNone(truth)
        product = read_product(fixture.parent, [fixture.name], lang)[fixture.name]
        self.assertTrue(grade(truth, product, Counter(), defaultdict(Counter)))
        baseline = subprocess.check_output([oracle, "-exact", fixture])
        consumed = next(row for row in product if row.key == "image.tag" and row.value == "stable")
        product.subtract({consumed: 1})
        product.update({replace(consumed, line=consumed.line + 1): 1})
        self.assertFalse(grade(truth, product, Counter(), defaultdict(Counter)))
        self.assertEqual(baseline, subprocess.check_output([oracle, "-exact", fixture]))
        with tempfile.TemporaryDirectory() as scratch:
            copy = Path(scratch) / fixture.name
            copy.write_bytes(fixture.read_bytes().replace(b"base:stable", b"base:changed", 1))
            self.assertNotEqual(baseline, subprocess.check_output([oracle, "-exact", copy]))
            self.assertIn(replace(consumed, value="changed"), native_rows(oracle, copy))


if __name__ == "__main__":
    unittest.main()
