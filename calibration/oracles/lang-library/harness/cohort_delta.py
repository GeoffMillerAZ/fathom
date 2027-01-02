"""Reject collateral changes and incomplete Go test streams before review.

The coordinator pairs these checks with version-specific native answers.
Neither helper certifies a native boundary or a remote publication.
"""

from inventory import check, unique
from snapshot import canonical, read_input


def check_sources(report, sources):
    """Both command outputs could omit the same table. Compare to tracked inputs."""
    readers = unique(report["dialects"], "id")
    visible = {k: {"cohorts": v["cohorts"]} for k, v in readers.items() if v.get("cohorts")}
    check(
        sources and canonical(visible) == canonical(sources),
        "published cohorts disagree with source declarations",
    )
    return sum(len(unique(table["cohorts"], "id")) for table in sources.values())


def check_revision(revision, report):
    from journal import sha
    from snapshot import command

    check(sha(revision, 40), "full revision required")
    root = "internal/extractor/dialects/"
    paths = command("git", "ls-tree", "-r", "-z", "--name-only", revision, root).decode()
    sources = {}
    for path in paths.split("\0"):
        if path.endswith("/versions.json"):
            dialect = path.removeprefix(root).removesuffix("/versions.json")
            check("/" not in dialect and dialect not in sources, "unexpected cohort source")
            sources[dialect] = read_input(command("git", "show", revision + ":" + path))
    return check_sources(report, sources)


def cohort_delta(before, after, expected):
    check(expected and before.get("schema_version") == 1, "empty or unversioned cohort claim")

    def omitted(d, *keys):
        return {k: v for k, v in d.items() if k not in keys}

    check(
        canonical(omitted(before, "dialects")) == canonical(omitted(after, "dialects")),
        "different dialect wire",
    )
    a, b = [unique(side["dialects"], "id") for side in (before, after)]
    check(a.keys() == b.keys(), "different dialects")
    found = {}
    for id, old in a.items():
        new = b[id]
        check(
            canonical(omitted(new, "cohorts", "cohort_state"))
            == canonical(omitted(old, "cohorts", "cohort_state")),
            "unrelated dialect change " + id,
        )
        if old == new:
            continue
        prior, current = [unique(side.get("cohorts", []), "id") for side in (old, new)]
        check(prior and prior.keys() == current.keys(), "different release inventory " + id)
        for item in prior:
            prev, now = prior[item], current[item]
            if prev == now:
                continue
            key = "cohort/" + id + "/" + item
            check(
                prev["state"] == "unmeasured"
                and "reading" not in prev
                and now.get("reading")
                and canonical(now) == canonical(dict(prev, state="proven", reading=now["reading"])),
                "unrelated release change " + key,
            )
            found[key] = now["reading"]
        for side, table in [(old, prior), (new, current)]:
            complete = all(c.get("state") == "proven" and c.get("reading") for c in table.values())
            check(
                side["cohort_state"] == ("proven" if complete else "unmeasured"),
                "unearned aggregate " + id,
            )
    check(expected == found, "different set of promoted ranges or readings")
    return sorted(found)


def test_evidence(wire, required):
    """For a bounded uncached -json run. Require terminal outcomes even for extra subtests."""
    check(required and all(required.values()), "empty test set")
    pending = set()
    passed = set()
    for line in wire.splitlines():
        row = read_input(line)
        op = row.get("Action")
        if op == "output" and not row.get("Test"):
            check(not row["Output"].rstrip().endswith("(cached)"), "cached test stream")
        if op in ("build-output", "output", "pause", "cont"):
            continue
        pkg = row.get("Package")
        name = row.get("Test")
        check(
            pkg in required and (name is None or type(name) is str and name),
            "unknown package or test",
        )
        key = pkg, name
        if op == ("start" if name is None else "run"):
            check(key not in pending | passed, "repeated test")
            if name:
                check((pkg, None) in pending, "test outside package")
                if "/" in name:
                    check((pkg, name.split("/", 1)[0]) in pending, "subtest outside top-level test")
            pending.add(key)
        else:
            check(op == "pass" and key in pending, "missing test or non-pass")
            check(
                not any(
                    p == pkg and child and (name is None or child.startswith(name + "/"))
                    for p, child in pending
                ),
                "unfinished subtest",
            )
            pending.remove(key)
            passed.add(key)
    check(
        not pending and all((pkg, t) in passed for pkg, suite in required.items() for t in suite),
        "missing terminal test",
    )
    return sum(name is not None for _, name in passed)
