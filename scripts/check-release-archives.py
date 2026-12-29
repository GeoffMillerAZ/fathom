#!/usr/bin/env python3
"""Check local release archive bytes. The controller owns source proofs and execution."""

import argparse
from contextlib import contextmanager
from enum import Enum
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import struct
import tarfile
import zlib


class OS(str, Enum):
    OS_DARWIN = "darwin"
    OS_LINUX = "linux"


class Arch(str, Enum):
    ARCH_ARM64 = "arm64"
    ARCH_AMD64 = "amd64"


TARGETS = [(os_name.value, arch.value) for os_name in OS for arch in Arch]
NOTICE = "THIRD-PARTY-NOTICES.txt"
BINARIES = ("fathom", "fathom-lang")
GO_MODULE = "github.com/geoffmilleraz/fathom"
REQUIRED = (*BINARIES, "LICENSE.md", "README.md", NOTICE)
REGULAR = (tarfile.REGTYPE, tarfile.AREGTYPE)
MAX_COMPRESSED = 256 << 20
MAX_UNCOMPRESSED = 1 << 30
MAX_ENTRIES = 64
MAX_NOTICE = 16 << 20  # The #254 generator's notice bound.
MAX_JSON = 16 << 20
MAX_METADATA = 1 << 20
CHUNK = 1 << 20
BUILD_MAGIC = b"\xff Go buildinf:"
MOD_START = bytes.fromhex("3077af0c9274080241e1c107e6d618e6")
MOD_END = bytes.fromhex("f932433186182072008242104116d8f2")
SEMVER = r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)"
PSEUDO_VERSION = re.compile(
    rf"{SEMVER}-(?:(?:[0-9A-Za-z.-]+\.)?0\.)?[0-9]{{14}}-([0-9a-f]{{12}})"
)
SCRIPT_SUFFIXES = {
    ".bash", ".bat", ".cmd", ".fish", ".js", ".ksh", ".lua", ".pl", ".ps1",
    ".py", ".rb", ".sh", ".vbs", ".zsh",
}


class ManifestRefusal(ValueError):
    def __init__(self, reason, observed=None, limit=None):
        super().__init__(reason)
        self.reason = reason
        self.observed = observed
        self.limit = limit


class ArchiveLimitError(ValueError):
    def __init__(self, reason, observed, limit):
        super().__init__(reason)
        self.reason = reason
        self.observed = observed
        self.limit = limit


class CheckViolation(ValueError):
    def __init__(self, check, reason):
        super().__init__(reason)
        self.check = check
        self.reason = reason


def hex_string(value, length):
    return isinstance(value, str) and re.fullmatch(rf"[0-9a-f]{{{length}}}", value) is not None


def closed_fields(value, fields):
    return isinstance(value, dict) and value.keys() == set(fields.split())


