"""Project a compact grade receipt and compare published counts to the full replay."""
import hashlib
import itertools
import json
import re


def compact_receipt(cases, aggregate_sha256):
    dialects = {}
    for dialect, group in cases.items():
        codes = []
        for case in group:
            if "unavailable" in case:
                codes.append("---")
                continue
            door = case["door"]
            observed = door["dialect"] == dialect and door["observed"]
            native = {True: "a", False: "r", None: "u"}[door["native"]]
            kind = "o" if case["mutation"] == "original" else "m"
            result = ("d" if door["count"] > 0 else "c") if observed else "u"
            codes.append(kind + native + result)
        dialects[dialect] = ["".join(batch) for batch in itertools.batched(codes, 96)]
    data = {"schema_version": 1, "aggregate_sha256": aggregate_sha256, "dialects": dialects}
    return (json.dumps(data, indent=2, sort_keys=True) + "\n").encode()


def published_digest(reading, label):
    matches = re.findall(rf"{re.escape(label)} SHA-256 `([0-9a-f]{{64}})`", reading)
    if len(matches) != 1:
        raise ValueError(f"expected one published {label} digest")
    return matches[0]


def populations(tallies):
    fields = ("cases", "inapplicable", "accepted", "rejected_originals", "rejected")
    cases, no_site, accepted, rejected_originals, rejected = (
        sum(row[k] for row in tallies.values()) for k in fields
    )
    return cases, cases - no_site, no_site, accepted, rejected_originals, rejected


table_header = "| Dialect | Native parser | Accepted originals | False alarms | Raw detected / rejected mutants | Uncovered | State |"
population_format = ("Replay population: {} cases, {} applicable, {} with no edit site, "
                     "{} accepted originals, {} rejected originals, {} rejected mutants.")


def verify_reading_counts(reading, tallies, states):
    expected = {dialect: (
        str(row["accepted"]), str(row["false_alarms"]), f'{row["reported"]} / {row["rejected"]}',
        str(row["uncovered"]), states[dialect],
    ) for dialect, row in tallies.items()}
    lines = reading.splitlines()
    if lines.count(table_header) != 1:
        raise ValueError("expected one published syntax cell table")
    start = lines.index(table_header) + 2
    rows = {}
    for line in itertools.takewhile(lambda s: s.startswith("|"), lines[start:]):
        fields = [item.strip() for item in line.strip("|").split("|")]
        if len(fields) != 7 or fields[0] in rows:
            raise ValueError("invalid published syntax cell row")
        rows[fields[0]] = tuple(fields[2:])
    if rows != expected:
        differing = sorted(d for d in rows.keys() | expected.keys() if rows.get(d) != expected.get(d))
        raise ValueError("published syntax cell counts differ from the receipts: " + ", ".join(differing))
    population_rows = [line for line in lines if line.startswith("Replay population: ")]
    if population_rows != [population_format.format(*populations(tallies))]:
        raise ValueError("published replay population differs from the receipts")


def verify_compact_receipt(reading, receipt, cases, aggregate_sha256):
    if hashlib.sha256(receipt).hexdigest() != published_digest(reading, "Count receipt"):
        raise ValueError("compact count receipt does not match its published digest")
    if receipt != compact_receipt(cases, aggregate_sha256):
        raise ValueError("compact count receipt differs from the full receipt")
