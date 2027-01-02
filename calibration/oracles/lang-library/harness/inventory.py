"""Project Fathom inventory into work items. A reported grade is never fresh proof."""

import re


def unique(rows, field):
    result = {}
    for row in rows:
        key = row[field]
        if not key or key in result or "/" in key:
            raise ValueError(f"invalid or duplicate {field}: {key}")
        result[key] = row
    return result


def check(condition, what):
    if not condition:
        raise ValueError(what)


def project(*, queue, bands, support, dialects, capabilities):
    """Keep level, fact, view and cohort evidence separate. Refuse lossy joins."""
    check(support["schema"] == "fathom.support/v1", "support schema")
    check(re.fullmatch("[0-9a-f]{40}", support["commit"]), "missing revision")
    for doc, name in ((dialects, "dialects"), (capabilities, "capabilities")):
        check(doc["schema"] == name and doc["schema_version"] == 1, name)
    targets = unique(queue, "id")
    levels = unique((r for r in support["entries"] if r["kind"] in ("language", "tool")), "id")
    check(targets and levels.keys() == targets.keys(), "support and breadth targets differ")
    readers = unique(dialects["dialects"], "id")
    matrix = unique(capabilities["dialects"], "id")
    check(
        matrix and readers.keys() == {k for k, v in matrix.items() if v["readable"] is True},
        "reader and matrix disagree",
    )
    profiles = unique(bands["profiles"], "name")
    band_of = {}
    for band in unique(bands["bands"], "id").values():
        check(band["first_target"] in profiles, "missing band profile")
        for key in band["dialects"]:
            check(key not in band_of, "duplicate band for " + key)
            band_of[key] = band
    facts = set(capabilities["facts"])
    check(facts and len(facts) == len(capabilities["facts"]), "duplicate or empty facts")
    views = unique(capabilities["views"], "name")
    for view in views.values():
        dependencies = set(view["needs"]).union(*view.get("any_of", []))
        check(dependencies and dependencies <= facts, "missing view dependency " + view["name"])
        check(view["delivery"] in ("shipped", "planned"), "unknown delivery")
    items = {}

    def add(axis, key, name, state, evidence, **extra):
        label = "/".join([axis, key, name])
        check(label not in items, "duplicate " + label)
        band = band_of.get(key, {})
        items[label] = dict(
            key=label,
            state=state,
            reported=evidence.get("state"),
            band=band.get("id"),
            evidence=evidence,
            **extra,
        )

    grade = {
        "proven": "proven",
        "proven-good": "proven",
        "proven-excellent": "proven",
        "partial": "partial",
        "unmeasured": "unknown",
        "declared": "unknown",
        "tolerated": "unknown",
        "refused": "blocked",
        "deferred": "blocked",
        "regressed": "blocked",
        "ceiling": "ceiling",
        "not-applicable": "inapplicable",
    }

    def status(row):
        check(row["state"] in grade, "unknown state " + row["state"])
        return grade[row["state"]]

    for key, entry in levels.items():
        target = targets[key]
        check(
            entry["kind"] == {"tooling": "tool", "language": "language"}.get(target["kind"]),
            "target kind drift " + key,
        )
        cells = unique(entry["cells"], "capability")
        level = target["target_level"]
        check(re.fullmatch("L[1-4]", level), "unsupported target level " + key)
        wanted = {"L" + str(i) for i in range(1, int(level[1]) + 1)}
        check(
            wanted == {n for n, c in cells.items() if c.get("target") is True},
            "target level mismatch " + key,
        )
        for name, cell in cells.items():
            state = status(cell)
            check(state != "proven" or cell.get("reading"), "level without reading " + key)
            add(
                "level",
                key,
                name,
                state,
                cell,
                registered=entry["registered"],
                target=name in wanted,
                plan=target["plan_row"],
                kind=entry["kind"],
            )
    for entry in support["entries"]:
        axis, key = entry["kind"], entry["id"]
        if axis in ("language", "tool"):
            continue
        check(axis in {"client", "contract", "coverage", "ecosystem", "rules"}, "new axis " + axis)
        check(
            key and "/" not in key and entry["cells"], "bad " + axis + " identifier or empty cells"
        )
        for name, cell in unique(entry["cells"], "capability").items():
            add(
                axis,
                key,
                name,
                status(cell),
                cell,
                registered=entry["registered"],
                target=cell.get("target") is True,
                plan=cell.get("plan_row"),
            )
    for key, entry in matrix.items():
        readable = key in readers
        ff = unique(entry["capabilities"], "name")
        vv = unique(entry["views"], "name")
        check(ff.keys() == facts and vv.keys() == views.keys(), "incomplete matrix " + key)
        if readable:
            reader = readers[key]
            reader_kind = {"tooling": "tool", "language": "language"}.get(reader["kind"])
            check(reader_kind, "unknown reader kind " + key)
            if key in levels and levels[key]["kind"] != reader_kind:
                add(
                    "join",
                    key,
                    "kind",
                    "unknown",
                    {"support": levels[key]["kind"], "reader": reader["kind"]},
                )
            check(ff == unique(reader["capabilities"], "name"), "fact disagreement " + key)
            cohorts = unique(reader.get("cohorts", []), "id")
            if not cohorts:
                add("cohort", key, "*", "unknown", {"reason": "no cohort table"})
            for name, cohort in cohorts.items():
                check(cohort["state"] in {"proven", "unmeasured"}, "invalid cohort grade")
                state = status(cohort)
                check(state != "proven" or cohort.get("reading"), "missing cohort reading")
                add("cohort", key, name, state, cohort)
        for axis, rows in (("fact", ff), ("view", vv)):
            for name, row in rows.items():
                check(
                    row["state"]
                    in {"proven", "partial", "unmeasured", "not-applicable", "ceiling"},
                    "invalid " + axis + " grade",
                )
                state = status(row)
                if not readable or (axis == "view" and views[name]["delivery"] == "planned"):
                    state = "blocked"
                if axis == "fact":
                    if row["state"] == "proven":
                        check(
                            row.get("evidence") and all(e.get("path") for e in row["evidence"]),
                            f"missing evidence for {key}/{name}",
                        )
                    add(axis, key, name, state, row)
                else:
                    view = views[name]
                    runnable = readable and view["delivery"] == "shipped"
                    check(row["runnable"] is runnable, "runnable drift " + key + "/" + name)
                    # viewStateOf includes every applicable fact in AnyOf groups.
                    # Evidence caps can lower the result but cannot raise it.
                    deps = set(view["needs"]).union(*view.get("any_of", []))
                    if row["state"] == "proven":
                        states = {ff[f]["state"] for f in deps} - {"not-applicable"}
                        cap = (row.get("evidence") or {}).get("cap")
                        check(
                            states == {"proven"} and cap not in ("partial", "unmeasured"),
                            "unsupported view claim " + key + "/" + name,
                        )
                    add(
                        axis,
                        key,
                        name,
                        state,
                        row,
                        delivery=view["delivery"],
                        needs=sorted(deps),
                        any_of=view.get("any_of", []),
                    )
    for key in set(levels) | set(matrix) | set(band_of):
        present = [
            name
            for name, src in (("support", levels), ("matrix", matrix), ("band", band_of))
            if key in src
        ]
        if len(present) != 3:
            add("join", key, "+".join(present), "unknown", {"present": present})
    for name, row in unique(capabilities["verbs_without_view"], "name").items():
        check(name not in views, "view also appears as unmapped verb " + name)
        add("surface", "*", name, "unknown", row)
    return [items[k] for k in sorted(items)]
