#!/usr/bin/env python3
"""Grade Dockerfile facts, stage targets and unknown reasons at their source lines."""

from collections import Counter
from dataclasses import dataclass
from hashlib import sha1, sha256
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile


@dataclass(frozen=True)
class Row:
    kind: str
    stage: str
    key: str
    value: str
    line: int
    public_to: str = ""
    raw: str = ""
    strategy: str = ""


def product_rows(result):
    if not result or result["dialect"] != "dockerfile" or result["skipped"]:
        return None
    stage = {f["entity"]: f["value"] for f in result["facts"] if f["key"] == "docker.stage.index"}
    def owner(key):
        if key:
            return stage.get(key, "<unbound>")
        return ""
    rows = []
    for f in result["facts"]:
        if f["key"].startswith(("docker.", "image.")):
            rows.append(Row("fact", owner(f["entity"]), f["key"], f["value"], f["line"]))
    for r in result["references"]:
        if r["edge"].startswith("docker."):
            stage_id = owner(r["from"])
            target = owner(r["to_key"])
            if r["edge"] == "docker.base_image":
                if r["to_key"]:
                    rows.append(Row("unexplained", stage_id, "external-with-local-target", target, r["line"]))
                target = r["to"]
            rows.append(Row("reference", stage_id, r["edge"], target, r["line"],
                            r["to"], r["raw"], r["strategy"]))
    for u in result["unresolved"]:
        if u["edge"].startswith("docker."):
            rows.append(Row("unknown", owner(u["from"]), u["edge"], u["reason"], u["line"],
                            raw=u["raw"]))
    return Counter(rows)


def native_projection(oracle, path):
    raw = subprocess.check_output([oracle, "-exact", path])
    answer = json.loads(raw)
    if not answer["Parsed"]:
        return None, answer["RejectReason"]
    rows = Counter(Row(r["Kind"], r["Stage"], r["Key"], r["Value"], r["Line"],
                       r["PublicTo"], r["Raw"], r["Strategy"]) for r in answer["Rows"])
    return rows, ""


def native_rows(oracle, path):
    return native_projection(oracle, path)[0]


def dispatch_exclusion(path):
    name = Path(path).name
    if name.startswith("Dockerfile."):
        return "Dockerfile.<suffix>"
    if name.endswith(".Dockerfile"):
        return "<stem>.Dockerfile"
    raise RuntimeError("unclassified native-accepted file outside Dockerfile dispatch")


def verify_blob(path, oid):
    if not path.is_file() or path.is_symlink():
        raise RuntimeError("pinned Git blob is not a regular file")
    data = path.read_bytes()
    envelope = b"blob " + str(len(data)).encode() + b"\0" + data
    digest = sha256(envelope) if len(oid) == 64 else sha1(envelope)
    if digest.hexdigest() != oid:
        raise RuntimeError("selected bytes differ from the pinned Git blob")
    return data


def verify_disposition(path, actual, exceptions):
    key = sha256(path.encode()).hexdigest()
    expected = exceptions.get(key, "comparable")
    if actual != expected:
        raise RuntimeError(f"fixed disposition changed for {key}: {expected} to {actual}")


def selection(root, pin, selector):
    git = ["git", "--no-replace-objects", "-C", root]
    revision = subprocess.check_output([*git, "rev-parse", "HEAD"], text=True).strip()
    if revision != pin["commit"]:
        raise RuntimeError("pinned corpus revision changed")
    listing = subprocess.check_output([*git, "ls-tree", "-r", "-z", pin["commit"]])
    selected = {}
    for row in filter(None, listing.split(b"\0")):
        metadata, path = row.split(b"\t", 1)
        mode, kind, oid = metadata.split()
        name = path.decode()
        if mode in (b"100644", b"100755") and kind == b"blob" and selector.fullmatch(Path(name).name):
            target = root / name
            if target.resolve() != target:
                raise RuntimeError("selected path does not retain its pinned position")
            selected[name] = verify_blob(target, oid.decode())
    paths = sorted(selected)
    digest = sha256(("\0".join(paths) + "\0").encode()).hexdigest()
    if len(paths) != pin["files"] or digest != pin["selection_sha256"]:
        raise RuntimeError("pinned corpus selection changed")
    return selected


def snapshot(root, files):
    for name, data in files.items():
        target = root / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)


def family(row):
    key = row.key
    if key.startswith("docker.arg."):
        key = "docker.arg"
    elif key.startswith("docker.env."):
        key = "docker.env"
    elif key.startswith("docker.heredoc."):
        key = "docker.heredoc." + key.rsplit(".", 1)[1]
    return row.kind + ":" + key