def unique_fields(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ManifestRefusal("duplicate-json-field")
        result[key] = value
    return result


@contextmanager
def regular_file(path):
    # Do not follow a symlink or block while attempting to open a FIFO.
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
            raise OSError("nonregular input")
        yield stream


def read_input(path, bound):
    with regular_file(path) as stream:
        data = stream.read(bound + 1)
    if len(data) > bound:
        raise ManifestRefusal("input-over-limit", len(data), bound)
    return data


def decode_json(data):
    try:
        return json.loads(data, object_pairs_hook=unique_fields)
    except (UnicodeError, json.JSONDecodeError, RecursionError):
        raise ManifestRefusal("invalid-json") from None


def load_manifest(path):
    """Parse the closed manifest envelope before a controller opens any archives."""
    try:
        manifest = decode_json(read_input(path, MAX_JSON))
    except OSError:
        raise ManifestRefusal("unreadable-manifest") from None
    if not closed_fields(manifest, "schema version commit tree archives notice_sha256"):
        raise ManifestRefusal("invalid-fields")
    if manifest["schema"] != "fathom.release-archives/v1":
        raise ManifestRefusal("invalid-schema")
    if not isinstance(manifest["version"], str) or not re.fullmatch(SEMVER, manifest["version"]):
        raise ManifestRefusal("invalid-version")
    for key in ("commit", "tree"):
        if not hex_string(manifest[key], 40):
            raise ManifestRefusal("invalid-" + key)
    if not hex_string(manifest["notice_sha256"], 64):
        raise ManifestRefusal("invalid-notice-digest")
    archives = manifest["archives"]
    if not isinstance(archives, list) or len(archives) != len(TARGETS):
        raise ManifestRefusal("invalid-target-matrix", len(archives) if isinstance(archives, list) else None, len(TARGETS))
    found = {}
    for entry in archives:
        if not closed_fields(entry, "os arch path sha256"):
            raise ManifestRefusal("invalid-archive-fields")
        target = (entry["os"], entry["arch"])
        if not all(isinstance(value, str) for value in target) or target not in TARGETS or target in found:
            raise ManifestRefusal("invalid-target-matrix")
        if not isinstance(entry["path"], str) or not entry["path"] or "\x00" in entry["path"]:
            raise ManifestRefusal("invalid-archive-path")
        if not hex_string(entry["sha256"], 64):
            raise ManifestRefusal("invalid-archive-digest")
        found[target] = entry
    manifest["archives"] = [found[target] for target in TARGETS]
    return manifest


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def archive_digest(stream):
    observed = os.fstat(stream.fileno()).st_size
    if observed > MAX_COMPRESSED:
        raise ArchiveLimitError("compressed-over-limit", observed, MAX_COMPRESSED)
    digest = hashlib.sha256()
    consumed = 0
    while data := stream.read(min(CHUNK, MAX_COMPRESSED - consumed + 1)):
        consumed += len(data)
        if consumed > MAX_COMPRESSED:
            raise ArchiveLimitError("compressed-over-limit", consumed, MAX_COMPRESSED)
        digest.update(data)
    return digest.hexdigest()


def sha256_file(path):
    """Measure a regular archive, subject to the compressed size cap."""
    with regular_file(path) as stream:
        return archive_digest(stream)


def lock_sources(lock_bytes):
    lock = decode_json(lock_bytes)
    if not isinstance(lock, dict) or not isinstance(lock.get("grammars"), list) or not lock["grammars"]:
        raise ManifestRefusal("invalid-lock-inventory")
    sources = {}
    for row in lock["grammars"]:
        if not isinstance(row, dict):
            raise ManifestRefusal("invalid-lock-inventory")
        grammar, pin, digest = (row.get(key) for key in ("blob", "commit", "tarball_sha256"))
        if (
            not isinstance(grammar, str) or not grammar or grammar in sources
            or not hex_string(pin, 40) or not hex_string(digest, 64)
        ):
            raise ManifestRefusal("invalid-lock-inventory")
        sources[grammar] = dict(grammar=grammar, pin=pin, tarball_sha256=digest, actual_sha256=digest)
    return [sources[grammar] for grammar in sorted(sources)]


def validate_provenance(manifest, notice, provenance, lock_bytes):
    if not closed_fields(
        provenance, "schema commit tree generator_commit generator_sha256 lock_sha256 source_archives notice_sha256",
    ):
        raise ManifestRefusal("invalid-provenance-fields")
    if provenance["schema"] != "fathom.notice-provenance/v1":
        raise ManifestRefusal("invalid-provenance-schema")
    if (
        provenance["commit"] != manifest["commit"] or provenance["tree"] != manifest["tree"]
        or provenance["generator_commit"] != manifest["commit"]
    ):
        raise ManifestRefusal("wrong-candidate")
    if not hex_string(provenance["generator_sha256"], 64):
        raise ManifestRefusal("invalid-generator-digest")
    if provenance["lock_sha256"] != sha256(lock_bytes):
        raise ManifestRefusal("wrong-lock-digest")
    if provenance["source_archives"] != lock_sources(lock_bytes):
        raise ManifestRefusal("wrong-source-inventory")
    if not notice.strip():
        raise ManifestRefusal("empty-notice")
    if sha256(notice) != provenance["notice_sha256"] or provenance["notice_sha256"] != manifest["notice_sha256"]:
        raise ManifestRefusal("wrong-notice-digest")


def layout_violation(reason):
    return CheckViolation("archive-layout", reason)


class ArchiveReader:
    """Index tar members by uncompressed byte ranges, keeping payloads off disk."""

    def __init__(self, stream):
        self.stream = stream

    def read(self, size):
        end = self.stream.tell() + size
        if end > MAX_UNCOMPRESSED:
            raise ArchiveLimitError("uncompressed-over-limit", end, MAX_UNCOMPRESSED)
        data = self.stream.read(size)
        if len(data) != size:
            raise layout_violation("truncated-tar")
        return data

    def skip(self, size):
        while size:
            count = min(size, CHUNK)
            self.read(count)
            size -= count

    def read_tail(self):
        # Reach the gzip trailer and account for every decompressed byte.
        while data := self.stream.read(min(CHUNK, MAX_UNCOMPRESSED - self.stream.tell() + 1)):
            observed = self.stream.tell()
            if observed > MAX_UNCOMPRESSED:
                raise ArchiveLimitError("uncompressed-over-limit", observed, MAX_UNCOMPRESSED)
            if data.strip(b"\0"):
                raise layout_violation("nonzero-tar-padding")

    def members(self):
        files = {}
        names = set()
        override = {}
        extensions = 0
        while (header := self.read(512)) != bytes(512):
            try:
                info = tarfile.TarInfo.frombuf(header, "utf-8", "strict")
            except (tarfile.HeaderError, UnicodeError, ValueError):
                raise layout_violation("invalid-tar-header") from None

            # tarfile normally strips directory slashes. Use the logical name
            # spelled in the raw header, or its PAX/GNU path override.
            kind = header[156:157]
            if info.size < 0:
                raise layout_violation("invalid-member-size")
            if kind in (tarfile.XHDTYPE, tarfile.XGLTYPE, tarfile.GNUTYPE_LONGNAME):
                if info.size > MAX_METADATA:
                    raise ArchiveLimitError("tar-metadata-over-limit", info.size, MAX_METADATA)
                extensions += 1
                if extensions > MAX_ENTRIES:
                    raise ArchiveLimitError("tar-metadata-entries-over-limit", extensions, MAX_ENTRIES)
                if override:
                    raise layout_violation("stacked-tar-extensions")
                data = self.read(info.size)
                self.skip(-info.size % 512)
                override = tar_override(kind, data)
                continue
            if kind not in (*REGULAR, tarfile.DIRTYPE):
                raise layout_violation("unsupported-member-type")

            size = override.get("size", info.size)
            name = override.get("path") or raw_tar_name(header)
            override = {}
            directory = kind == tarfile.DIRTYPE
            if directory:
                name = name.removesuffix("/")
            canonical_name(name)
            if name in names:
                raise layout_violation("duplicate-member")
            names.add(name)
            if len(names) > MAX_ENTRIES:
                raise ArchiveLimitError("entries-over-limit", len(names), MAX_ENTRIES)

            if directory:
                if size:
                    raise layout_violation("invalid-directory-size")
                continue
            offset = self.stream.tell()
            if offset + size > MAX_UNCOMPRESSED:
                raise ArchiveLimitError("uncompressed-over-limit", offset + size, MAX_UNCOMPRESSED)
            files[name] = (offset, size, info.mode)
            self.skip(size + (-size % 512))

        if override or self.read(512) != bytes(512):
            raise layout_violation("invalid-tar-end")
        self.read_tail()
        return files, names


def utf8_name(data):
    try:
        return data.decode("utf-8")
    except UnicodeError:
        raise layout_violation("invalid-member-encoding") from None


def raw_tar_name(header):
    name = header[:100].split(b"\0", 1)[0]
    if header[257:263] == b"ustar\0":
        prefix = header[345:500].split(b"\0", 1)[0]
        if prefix:
            name = prefix + b"/" + name
    return utf8_name(name)


def tar_override(kind, data):
    if kind == tarfile.GNUTYPE_LONGNAME:
        if not data.endswith(b"\0") or b"\0" in data[:-1]:
            raise layout_violation("invalid-tar-extension")
        return {"path": utf8_name(data[:-1])}

    result = {}
    seen = set()
    pos = 0
    while pos < len(data):
        space = data.find(b" ", pos, pos + 10)
        if space < 0 or not data[pos:space].isdigit():
            raise layout_violation("invalid-tar-extension")
        end = pos + int(data[pos:space])
        if not space + 3 <= end <= len(data) or data[end - 1] != 10:
            raise layout_violation("invalid-tar-extension")
        key, equals, value = data[space + 1:end - 1].partition(b"=")
        if not key or not equals or key in seen:
            raise layout_violation("invalid-tar-extension")
        seen.add(key)
        if key in (b"path", b"size"):
            if kind == tarfile.XGLTYPE or not value:
                raise layout_violation("invalid-tar-extension")
            if key == b"size":
                if len(value) > 19 or not value.isdigit():
                    raise layout_violation("invalid-tar-extension")
                result["size"] = int(value)
            else:
                result["path"] = utf8_name(value)
        elif (
            key not in (b"mtime", b"atime", b"ctime", b"uid", b"gid", b"uname", b"gname", b"comment")
            or b"\0" in value
        ):
            # Link and sparse extensions can change what extraction reads.
            raise layout_violation("unsupported-tar-extension")
        pos = end
    return result


def canonical_name(name):
    if (
        any(part in ("", ".", "..") or part.endswith((".", " ")) for part in name.split("/"))
        or any(char in name for char in "\\:\x00")
    ):
        raise layout_violation("noncanonical-path")
    if name != NOTICE and name.casefold() == NOTICE.casefold():
        raise layout_violation("notice-case-alias")


class Member:
    """Seekable, bounded view of one tar member without filesystem extraction."""

    def __init__(self, stream, entry):
        self.stream = stream
        self.offset, self.size, self.mode = entry

    def read(self, offset, size):
        if not 0 <= offset <= self.size or not 0 <= size <= self.size - offset:
            raise ValueError("invalid-section-range")
        self.stream.seek(self.offset + offset)
        data = self.stream.read(size)
        if len(data) != size:
            raise ValueError("truncated-member")
        return data

    def equals(self, expected):
        return self.size == len(expected) and self.read(0, self.size) == expected


def check_layout(stream, files, names):
    for name in REQUIRED:
        if name not in files:
            label = "third-party-notice" if name == NOTICE else name.removesuffix(".md").lower()
            raise layout_violation("missing-" + label)
    # A file cannot also serve as a parent directory on extraction.
    for name in sorted(names):
        parent, _, _ = name.rpartition("/")
        while parent:
            if parent in files:
                raise layout_violation("file-as-directory")
            parent, _, _ = parent.rpartition("/")

    # Reject aliases of the required root files on a case-insensitive volume.
    required_folded = {name.casefold() for name in REQUIRED}
    for name in sorted(names - set(REQUIRED)):
        if name.casefold() in required_folded:
            raise layout_violation("required-file-case-alias")
    for name in sorted(files.keys() - set(BINARIES)):
        entry = Member(stream, files[name])
        prefix = entry.read(0, min(4, entry.size))
        if (
            entry.mode & 0o111 or Path(name).suffix.lower() in SCRIPT_SUFFIXES
            or prefix.startswith((b"#!", b"MZ"))
            or prefix in (b"\x7fELF", b"\xcf\xfa\xed\xfe", b"\xfe\xed\xfa\xcf", b"\xca\xfe\xba\xbe")
        ):
            raise layout_violation("unexpected-executable")
    for name in BINARIES:
        if not files[name][2] & 0o100:
            raise layout_violation("missing-executable-mode")


def elf_build_section(binary, target):
    header = struct.unpack("<16sHHIQQQIHHHHHH", binary.read(0, 64))
    ident, kind, machine, version, _, _, table, _, size, _, _, entry, count, names_index = header
    expected_machine = {"amd64": 62, "arm64": 183}[target[1]]
    if (
        ident[:7] != b"\x7fELF\x02\x01\x01" or ident[7] not in (0, 3)
        or kind not in (2, 3) or version != 1 or machine != expected_machine
    ):
        raise ValueError("target-mismatch")
    if size != 64 or entry != 64 or not 0 < names_index < count or table < size:
        raise ValueError("invalid-elf-sections")
    sections = binary.read(table, entry * count)
    section_format = "<IIQQQQIIQQ"
    _, names_type, _, _, name_offset, name_size, *_ = struct.unpack_from(section_format, sections, entry * names_index)
    if names_type != 3 or name_size > MAX_METADATA:
        raise ValueError("invalid-elf-sections")
    names = binary.read(name_offset, name_size)
    found = []
    for name, section_type, flags, address, offset, size, *_ in struct.iter_unpack(section_format, sections):
        if 0 <= name < len(names) and names.startswith(b".go.buildinfo\0", name):
            if section_type != 1 or not flags & 2:
                raise ValueError("invalid-elf-build-section")
            found.append((address, offset, size))
    return only_section(found)


def macho_build_section(binary, target):
    magic, cpu, _, kind, count, commands_size, _, _ = struct.unpack("<8I", binary.read(0, 32))
    expected_cpu = {"amd64": 0x01000007, "arm64": 0x0100000C}[target[1]]
    if magic != 0xFEEDFACF or kind != 2 or cpu != expected_cpu:
        raise ValueError("target-mismatch")
    if commands_size > MAX_METADATA or count > commands_size // 8:
        raise ValueError("invalid-macho-commands")
    commands = binary.read(32, commands_size)
    pos = 0
    found = []
    platform_commands = 0
    for _ in range(count):
        if pos + 8 > commands_size:
            raise ValueError("invalid-macho-commands")
        command, size = struct.unpack_from("<II", commands, pos)
        end = pos + size
        if size < 8 or size % 8 or end > commands_size:
            raise ValueError("invalid-macho-commands")
        if command == 0x32:  # LC_BUILD_VERSION
            if size < 24 or size != 24 + 8 * struct.unpack_from("<I", commands, pos + 20)[0]:
                raise ValueError("invalid-macho-platform")
            if struct.unpack_from("<I", commands, pos + 8)[0] != 1:  # PLATFORM_MACOS
                raise ValueError("target-mismatch")
            platform_commands += 1
        elif command == 0x24:  # LC_VERSION_MIN_MACOSX
            if size != 16:
                raise ValueError("invalid-macho-platform")
            platform_commands += 1
        elif command in (0x25, 0x2F, 0x30):  # Legacy iOS, tvOS, and watchOS version commands.
            raise ValueError("target-mismatch")
        if command == 0x19:  # LC_SEGMENT_64
            if size < 72:
                raise ValueError("invalid-macho-segment")
            segment = struct.unpack_from("<II16sQQQQiiII", commands, pos)
            file_start, file_size, section_count = segment[5], segment[6], segment[9]
            if size != 72 + section_count * 80:
                raise ValueError("invalid-macho-segment")
            for start in range(pos + 72, end, 80):
                name, _, address, section_size, offset, *_ = struct.unpack_from("<16s16sQQ8I", commands, start)
                if name.rstrip(b"\0") == b"__go_buildinfo":
                    if not file_start <= offset <= offset + section_size <= file_start + file_size:
                        raise ValueError("invalid-macho-build-section")
                    found.append((address, offset, section_size))
        pos = end
    if pos != commands_size:
        raise ValueError("invalid-macho-commands")
    if platform_commands == 0:
        raise ValueError("missing-macho-platform")
    if platform_commands != 1:
        raise ValueError("duplicate-macho-platform")
    return only_section(found)


def only_section(found):
    if len(found) != 1:
        raise ValueError("missing-or-duplicate-go-build-section")
    address, offset, size = found[0]
    if address % 16 or not 32 <= size <= MAX_METADATA:
        raise ValueError("invalid-go-build-section")
    return offset, size


def read_build_string(data, offset):
    size = 0
    for index in range(10):
        if offset + index >= len(data):
            raise ValueError("truncated-go-build-string")
        byte = data[offset + index]
        size |= (byte & 0x7F) << (index * 7)
        if byte < 0x80:
            start = offset + index + 1
            end = start + size
            if end > len(data):
                raise ValueError("truncated-go-build-string")
            return data[start:end], end
    raise ValueError("invalid-go-build-string")


def build_module(data):
    # Go 1.18+ stores two varint-prefixed strings in the fixed header's
    # inline format. Every target in this release uses little-endian 64-bit Go.
    if not data.startswith(BUILD_MAGIC + b"\x08\x02"):
        raise ValueError("invalid-go-build-header")
    toolchain, offset = read_build_string(data, 32)
    module, _ = read_build_string(data, offset)
    if not toolchain.startswith(b"go") or not module.startswith(MOD_START) or not module.endswith(MOD_END):
        raise ValueError("invalid-go-build-strings")
    try:
        return module[len(MOD_START):-len(MOD_END)].decode("utf-8")
    except UnicodeError:
        raise ValueError("invalid-go-build-strings") from None


def check_build_module(module, name, target, manifest):
    settings = {}
    path = ""
    package = []
    for line in module.split("\n"):
        fields = line.split("\t")
        if fields[0] == "path":
            if path or len(fields) != 2:
                raise ValueError("invalid-go-command")
            path = fields[1]
        elif fields[0] == "mod":
            if package or len(fields) not in (3, 4):
                raise ValueError("invalid-go-module")
            package = fields[1:]
        elif fields[0] == "build":
            if len(fields) != 2:
                raise ValueError("invalid-go-build-setting")
            key, sep, value = fields[1].partition("=")
            if not sep or key in settings:
                raise ValueError("invalid-go-build-setting")
            settings[key] = value
    if not package or package[0] != GO_MODULE:
        raise ValueError("wrong-module")
    if path != GO_MODULE + "/cmd/" + name:
        raise ValueError("wrong-command")
    if (settings.get("GOOS"), settings.get("GOARCH")) != target:
        raise ValueError("wrong-go-target")
    if settings.get("vcs") != "git" or settings.get("vcs.revision") != manifest["commit"]:
        raise ValueError("wrong-revision")
    if settings.get("vcs.modified") != "false":
        raise ValueError("dirty-or-unstamped-build")

    # The controller checks buildinfo.Release in the candidate source. Before
    # the tag exists Go can stamp (devel) or a pseudo-version for this revision.
    version = package[1]
    if version in (manifest["version"], "(devel)"):
        return
    pseudo = PSEUDO_VERSION.fullmatch(version)
    if not pseudo or pseudo[1] != manifest["commit"][:12]:
        raise ValueError("wrong-module-version")


def append_check(result, archive_sha256, check, reason=""):
    result["checks"].append(dict(archive_sha256=archive_sha256, check=check, passed=not reason, reason=reason))


def empty_result(manifest=None):
    return {
        "schema": "fathom.release-validation/v1",
        **{key: (manifest or {}).get(key, "") for key in ("version", "commit", "tree")},
        "checks": [],
    }


def check_archive(entry, manifest, notice, license_bytes):
    digest = entry["sha256"]
    archive_result = empty_result(manifest)

    def passed(check):
        append_check(archive_result, digest, check)

    try:
        with regular_file(entry["path"]) as raw:
            if archive_digest(raw) != digest:
                raise CheckViolation("archive-checksum", "sha256-mismatch")
            raw.seek(0)
            with gzip.GzipFile(fileobj=raw) as stream:
                files, names = ArchiveReader(stream).members()
                passed("archive-checksum")
                check_layout(stream, files, names)
                passed("archive-layout")
                if not Member(stream, files["LICENSE.md"]).equals(license_bytes):
                    raise CheckViolation("project-license", "candidate-license-differs")
                passed("project-license")
                if not Member(stream, files[NOTICE]).equals(notice):
                    raise CheckViolation("notice-bytes", "expected-notice-differs")
                passed("notice-bytes")
                target = entry["os"], entry["arch"]
                for name in BINARIES:
                    binary = Member(stream, files[name])
                    format_check = name + "-format"
                    try:
                        parser = macho_build_section if target[0] == OS.OS_DARWIN else elf_build_section
                        location = parser(binary, target)
                    except ValueError as error:
                        if str(error) in (
                            "missing-or-duplicate-go-build-section", "invalid-go-build-section",
                            "invalid-elf-build-section", "invalid-macho-build-section",
                        ):
                            raise CheckViolation(name + "-build-info", str(error)) from None
                        raise CheckViolation(format_check, str(error)) from None
                    passed(format_check)
                    info_check = name + "-build-info"
                    try:
                        check_build_module(build_module(binary.read(*location)), name, target, manifest)
                    except ValueError as error:
                        raise CheckViolation(info_check, str(error)) from None
                    passed(info_check)
            raw.seek(0)
            if archive_digest(raw) != digest:
                archive_result["checks"].clear()
                raise CheckViolation("archive-checksum", "archive-changed-during-read")
    except ArchiveLimitError as error:
        archive_result["checks"].clear()
        append_check(archive_result, digest, "archive-limits", error.reason)
    except CheckViolation as error:
        append_check(archive_result, digest, error.check, error.reason)
    except (gzip.BadGzipFile, EOFError, zlib.error):
        append_check(archive_result, digest, "archive-layout", "invalid-gzip")
    except (OSError, UnicodeError):
        archive_result["checks"].clear()
        append_check(archive_result, digest, "archive-checksum", "unreadable-or-nonregular-archive")
    return archive_result["checks"]


def validate_archives(manifest, notice, provenance, license_bytes, lock_bytes):
    validate_provenance(manifest, notice, provenance, lock_bytes)
    if not license_bytes.strip():
        raise ManifestRefusal("empty-license")
    result = empty_result(manifest)
    for entry in manifest["archives"]:
        result["checks"].extend(check_archive(entry, manifest, notice, license_bytes))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--notice", required=True)
    parser.add_argument("--notice-provenance", required=True)
    parser.add_argument("--license", default="LICENSE.md")
    parser.add_argument("--lock", default="internal/extractor/tsengine/grammars/grammars.lock.json")
    args = parser.parse_args()
    manifest = None
    check = "manifest"
    try:
        manifest = load_manifest(args.manifest)
        check = "notice-provenance"
        notice = read_input(args.notice, MAX_NOTICE)
        provenance = decode_json(read_input(args.notice_provenance, MAX_JSON))
        lock = read_input(args.lock, MAX_JSON)
        check = "project-license"
        license_bytes = read_input(args.license, MAX_NOTICE)
        check = "notice-provenance"
        result = validate_archives(manifest, notice, provenance, license_bytes, lock)
        exit_code = int(not all(row["passed"] for row in result["checks"]))
    except (ManifestRefusal, OSError, UnicodeError) as error:
        result = empty_result(manifest)
        reason = error.reason if isinstance(error, ManifestRefusal) else "unreadable-input"
        append_check(result, "", "project-license" if reason == "empty-license" else check, reason)
        exit_code = 2
    try:
        Path(args.out).write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    except (OSError, UnicodeError):
        return 2
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
