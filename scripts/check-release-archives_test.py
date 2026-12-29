"""Synthetic fixtures for the metadata-only LIB-1 checker."""

import copy
import gzip
import hashlib
import io
import json
from pathlib import Path
import runpy
import struct
import subprocess
import sys
import tarfile
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
CHECKER = ROOT / "scripts/check-release-archives.py"
FIXTURE = ROOT / "docs/contracts/release-archives.json"
COMMIT = "1" * 40
TREE = "2" * 40
GO_MODULE = "github.com/geoffmilleraz/fathom"
PIN = "3" * 40
SOURCE_SHA256 = "4" * 64
NOTICE_NAME = "THIRD-PARTY-NOTICES.txt"
NOTICE = b"SIMULATED GENERATED NOTICE\nPin: " + PIN.encode() + b"\nLicense text\nApache attribution\n"
LICENSE = b"Project license fixture\n"
BINARIES = ("fathom", "fathom-lang")
CHECKS = (
    "archive-checksum", "archive-layout", "project-license", "notice-bytes",
    "fathom-format", "fathom-build-info", "fathom-lang-format", "fathom-lang-build-info",
)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def length_prefixed(data):
    size = len(data)
    prefix = bytearray()
    while size >= 128:
        prefix.append((size & 127) | 128)
        size >>= 7
    prefix.append(size)
    return bytes(prefix) + data


def build_info(target, name, commit, dirty, version, module_path):
    os_name, arch = target
    module = (
        f"path\t{module_path}/cmd/{name}\n"
        f"mod\t{module_path}\t{version}\t\n"
        f"build\tGOOS={os_name}\nbuild\tGOARCH={arch}\n"
        f"build\tvcs=git\nbuild\tvcs.revision={commit}\n"
        f"build\tvcs.modified={str(dirty).lower()}\n"
    ).encode()
    framed = (
        bytes.fromhex("3077af0c9274080241e1c107e6d618e6")
        + module
        + bytes.fromhex("f932433186182072008242104116d8f2")
    )
    return b"\xff Go buildinf:\x08\x02" + bytes(16) + length_prefixed(b"go1.27.3") + length_prefixed(framed)


def make_binary(target, name, commit=COMMIT, dirty=False, version="(devel)", module_path=GO_MODULE,
                macho_platform="modern"):
    os_name, arch = target
    data = build_info(target, name, commit, dirty, version, module_path)
    if os_name == "linux":
        machine = {"amd64": 62, "arm64": 183}[arch]
        names = b"\x00.go.buildinfo\x00.shstrtab\x00"
        ident = b"\x7fELF\x02\x01\x01" + bytes(9)
        header = struct.pack(
            "<16sHHIQQQIHHHHHH", ident, 2, machine, 1, 0, 0, 64, 0, 64, 0, 0, 64, 3, 2,
        )
        data_offset = 64 + 3 * 64
        section = struct.pack("<IIQQQQIIQQ", 1, 1, 3, 0x1000, data_offset, len(data), 0, 0, 16, 0)
        strings = struct.pack(
            "<IIQQQQIIQQ", 15, 3, 0, 0, data_offset + len(data), len(names), 0, 0, 1, 0,
        )
        return header + bytes(64) + section + strings + data + names
    cpu, subtype = {"amd64": (0x01000007, 3), "arm64": (0x0100000C, 0)}[arch]
    platform = {
        "modern": struct.pack("<6I", 0x32, 24, 1, 0, 0, 0),
        "legacy": struct.pack("<4I", 0x24, 16, 0, 0),
        "absent": b"",
    }[macho_platform]
    commands_size = len(platform) + 152
    header = struct.pack("<8I", 0xFEEDFACF, cpu, subtype, 2, 1 + bool(platform), commands_size, 0, 0)
    data_offset = (len(header) + commands_size + 15) & ~15
    segment = struct.pack(
        "<II16sQQQQiiII", 0x19, 152, b"__DATA", 0x1000, len(data), data_offset, len(data), 3, 3, 1, 0,
    )
    section = struct.pack(
        "<16s16sQQ8I", b"__go_buildinfo", b"__DATA", 0x1000, len(data), data_offset, 4, 0, 0, 0, 0, 0, 0,
    )
    return header + platform + segment + section + bytes(data_offset - len(header) - commands_size) + data


