"""Rank qualified open facts, without changing support or treating low cost as quality."""

import math
from collections import Counter
from statistics import median

from inventory import check


def prioritize(rows, jobs, costs):
    cells = {row["key"]: row for row in rows}
    check(len(cells) == len(rows), "duplicate inventory key")
    open_banded = {
        k
        for k, row in cells.items()
        if k.startswith("fact/") and row.get("band") and row["state"] in ("partial", "unknown")
    }
    check(open_banded == jobs.keys(), "incomplete or invalid native workset")
    for values in costs.values():
        check(
            all(type(v) in (int, float) and math.isfinite(v) and v > 0 for v in values),
            "invalid observed duration",
        )
    waiting = Counter()
    for label, row in cells.items():
        if (
            not label.startswith("view/")
            or row["delivery"] != "shipped"
            or row["state"] not in ("unknown", "partial")
        ):
            continue
        dialect = label.split("/")[1]
        needs = {f"fact/{dialect}/{n}" for n in row["needs"]}
        remaining = [k for k in needs if cells[k]["state"] != "proven"]
        if len(remaining) == 1:
            waiting[remaining[0]] += 1
    demand = Counter(k.split("/")[2] for k in jobs)
    ranked = []
    for key, job in jobs.items():
        row = cells[key]
        name = key.split("/")[2]
        kind = job["class"]
        check(kind in ("reader", "replay", "resolver"), "unknown class")
        times = costs.get(kind + "/" + name, [])
        ranked.append(
            dict(
                key=key,
                band=row["band"],
                kind=kind,
                state=row["state"],
                views_waiting_on_this_fact=waiting[key],
                other_open_dialects=demand[name] - 1,
                observations=len(times),
                median_seconds=median(times) if len(times) >= 3 else None,
            )
        )
    # Prefer existing deficits over new work in each band. A near-ready view is
    # a reason to investigate, never a promise the view will become proven.
    return sorted(
        ranked,
        key=lambda r: (
            r["band"],
            r["state"] != "partial",
            -r["views_waiting_on_this_fact"],
            -r["other_open_dialects"],
            r["median_seconds"] is None,
            r["median_seconds"],
            r["key"],
        ),
    )


def calibration(ranked):
    """A deterministic A/B stratum sample. Alternate bands and avoid repeated dialects."""
    selected, seen, dialects = [], set(), set()
    for kind, count in (("replay", 5), ("reader", 4), ("resolver", 1)):
        for i in range(count):
            choices = [
                r
                for r in ranked
                if r["kind"] == kind and r["band"] in ("A", "B") and r["key"] not in seen
            ]
            check(choices, "insufficient candidates for " + kind)
            first = min(
                choices,
                key=lambda r: (r["band"] != "AB"[i % 2], r["key"].split("/")[1] in dialects),
            )
            selected.append(first)
            seen.add(first["key"])
            dialects.add(first["key"].split("/")[1])
    check({r["band"] for r in selected} == {"A", "B"}, "calibration missing a band")
    return selected
