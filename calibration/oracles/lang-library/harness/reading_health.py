"""Screen recorded level claims for §14.2 review. Never overwrite grades or award credit."""

import sys
from pathlib import Path

from capture import check_snapshot
from enroll import private_snapshot
from inventory import check, unique
from snapshot import canonical, clean_head, digest, read_input


def inspect_reading(data):
    total = 0
    measured = 0
    missing = 0
    above = []
    samples = data["subjects"]
    pooled = data["tenancy"].get("files_with_error")
    check(samples and (pooled is None or type(pooled) is int), "invalid aggregate")
    for i, subject in enumerate(samples):
        files = subject["files"]
        count = subject["tenancy"].get("files_with_error")
        check(type(files) is int and files > 0, "invalid denominator")
        total += files
        if count is not None:
            check(type(count) is int and 0 <= count <= files, "invalid subject error count")
            measured += count
            if 20 * count > files:
                above.append(i)
        else:
            missing += 1
    check((pooled is None) == (missing > 0), "inconsistent coverage of subject error counts")
    decision = "unknown"
    if pooled is not None:
        check(pooled == measured, "inconsistent aggregate")
        decision = "above" if 20 * pooled > total else "within"
    return dict(pooled=decision, errors=pooled, files=total, above_subjects=above)


def summarize(root, rows, dialects, readings):
    engines = unique(dialects, "id")
    sources = {}
    for row in rows:
        if not row["key"].startswith("level/") or row["state"] != "proven":
            continue
        _, key, level = row["key"].split("/")
        file = row["evidence"]["reading"]
        item = sources.setdefault(key, dict(reading=file, levels=[]))
        check(item["reading"] == file and level not in item["levels"], "conflicting level source")
        item["levels"].append(level)
    for key, item in sources.items():
        path = root / item["reading"]
        check(
            path.is_relative_to(root)
            and path.resolve() == path
            and not Path(item["reading"]).is_absolute(),
            "invalid reading",
        )
        raw = path.read_bytes()
        check(digest(raw) == readings[item["reading"]], "reading changed")
        data = read_input(raw)
        check(data["dialect"] == key, "wrong dialect")
        item["levels"].sort()
        item.update(engine=engines.get(key, {}).get("engine"), **inspect_reading(data))
    return sources


def screen(root, out):
    rev = clean_head()
    manifest = (out / "manifest.json").read_bytes()
    check_snapshot(root, out, rev)
    spec = read_input(manifest)

    def verified(name):
        data = (out / name).read_bytes()
        check(digest(data) == spec["derived"].get(name, spec["sources"].get(name)), "changed input")
        return data

    readings = read_input(verified("audit.json"))["readings"]
    dialects = read_input(verified("dialects.json"))["dialects"]
    rows = (read_input(line) for line in verified("matrix.jsonl").splitlines())
    report = summarize(root, rows, dialects, readings)
    check(
        clean_head() == rev and (out / "manifest.json").read_bytes() == manifest, "snapshot changed"
    )
    return dict(commit=rev, manifest=digest(manifest), screen=report)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: python3 -B reading_health.py SNAPSHOT")
    sys.stdout.buffer.write(canonical(screen(Path.cwd(), private_snapshot(sys.argv[1]))))