def member(name, data=b"", *, kind=tarfile.REGTYPE, mode=0o644, link="", pax=None):
    info = tarfile.TarInfo(name)
    info.type = kind
    info.mode = mode
    info.linkname = link
    info.size = len(data)
    info.pax_headers = pax or {}
    return info, data


def archive_members(target, notice=NOTICE, license_bytes=LICENSE, **binary_settings):
    return [
        *(member(name, make_binary(target, name, **binary_settings), mode=0o755) for name in BINARIES),
        member("LICENSE.md", license_bytes),
        member("README.md", b"Readme fixture\n"),
        member(NOTICE_NAME, notice),
    ]


def write_archive(path, entries, archive_format=tarfile.USTAR_FORMAT):
    with tarfile.open(path, "w:gz", format=archive_format) as archive:
        for info, data in entries:
            archive.addfile(info, io.BytesIO(data))


class TestReleaseArchiveContract(unittest.TestCase):
    def setUp(self):
        scratch = ROOT / "workspace/tmp"
        scratch.mkdir(parents=True, exist_ok=True)
        directory = tempfile.TemporaryDirectory(prefix="archive-metadata-", dir=scratch)
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.manifest = json.loads(FIXTURE.read_text())
        self.manifest.update(commit=COMMIT, tree=TREE, notice_sha256=digest(NOTICE))
        self.notice = self.root / NOTICE_NAME
        self.notice.write_bytes(NOTICE)
        self.license = self.root / "LICENSE.md"
        self.license.write_bytes(LICENSE)
        self.lock = self.root / "lock.json"
        self.lock.write_text(json.dumps({"grammars": [{"blob": "synthetic", "commit": PIN, "tarball_sha256": SOURCE_SHA256}]}))
        self.provenance = {
            "schema": "fathom.notice-provenance/v1",
            "commit": COMMIT, "tree": TREE, "generator_commit": COMMIT,
            "generator_sha256": "5" * 64, "lock_sha256": digest(self.lock.read_bytes()),
            "source_archives": [{
                "grammar": "synthetic", "pin": PIN,
                "tarball_sha256": SOURCE_SHA256, "actual_sha256": SOURCE_SHA256,
            }],
            "notice_sha256": digest(NOTICE),
        }
        for entry in self.manifest["archives"]:
            target = (entry["os"], entry["arch"])
            entry["path"] = str(self.root / ("-".join(target) + ".tar.gz"))
            self.replace_archive(archive_members(target), entry=entry)
        self.target = ("darwin", "arm64")

    def replace_archive(self, entries, *, entry=None, archive_format=tarfile.USTAR_FORMAT):
        if entry is None:
            entry = self.manifest["archives"][0]
        path = Path(entry["path"])
        write_archive(path, entries, archive_format)
        entry["sha256"] = digest(path.read_bytes())

    def invoke(self, expected_exit):
        manifest = self.root / "manifest.json"
        provenance = self.root / "provenance.json"
        result = self.root / "result.json"
        result.unlink(missing_ok=True)
        manifest.write_text(json.dumps(self.manifest))
        provenance.write_text(json.dumps(self.provenance))
        proc = subprocess.run(
            [sys.executable, str(CHECKER), "--manifest", str(manifest), "--out", str(result),
             "--notice", str(self.notice), "--notice-provenance", str(provenance),
             "--lock", str(self.lock), "--license", str(self.license)],
            capture_output=True, text=True, cwd=ROOT, check=False,
        )
        self.assertEqual(proc.returncode, expected_exit, proc.stderr)
        self.assertEqual(proc.stdout, "")
        self.assertEqual(proc.stderr, "")
        payload = json.loads(result.read_text())
        self.assertEqual(payload["schema"], "fathom.release-validation/v1")
        self.assertEqual(set(payload), {"schema", "version", "commit", "tree", "checks"})
        self.assertNotIn(str(self.root), result.read_text())
        return payload

    def failure(self, check, reason, *, refusal=False):
        payload = self.invoke(2 if refusal else 1)
        expected_sha256 = "" if refusal else self.manifest["archives"][0]["sha256"]
        self.assertEqual(
            [row for row in payload["checks"] if not row["passed"]],
            [{"archive_sha256": expected_sha256, "check": check, "passed": False, "reason": reason}],
        )
        return payload

    def test_four_targets_both_binaries(self):
        payload = self.invoke(0)
        self.assertEqual(payload["commit"], COMMIT)
        self.assertEqual(payload["tree"], TREE)
        self.assertEqual(payload["version"], self.manifest["version"])
        self.assertEqual(
            payload["checks"],
            [
                {"archive_sha256": entry["sha256"], "check": check, "passed": True, "reason": ""}
                for entry in self.manifest["archives"] for check in CHECKS
            ],
        )

    def test_missing_binary(self):
        self.replace_archive([item for item in archive_members(self.target) if item[0].name != "fathom-lang"])
        self.failure("archive-layout", "missing-fathom-lang")

    def wrong_binary(self, replacement):
        entries = archive_members(self.target)
        entries[1] = member("fathom-lang", replacement, mode=0o755)
        self.replace_archive(entries)

    def test_wrong_arch(self):
        self.wrong_binary(make_binary(("darwin", "amd64"), "fathom-lang"))
        self.failure("fathom-lang-format", "target-mismatch")

    def test_wrong_os(self):
        self.wrong_binary(make_binary(("linux", "arm64"), "fathom-lang"))
        self.failure("fathom-lang-format", "target-mismatch")

    def test_wrong_macho_platform(self):
        wrong = bytearray(make_binary(self.target, "fathom-lang"))
        struct.pack_into("<I", wrong, 40, 2)  # iOS platform with a darwin Go stamp
        self.wrong_binary(bytes(wrong))
        self.failure("fathom-lang-format", "target-mismatch")

    def test_missing_macho_platform(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", macho_platform="absent"))
        self.failure("fathom-lang-format", "missing-macho-platform")

    def test_legacy_macos_platform(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", macho_platform="legacy"))
        self.invoke(0)

    def test_swapped_binaries(self):
        self.wrong_binary(make_binary(self.target, "fathom"))
        self.failure("fathom-lang-build-info", "wrong-command")

    def test_wrong_module(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", module_path="example.invalid/foreign"))
        self.failure("fathom-lang-build-info", "wrong-module")

    def test_foreign_commit(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", commit="a" * 40))
        self.failure("fathom-lang-build-info", "wrong-revision")

    def test_dirty_build(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", dirty=True))
        self.failure("fathom-lang-build-info", "dirty-or-unstamped-build")

    def test_embedded_release_version(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", version=self.manifest["version"]))
        self.invoke(0)

    def test_wrong_embedded_release_version(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", version="v0.1.0"))
        self.failure("fathom-lang-build-info", "wrong-module-version")

    def test_clean_pseudo_version_matches_revision(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", version=f"v0.27.1-0.20261121000000-{COMMIT[:12]}"))
        self.invoke(0)

    def test_wrong_clean_pseudo_version(self):
        self.wrong_binary(make_binary(self.target, "fathom-lang", version="v0.27.1-0.20261121000000-aaaaaaaaaaaa"))
        self.failure("fathom-lang-build-info", "wrong-module-version")

    def test_checksum_mismatch(self):
        self.manifest["archives"][0]["sha256"] = "0" * 64
        result = self.failure("archive-checksum", "sha256-mismatch")
        self.assertEqual(len([c for c in result["checks"] if c["archive_sha256"] == "0" * 64]), 1)

    def test_missing_notice(self):
        self.replace_archive(archive_members(self.target)[:-1])
        self.failure("archive-layout", "missing-third-party-notice")

    def test_notice_pin_mismatch(self):
        self.replace_archive(archive_members(self.target, notice=NOTICE.replace(PIN.encode(), b"9" * 40)))
        self.failure("notice-bytes", "expected-notice-differs")

    def test_missing_pinned_license(self):
        self.replace_archive(archive_members(self.target, notice=NOTICE.replace(b"License text\n", b"")))
        self.failure("notice-bytes", "expected-notice-differs")

    def test_missing_required_apache_notice(self):
        self.replace_archive(archive_members(self.target, notice=NOTICE.replace(b"Apache attribution\n", b"")))
        self.failure("notice-bytes", "expected-notice-differs")

    def test_project_license_unchanged(self):
        self.replace_archive(archive_members(self.target, license_bytes=LICENSE + b"Changed\n"))
        self.failure("project-license", "candidate-license-differs")

    def test_tar_escape_and_links(self):
        for extra, reason in [
            (member("/outside", b"x"), "noncanonical-path"),
            (member("../outside", b"x"), "noncanonical-path"),
            (member("dir/../outside", b"x"), "noncanonical-path"),
            (member("ref", kind=tarfile.SYMTYPE, link="../outside"), "unsupported-member-type"),
            (member("ref", kind=tarfile.LNKTYPE, link="../outside"), "unsupported-member-type"),
            (member("ref", kind=tarfile.FIFOTYPE), "unsupported-member-type"),
        ]:
            with self.subTest(name=extra[0].name, kind=extra[0].type):
                self.replace_archive([*archive_members(self.target), extra])
                self.failure("archive-layout", reason)

    def test_duplicate_member(self):
        self.replace_archive([*archive_members(self.target), member("README.md", b"Overwrite")])
        self.failure("archive-layout", "duplicate-member")

    def test_extra_script_or_executable(self):
        for extra in [member("other", b"#!/bin/sh\n"), member("other", b"fixture", mode=0o755), member("run.py", b"# fixture")]:
            with self.subTest(mode=extra[0].mode, name=extra[0].name, data=extra[1]):
                self.replace_archive([*archive_members(self.target), extra])
                self.failure("archive-layout", "unexpected-executable")

    def test_executable_readme(self):
        entries = archive_members(self.target)
        entries[3] = member("README.md", b"#!/bin/sh\n", mode=0o755)
        self.replace_archive(entries)
        self.failure("archive-layout", "unexpected-executable")

    def test_cap_plus_one(self):
        dirs = [member(f"directory-{index}", kind=tarfile.DIRTYPE) for index in range(60)]
        self.replace_archive([*archive_members(self.target), *dirs[:-1]])
        self.invoke(0)
        self.replace_archive([*archive_members(self.target), *dirs])
        payload = self.failure("archive-limits", "entries-over-limit")
        sha = self.manifest["archives"][0]["sha256"]
        self.assertEqual(sum(row["archive_sha256"] == sha for row in payload["checks"]), 1)

    def test_compressed_and_uncompressed_size_limits(self):
        checker = runpy.run_path(str(CHECKER))
        check_archive = checker["check_archive"]
        config = check_archive.__globals__
        entry = self.manifest["archives"][0]
        path = Path(entry["path"])
        for bound, exact_size, reason in [
            ("MAX_COMPRESSED", path.stat().st_size, "compressed-over-limit"),
            ("MAX_UNCOMPRESSED", len(gzip.decompress(path.read_bytes())), "uncompressed-over-limit"),
        ]:
            with self.subTest(bound=bound):
                config[bound] = exact_size
                self.assertTrue(all(row["passed"] for row in check_archive(entry, self.manifest, NOTICE, LICENSE)))
                config[bound] = exact_size - 1
                self.assertEqual(
                    check_archive(entry, self.manifest, NOTICE, LICENSE),
                    [{"archive_sha256": entry["sha256"], "check": "archive-limits", "passed": False, "reason": reason}],
                )
                config[bound] = checker[bound]

    def test_typed_refusal_and_limit(self):
        checker = runpy.run_path(str(CHECKER))
        manifest = self.root / "invalid.json"
        manifest.write_text("{}")
        with self.assertRaises(checker["ManifestRefusal"]) as refusal:
            checker["load_manifest"](manifest)
        self.assertEqual(refusal.exception.reason, "invalid-fields")
        error = checker["ArchiveLimitError"]("entries-over-limit", 65, 64)
        self.assertEqual((error.reason, error.observed, error.limit), ("entries-over-limit", 65, 64))

    def test_unknown_manifest_field(self):
        self.manifest["extra"] = True
        self.failure("manifest", "invalid-fields", refusal=True)

    def test_manifest_target_matrix(self):
        self.manifest["archives"][0]["arch"] = self.manifest["archives"][1]["arch"]
        self.failure("manifest", "invalid-target-matrix", refusal=True)

    def test_invalid_manifest_target_types(self):
        target = self.manifest["archives"][0]
        for field, value in [("os", []), ("arch", {}), ("os", 1), ("arch", None)]:
            with self.subTest(field=field, value=value):
                before = target[field]
                target[field] = value
                self.failure("manifest", "invalid-target-matrix", refusal=True)
                target[field] = before

    def test_empty_arrays_json(self):
        checker = runpy.run_path(str(CHECKER))
        self.assertEqual(json.loads(json.dumps(checker["empty_result"]()))["checks"], [])
        self.manifest["archives"] = []
        self.failure("manifest", "invalid-target-matrix", refusal=True)
        self.manifest = json.loads(FIXTURE.read_text())
        self.failure("manifest", "invalid-commit", refusal=True)

    def test_stale_notice_lock_provenance(self):
        self.lock.write_text("{}")
        self.failure("notice-provenance", "wrong-lock-digest", refusal=True)

    def test_unbound_source_provenance(self):
        for field, value in [
            ("grammar", "different"),
            ("pin", "0" * 40),
            ("tarball_sha256", "0" * 64),
            ("actual_sha256", "0" * 64),
        ]:
            with self.subTest(field=field):
                before = copy.deepcopy(self.provenance["source_archives"])
                self.provenance["source_archives"][0][field] = value
                self.failure("notice-provenance", "wrong-source-inventory", refusal=True)
                self.provenance["source_archives"] = before

    def test_generator_commit_and_tree_bind_candidate(self):
        for field in ("generator_commit", "commit", "tree"):
            with self.subTest(field=field):
                before = self.provenance[field]
                self.provenance[field] = "9" * 40
                self.failure("notice-provenance", "wrong-candidate", refusal=True)
                self.provenance[field] = before

    def test_arbitrary_notice_matching_digest(self):
        arbitrary = b"Arbitrary source text\n"
        self.replace_archive(archive_members(self.target, notice=arbitrary))
        self.manifest["notice_sha256"] = digest(arbitrary)
        self.failure("notice-provenance", "wrong-notice-digest", refusal=True)

    def test_stale_notice_matching_digest(self):
        stale = NOTICE.replace(PIN.encode(), b"9" * 40)
        self.replace_archive(archive_members(self.target, notice=stale))
        self.notice.write_bytes(stale)
        self.manifest["notice_sha256"] = digest(stale)
        self.provenance["notice_sha256"] = digest(stale)
        self.provenance["source_archives"][0]["pin"] = "9" * 40
        self.failure("notice-provenance", "wrong-source-inventory", refusal=True)

    def test_empty_notice_witness(self):
        self.notice.write_bytes(b"\n")
        self.manifest["notice_sha256"] = digest(b"\n")
        self.provenance["notice_sha256"] = self.manifest["notice_sha256"]
        self.failure("notice-provenance", "empty-notice", refusal=True)

    def alias(self, extra, reason, archive_format=tarfile.USTAR_FORMAT):
        for alias_first in (False, True):
            with self.subTest(alias_first=alias_first, name=extra[0].name, archive_format=archive_format):
                entries = archive_members(self.target)
                i = len(entries) - int(alias_first)
                entries.insert(i, extra)
                self.replace_archive(entries, archive_format=archive_format)
                self.failure("archive-layout", reason)

    def test_repeated_dot_notice_alias(self):
        self.alias(member("././" + NOTICE_NAME, b"Alias"), "noncanonical-path")
        self.alias(member("placeholder", b"Alias", pax={"path": "././" + NOTICE_NAME}),
                   "noncanonical-path", tarfile.PAX_FORMAT)
        self.alias(member("long/" * 23 + "./" + NOTICE_NAME, b"Alias"),
                   "noncanonical-path", tarfile.GNU_FORMAT)

    def test_repeated_slash_alias(self):
        self.alias(member("directory//" + NOTICE_NAME, b"Alias"), "noncanonical-path")

    def test_directory_file_alias(self):
        for name, reason in [(NOTICE_NAME + "/", "duplicate-member"), (NOTICE_NAME + "//", "noncanonical-path")]:
            self.alias(member(name, kind=tarfile.DIRTYPE), reason)

    def test_notice_case_alias(self):
        self.alias(member(NOTICE_NAME.lower(), b"Alias"), "notice-case-alias")

    def test_trailing_dot_space_alias(self):
        for name in (NOTICE_NAME + ".", NOTICE_NAME + " ", "directory./file"):
            self.alias(member(name, b"Alias"), "noncanonical-path")

    def test_backslash_or_colon_alias(self):
        for name in ("directory\\" + NOTICE_NAME, NOTICE_NAME + ":stream"):
            self.alias(member(name, b"Alias"), "noncanonical-path")

    def test_hardlink_and_symlink_notice(self):
        for kind in (tarfile.LNKTYPE, tarfile.SYMTYPE):
            self.alias(member(NOTICE_NAME, kind=kind, link="README.md"), "unsupported-member-type")


if __name__ == "__main__":
    unittest.main()
