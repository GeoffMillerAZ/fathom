"""Reconcile the existing cell-next projection without changing its source files."""

import json
import subprocess
import tempfile
from pathlib import Path

from inventory import check, unique


def audit_raw(raw, matrix):
    all_rows = unique(matrix["dialects"], "id")
    check(set(raw["facts"]) == set(matrix["facts"]), "different fact inventories")
    for key, cells in raw["dialects"].items():
        check(key in all_rows, "unmatched raw row " + key)
        row = all_rows[key]
        if row["readable"]:
            expanded = unique(row["capabilities"], "name")
            for name, cell in unique(cells, "name").items():
                check(
                    name in expanded and expanded[name]["state"] == cell["state"],
                    "grader disagreement " + key + "/" + name,
                )
    return {
        "explicit": len(raw["dialects"]),
        "implicit_readers": sorted(
            k for k, v in all_rows.items() if v["readable"] and k not in raw["dialects"]
        ),
        "blocked": sorted(k for k, v in all_rows.items() if not v["readable"]),
    }


def band_input(matrix, bands):
    members = {key for band in bands["bands"] for key in band["dialects"]}
    return {
        "facts": matrix["facts"],
        "dialects": {
            row["id"]: row["capabilities"]
            for row in matrix["dialects"]
            if row["readable"] and row["id"] in members
        },
    }


def open_cells(lines, matrix, bands):
    """Check an exact cover. Never turn historical model suggestions into routes."""
    data = band_input(matrix, bands)
    profile = unique(bands["profiles"], "name")["full"]
    check(set(profile["facts"]) == set(data["facts"]), "full profile drift")
    rows = {key: unique(values, "name") for key, values in data["dialects"].items()}
    expected, holes = {}, set()
    for band in bands["bands"]:
        key = band["id"]
        for missing in profile.get("untracked", []):
            holes.add(f"{key}/*/{missing}")
        for dialect in band["dialects"]:
            if dialect not in rows:
                holes.add(f"{key}/{dialect}/*")
                continue
            for name in profile["facts"]:
                state = rows[dialect][name]["state"]
                if state in {"unmeasured", "partial"}:
                    expected[f"fact/{dialect}/{name}"] = key, state
    jobs, gaps = {}, {}
    for line in lines:
        parts = line.split("\t")
        if len(parts) == 5 and parts[0] == "unknown":
            _, band, dialect, name, reason = parts
            key = f"{band}/{dialect}/{name}"
            check(key not in gaps and reason, "duplicate or empty gap " + key)
            gaps[key] = reason
            continue
        check(len(parts) == 7, "bad cell-next output")
        kind, band, dialect, name, state, _, examples = parts
        key = f"fact/{dialect}/{name}"
        check(
            key not in jobs and expected.get(key) == (band, state), "surplus or changed cell " + key
        )
        sources = sorted(k for k in rows if rows[k][name]["state"] == "proven")
        check(examples == (",".join(sources) or "none"), "invalid exemplars for " + key)
        if name in bands.get("resolver_facts", []):
            check(kind == "resolver", "lost resolver requirement " + key)
        else:
            check(kind == ("replay" if sources else "reader"), "invalid class for " + key)
        jobs[key] = {"class": kind, "exemplars": sources}
    check(expected.keys() == jobs.keys() and holes == gaps.keys(), "incomplete cell-next result")
    return jobs, gaps


def measure(binary, scratch, matrix, bands):
    """Give the unmodified grader a temporary root containing the expanded data."""
    lines = []
    with tempfile.TemporaryDirectory(dir=scratch) as temp:
        root = Path(temp)
        for name, data in (
            ("pkg/lang/capabilities.json", band_input(matrix, bands)),
            ("docs/plans/language-bringup.bands.json", bands),
        ):
            path = root / name
            path.parent.mkdir(parents=True)
            path.write_text(json.dumps(data, sort_keys=True))
        for band in sorted(b["id"] for b in bands["bands"]):
            previous = None
            for state in ("partial", "unmeasured"):
                command = [
                    binary,
                    "cell-next",
                    "-root",
                    root,
                    "-band",
                    band,
                    "-profile",
                    "full",
                    "-state",
                    state,
                ]
                result = subprocess.check_output(command, text=True, timeout=60).splitlines()
                missing = [line for line in result if line.startswith("unknown\t")]
                if previous is None:
                    lines.extend(missing)
                    previous = missing
                else:
                    check(previous == missing, "inconsistent gaps " + band)
                for line in result:
                    if not line.startswith("unknown\t"):
                        fields = line.split("\t")
                        check(
                            len(fields) == 7 and fields[1] == band and fields[4] == state,
                            "cell outside requested band or state",
                        )
                        lines.append(line)
    return open_cells(lines, matrix, bands)


def replay_candidates(report, matrix, bands):
    """Recheck membership and class from the frozen source, independent of a saved digest."""
    band_of = {d: b["id"] for b in bands["bands"] for d in b["dialects"]}
    rows = {row["id"]: unique(row["capabilities"], "name") for row in matrix["dialects"]}
    lines = []
    for key, reason in report["gaps"].items():
        band, dialect, fact = key.split("/")
        expected = (
            "the matrix does not track this fact"
            if dialect == "*"
            else "no capability row in the matrix"
        )
        check(reason == expected, "unrecognized gap reason " + key)
        lines.append("\t".join(["unknown", band, dialect, fact, reason]))
    for key, candidate in report["candidates"].items():
        axis, dialect, name = key.split("/")
        check(
            axis == "fact" and dialect in band_of and name in rows.get(dialect, {}),
            "foreign candidate",
        )
        lines.append(
            "\t".join(
                [
                    candidate["class"],
                    band_of[dialect],
                    dialect,
                    name,
                    rows[dialect][name]["state"],
                    "unused",
                    ",".join(candidate["exemplars"]) or "none",
                ]
            )
        )
    jobs, gaps = open_cells(lines, matrix, bands)
    check(report == {"candidates": jobs, "gaps": gaps}, "changed candidate report")
