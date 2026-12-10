import copy
import hashlib
import json
import os
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import campaign_a3 as a3
import native_new
import pin_new
from run_native import freeze_native


def subjects(names, count=75):
    reg = {"subjects": [{"subject": n, "provider": "provider", "tag": "v1", "pin": "1" * 40}
                        for n in names]}
    native = {}
    product = {"Subjects": []}
    for n in names:
        pairs = [{"File": f"consumer/f{i}.go", "Import": "example.test/provider/p",
                  "Directory": "provider/p", "Class": "qualified", "Names": ["X"]} for i in range(count)]
        truth = [{"File": p["File"], "Import": p["Import"], "Directory": p["Directory"],
                  "Variants": [{"Package": "consumer", "Names": ["X"]}]} for p in pairs]
        native[n] = {platform: {"Pairs": copy.deepcopy(truth)} for platform in a3.PLATFORMS}
        rows = [{"directory": "provider/p", "written_names": [{"name": "X", "consumer_files": count}],
                 "unknown_files": 0, "side_effect_imports": 0}]
        product["Subjects"].append({"Name": n, "Provider": "provider", "Pairs": pairs,
                                    "Published": rows, "Observed": rows, "Withheld": "", "Error": ""})
    return reg, native, product


class PublicA3Controls(unittest.TestCase):
    def test_two_short_partitions_make_one_pooled_pass(self):
        old, old_native, old_product = subjects(("one", "two"))
        new, new_native, new_product = subjects(("three", "four"))
        combined, cases, ledger = a3.combine_grades(old, old_native, new, new_native,
                                                      {"Subjects": old_product["Subjects"] + new_product["Subjects"]})
        self.assertEqual((combined["verdict"], combined["graded"], combined["different"]), ("PASS", 300, 0))
        self.assertEqual((cases, ledger), ([], []))

    def test_missing_extra_duplicate_product_subjects_fail(self):
        old, old_native, old_product = subjects(("one", "two"))
        new, new_native, new_product = subjects(("three", "four"))
        all_rows = old_product["Subjects"] + new_product["Subjects"]
        for bad in (all_rows[:-1], all_rows + [all_rows[-1]], all_rows[:3] + [all_rows[0]]):
            with self.assertRaisesRegex(ValueError, "every subject exactly once"):
                a3.combine_grades(old, old_native, new, new_native, {"Subjects": bad})

    def test_name_mismatch_is_pooled_miss_with_conserved_issue(self):
        old, old_native, old_product = subjects(("one", "two"))
        new, new_native, new_product = subjects(("three", "four"))
        rows = old_product["Subjects"] + new_product["Subjects"]
        rows[2]["Pairs"][0]["Names"] = ["Y"]
        rows[2]["Observed"][0]["written_names"] = [{"name": "Y", "consumer_files": 75}]
        rows[2]["Published"] = rows[2]["Observed"]
        agg, cases, ledger = a3.combine_grades(old, old_native, new, new_native, {"Subjects": rows})
        self.assertEqual((agg["verdict"], agg["different"]), ("MISS", 1))
        self.assertEqual(agg["issues"], {"different-name-set": 1, "package-aggregate-differs": 1})
        self.assertEqual(sum(r["count"] for r in ledger), 2)
        self.assertEqual(len(cases), 1)

    def test_cache_inside_any_checkout_or_symlink_fails(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            checkouts = [root / f"s{i}" for i in range(4)]
            for checkout in checkouts:
                checkout.mkdir()
            outside = root / "cache"
            outside.mkdir()
            values = {"GOMODCACHE": str(outside / "mod"), "GOCACHE": str(outside / "build"),
                      "GOPATH": str(outside / "path")}
            self.assertEqual(len(a3.cache_paths(values, checkouts)), 3)
            for key in values:
                bad = dict(values, **{key: str(checkouts[3] / "cache")})
                with self.assertRaisesRegex(ValueError, "under subject checkout"):
                    a3.cache_paths(bad, checkouts)
            link = root / "link"
            link.symlink_to(checkouts[0], target_is_directory=True)
            with self.assertRaisesRegex(ValueError, "under subject checkout"):
                a3.cache_paths(dict(values, GOCACHE=str(link / "build")), checkouts)

    def test_prior_manifest_mutation_fails_closed(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            paths = []
            for label, names in (("old", ("one", "two")), ("new", ("three", "four"))):
                directory = root / label
                directory.mkdir()
                reg = directory / "registration.json"
                reg.write_text(json.dumps({"subjects": [{"subject": n, "pin": "1" * 40,
                                                        "tag": "v1", "provider": "provider"} for n in names]}))
                stamp = directory / "stamp.json"
                stamp.write_text('{}')
                for name in names:
                    for platform in a3.PLATFORMS:
                        stem = f"{name}-{platform}"
                        (directory / f"{stem}.json").write_text('{"Pairs":[]}')
                        (directory / f"{stem}.exit.json").write_text('{"exit":0}')
                freeze_native(directory, reg, stamp)
                paths.append((directory, reg))
            old_dir, old_reg = paths[0]
            new_dir, new_reg = paths[1]
            (new_dir / "A3-NEW-NATIVE-PROVENANCE.json").write_text(json.dumps({
                "new_registration_sha256": a3.digest(new_reg),
                "new_native_manifest_sha256": a3.digest(new_dir / "native-manifest.json"),
                "cache_proof_sha256": "a" * 64,
                "oracle_binary_sha256": a3.OLD_ORACLE_BINARY_SHA,
                "oracle_build_stamp_sha256": json.loads((old_dir / "native-manifest.json").read_text())[
                    "oracle_build_stamp_sha256"],
                "prior_native_manifest_sha256": a3.digest(old_dir / "native-manifest.json"),
                "registration_commits_sha256": "f" * 64}))
            with (patch.object(a3, "OLD_PINS", dict.fromkeys(("one", "two"), "1" * 40)),
                  patch.object(a3, "NEW_PINS", dict.fromkeys(("three", "four"), "1" * 40)),
                  patch.object(a3, "TAGS", dict.fromkeys(("one", "two", "three", "four"), "v1")),
                  patch.object(a3, "OLD_REG_SHA", a3.digest(old_reg)),
                  patch.object(a3, "OLD_MANIFEST_SHA", a3.digest(old_dir / "native-manifest.json"))):
                chain, _, _ = a3.native_chain(old_reg, old_dir, new_reg, new_dir)
                self.assertEqual(chain["pooled_native_gradeable_pairs"], 0)
                arm = old_dir / "one-darwin-arm64.json"
                arm.write_text('{"Pairs":[1]}')
                with self.assertRaisesRegex(ValueError, "native receipt differs"):
                    a3.native_chain(old_reg, old_dir, new_reg, new_dir)

    def test_cache_proof_requires_exact_population(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            roots = [root / f"s{i}" for i in range(4)]
            for p in roots:
                p.mkdir()
            cache = root / "cache"
            values = {"GOMODCACHE": str(cache / "mod"), "GOCACHE": str(cache / "build"),
                      "GOPATH": str(cache / "path")}
            proof = {"subject_roots": [str(p) for p in roots],
                     "toolchains": {str(p): {"go_binary_sha256": "a" * 64,
                                            "arms": {arm: {"go_env": values,
                                                           "resolved": a3.cache_paths(values, roots)}
                                                     for arm in a3.PLATFORMS}} for p in roots}}
            file = root / "proof.json"
            file.write_text(json.dumps(proof))
            self.assertEqual(a3.check_cache_proof(file, roots), a3.digest(file))
            proof["toolchains"].pop(str(roots[0]))
            file.write_text(json.dumps(proof))
            with self.assertRaisesRegex(ValueError, "population differs"):
                a3.check_cache_proof(file, roots)

    def test_effective_go_env_uses_each_checkout_and_native_overrides(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            roots = {}
            rows = []
            for i in range(4):
                checkout = root / f"s{i}"
                checkout.mkdir()
                goroot = root / f"tool{i}"
                (goroot / "bin").mkdir(parents=True)
                (goroot / "bin/go").write_bytes(b"synthetic-go")
                name = f"s{i}"
                roots[name] = {"root": str(checkout), "goroot": str(goroot)}
                rows.append({"subject": name})
            values = {"GOMODCACHE": str(root / "cache/mod"), "GOCACHE": str(root / "cache/build"),
                      "GOPATH": str(root / "cache/path")}
            calls = []
            def fake_go(argv, *, env, cwd):
                calls.append((argv, env, cwd))
                return json.dumps(values).encode()
            with patch.object(a3.subprocess, "check_output", side_effect=fake_go):
                proof = a3.actual_cache_proof(roots, rows)
            self.assertEqual(len(calls), 20)
            for i, (_, env, cwd) in enumerate(calls):
                self.assertEqual(cwd, str(root / f"s{i // 5}"))
                self.assertEqual((env["GOENV"], env["GOTOOLCHAIN"], env["GOWORK"],
                                  env["GOPROXY"], env["GOSUMDB"]), ("off", "local", "off", "off", "off"))
                goos, goarch = a3.PLATFORMS[i % 5].split("-")
                self.assertEqual((env["GOOS"], env["GOARCH"], env["CGO_ENABLED"], env["GOFLAGS"]),
                                 (goos, goarch, "0", "-mod=readonly -p=2"))
            self.assertEqual(len(proof["toolchains"]), 4)

    def test_fallback_only_for_registered_pin_or_provider_failure(self):
        repos = {"syft": Path("syft"), "kwok": Path("kwok"), "ko": Path("ko")}
        valid = lambda name: ({"subject": name, "provider": "provider", "pin": (a3.NEW_PINS | a3.FALLBACK)[name],
                               "tag": a3.TAGS[name]}, "")
        with patch.object(pin_new, "choose", side_effect=[(None, "no-provider"), valid("ko"), valid("kwok")]):
            selected = pin_new.select(repos)
        self.assertEqual(selected["fallback"], {"replaced": "syft", "reason": "no-provider"})
        with patch.object(pin_new, "choose", side_effect=[(None, "other-error")]):
            with self.assertRaisesRegex(ValueError, "registered failure"):
                pin_new.select(repos)
        with patch.object(pin_new, "choose", side_effect=ValueError("registered tag peels to a different commit")):
            with self.assertRaisesRegex(ValueError, "different commit"):
                pin_new.select(repos)
        with tempfile.TemporaryDirectory() as td:
            reg = Path(td) / "reg.json"
            reg.write_text(json.dumps(selected))
            self.assertEqual(len(a3.checked_registration(reg, a3.NEW_PINS, allow_fallback=True)["subjects"]), 2)
            selected["fallback"]["reason"] = "other-error"
            reg.write_text(json.dumps(selected))
            with self.assertRaisesRegex(ValueError, "registered failure cause"):
                a3.checked_registration(reg, a3.NEW_PINS, allow_fallback=True)

    def test_exclusive_marker_precedes_single_product_process(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            plan = root / "A3-PLAN.json"
            binary = root / "synthetic-binary"
            binary.write_bytes(b"synthetic")
            frozen_plan = {"product_binary_sha256": a3.digest(binary)}
            plan.write_text(json.dumps(frozen_plan))
            receipt = root / "A3-PRODUCT.json"
            job = {"Subjects": [{"Name": n, "Root": str(root), "Provider": "provider"}
                                for n in ("one", "two", "three", "four")],
                   "Receipt": str(receipt)}
            calls = []
            def fake_run(argv, **kwargs):
                self.assertTrue((root / "A3-ONE-SHOT.json").exists())
                calls.append(argv)
                receipt.write_text('{"Subjects":[]}')
                return SimpleNamespace(returncode=0)
            with (patch("run_native.check_go_lane"),
                  patch.object(a3.subprocess, "run", side_effect=fake_run)):
                self.assertEqual(a3.invoke_one_product(root, plan, binary, job, root)["exit"], 0)
                with self.assertRaises(FileExistsError):
                    a3.invoke_one_product(root, plan, binary, job, root)
            self.assertEqual(len(calls), 1)
            a3.check_product_custody(root, frozen_plan)
            marker_path = root / "A3-ONE-SHOT.json"
            marker = json.loads(marker_path.read_text())
            marker["binary_sha256"] = "0" * 64
            marker_path.write_text(json.dumps(marker))
            exit_path = root / "A3-PRODUCT-EXIT.json"
            exit_data = json.loads(exit_path.read_text())
            exit_data["marker_sha256"] = a3.digest(marker_path)
            exit_path.write_text(json.dumps(exit_data))
            with self.assertRaisesRegex(ValueError, "one-shot marker"):
                a3.check_product_custody(root, frozen_plan)
            marker["binary_sha256"] = a3.digest(binary)
            marker_path.write_text(json.dumps(marker))
            with self.assertRaisesRegex(ValueError, "one-shot marker"):
                a3.check_product_custody(root, frozen_plan)

    def test_new_native_arms_reuse_sealed_f111_oracle(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            binary = root / "oracle"
            binary.write_bytes(b"synthetic-oracle")
            stamp = {"candidate": a3.OLD_CANDIDATE, "binary_sha256": a3.digest(binary),
                     "race": True, "f111_serial_overlay": True, "buildvcs": False, "gowork": "off"}
            file = root / "stamp.json"
            file.write_text(json.dumps(stamp))
            manifest = {"oracle_build_stamp_sha256": a3.digest(file)}
            with patch.object(native_new, "OLD_ORACLE_BINARY_SHA", a3.digest(binary)):
                native_new.check_oracle_build(file, binary, manifest)
                stamp["f111_serial_overlay"] = False
                file.write_text(json.dumps(stamp))
                with self.assertRaisesRegex(ValueError, "historical F111"):
                    native_new.check_oracle_build(file, binary, manifest)


if __name__ == "__main__":
    unittest.main()