def grade(native, product, totals, families):
    matched = native & product
    missing, extra = native - product, product - native
    totals["matched"] += sum(matched.values())
    totals["missing"] += sum(missing.values())
    totals["extra"] += sum(extra.values())
    for group, rows in (("matched", matched), ("missing", missing), ("extra", extra)):
        for row, count in rows.items():
            families[family(row)][group] += count
    return not missing and not extra


def read_product(root, files, lang):
    command = [lang, "extract", "-in-process", "-root", root, *files]
    response = json.loads(subprocess.check_output(command))
    return {row["path"]: product_rows(row["result"]) for row in response["files"]}


def compare_subject(parent, pin, exceptions, selector, oracle, lang, families):
    checkouts = [parent / "corpus" / layout / pin["name"] for layout in ("first", "relocated")]
    first_bytes, second_bytes = (selection(root, pin, selector) for root in checkouts)
    if first_bytes != second_bytes:
        raise RuntimeError("relocation changed the pinned file bytes")
    files = sorted(first_bytes)
    if not exceptions.keys() <= {sha256(path.encode()).hexdigest() for path in files}:
        raise RuntimeError("fixed disposition names an unselected path")
    counts = Counter(selected=len(files))
    with tempfile.TemporaryDirectory() as scratch:
        roots = Path(scratch) / "0", Path(scratch) / "1"
        snapshot(roots[0], first_bytes)
        snapshot(roots[1], second_bytes)
        first, second = (read_product(root, files, lang) for root in roots)
        if first != second:
            raise RuntimeError("relocation changed product facts")

        for path in files:
            native, reject = native_projection(oracle, roots[0] / path)
            if (native, reject) != native_projection(oracle, roots[1] / path):
                raise RuntimeError("relocation changed native facts")
            if native is None:
                verify_disposition(path, "native-" + reject, exceptions)
                counts["native-rejected"] += 1
                counts["native-rejected:" + reject] += 1
            elif first[path] is None:
                pattern = dispatch_exclusion(path)
                verify_disposition(path, "outside-dispatch:" + pattern, exceptions)
                counts["not-routed"] += 1
                counts["not-routed:" + pattern] += 1
            else:
                verify_disposition(path, "comparable", exceptions)
                counts["compared"] += 1
                intersection = native & first[path]
                defaulted = {(r.stage, r.line) for r in intersection
                             if r.key == "image.value_class" and r.value == "defaulted"}
                counts["matched-defaulted-from-stage"] += sum(
                    n for r, n in intersection.items() if r.key == "docker.from_stage"
                    and (r.stage, r.line) in defaulted)
                grade_families = {f: families.setdefault(f, Counter()) for f in map(family, native.keys() | first[path].keys())}
                if grade(native, first[path], counts, grade_families):
                    counts["exact-files"] += 1
    return counts


def main(argv):
    if len(argv) != 4:
        raise SystemExit("usage: compare_exact.py CORPUS_PARENT NATIVE_ORACLE FATHOM_LANG")
    parent, oracle, lang = map(lambda name: Path(name).resolve(), argv[1:])
    pins = json.loads(Path("calibration/oracles/deps-docker/pins.json").read_bytes())
    selector = re.compile(pins["selection"])
    pooled = Counter()
    families = {}
    frozen = json.loads(Path(__file__).with_name("dispositions.json").read_bytes())
    if frozen["schema_version"] != 1 or frozen["default_disposition"] != "comparable":
        raise RuntimeError("unknown frozen disposition schema")
    if len(pins["subjects"]) != len(frozen["subjects"]):
        raise RuntimeError("dispositions do not cover all pinned subjects")
    for i, (pin, fixed) in enumerate(zip(pins["subjects"], frozen["subjects"]), 1):
        if pin["commit"] != fixed["commit"]:
            raise RuntimeError("dispositions do not describe the pinned subject")
        counts = compare_subject(parent, pin, fixed["exceptions"], selector, oracle, lang, families)
        print(i, json.dumps(counts, sort_keys=True))
        pooled.update(counts)
    print("pooled", json.dumps(pooled, sort_keys=True))
    print("families", json.dumps(families, sort_keys=True))
    if pooled["missing"] or pooled["extra"]:
        raise SystemExit("exact BuildKit comparison has unexplained record differences")


if __name__ == "__main__":
    main(sys.argv)
