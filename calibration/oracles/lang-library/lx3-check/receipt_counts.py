"""Project a compact grade receipt and compare published counts to the full replay."""
import hashlib
import itertools
import json
import re


POPULATION_FIELDS = ("preregistration_sha256", "stock_sha256", "sources_sha256",
                     "exercise_sha256", "patched_ledger_sha256")


def compact_receipt(cases, aggregate_sha256, population=None, *, withheld=None):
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
    if population is not None:
        if set(cases) != {"python"}:
            raise ValueError("a later population must contain Python alone")
        if (not isinstance(population, dict) or set(population) != {"mode", *POPULATION_FIELDS}
                or population["mode"] not in ("later", "rehearsal")
                or any(not isinstance(population[key], str) or not re.fullmatch("[0-9a-f]{64}", population[key])
                       for key in POPULATION_FIELDS)):
            raise ValueError("invalid later population digests")
        data.update(schema_version=2, population=population)
    if withheld is not None:
        if (population is None or not isinstance(withheld, dict) or set(withheld) != {"files", "cases"}
                or any(type(n) is not int for n in withheld.values())
                or not 0 < withheld["files"] <= withheld["cases"]):
            raise ValueError("invalid withheld totals for the later Python population")
        data["withheld"] = withheld
    return (json.dumps(data, indent=2, sort_keys=True) + "\n").encode()


def published_digest(reading, label):
    matches = re.findall(rf"{re.escape(label)} SHA-256 `([0-9a-f]{{64}})`", reading)
    if len(matches) != 1:
        raise ValueError(f"expected one published {label} digest")
    return matches[0]


BEGIN_MARKER = "<!-- lx3-syntax-table:begin -->"
END_MARKER = "<!-- lx3-syntax-table:end -->"
table_header = "| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |"
table_rule = "|---|---:|---:|---:|---:|---:|---|"
population_format = ("Replay population: {} cases, {} applicable, {} with no edit site, "
                     "{} accepted originals, {} rejected originals, {} rejected mutants.")


def check_state(stats):
    if stats["rejected"] == 0:
        return "unmeasured"
    if stats["false_alarms"] > stats["accepted"] // 100:
        return "ceiling"
    if (stats["accepted"] >= 200 and stats["rejected"] >= 500
            and stats["false_alarms"] == 0 and stats["accepted_mutant_errors"] == 0 and stats["uncovered"] == 0
            and 10 * stats["reported"] >= 9 * stats["rejected"]):
        return "proven"
    return "partial"


def tallies_from_compact(receipt):
    """Count the compact grade receipt the way the capability generator does."""
    tallies = {}
    for dialect, batches in json.loads(receipt)["dialects"].items():
        row = dict(cases=0, inapplicable=0, accepted=0, false_alarms=0, rejected_originals=0,
                   accepted_mutant_errors=0, rejected=0, reported=0, uncovered=0)
        for batch in batches:
            if not batch or len(batch) % 3:
                raise ValueError("invalid syntax receipt batch")
            for kind, native, raw in itertools.batched(batch, 3):
                row["cases"] += 1
                if (kind, native, raw) == ("-", "-", "-"):
                    row["inapplicable"] += 1
                    continue
                if kind not in "om" or native not in "aru" or raw not in "cdu":
                    raise ValueError("invalid syntax receipt case")
                row["uncovered"] += native == "u" or raw == "u"
                if kind == "o" and native == "a":
                    row["accepted"] += 1
                    row["false_alarms"] += raw == "d"
                elif kind == "o" and native == "r":
                    row["rejected_originals"] += 1
                elif kind == "m" and native == "a" and raw == "d":
                    row["accepted_mutant_errors"] += 1
                elif kind == "m" and native == "r":
                    row["rejected"] += 1
                    row["reported"] += raw == "d"
        tallies[dialect] = row
    if not tallies or not any(row["cases"] for row in tallies.values()):
        raise ValueError("empty syntax receipt cohort")
    return tallies


def published_check_state(dialect, row):
    """Mirror the generator's LX-3u publication hold without changing the raw grade."""
    state = check_state(row)
    return "partial" if dialect == "python" and state == "proven" else state


def render_table(tallies):
    """The whole published syntax table, as text, from the receipts alone.

    Nothing here reads the reading. The block is the population line, a blank
    line, the table header and rule, and one row per dialect in name order."""
    fields = ("cases", "inapplicable", "accepted", "rejected_originals", "rejected")
    cases, no_site, accepted, rejected_originals, rejected = (
        sum(row[k] for row in tallies.values()) for k in fields)
    lines = [population_format.format(cases, cases - no_site, no_site, accepted, rejected_originals, rejected),
             "", table_header, table_rule]
    for dialect in sorted(tallies):
        row = tallies[dialect]
        lines.append(f"| {dialect} | {row['accepted']} | {row['false_alarms']} | "
                     f"{row['accepted_mutant_errors']} | {row['reported']} / {row['rejected']} | "
                     f"{row['uncovered']} | {published_check_state(dialect, row)} |")
    return "\n".join(lines) + "\n"


def looks_like_table_row(line):
    return line.lstrip().startswith("|") or line.count("|") >= 3


def verify_reading_counts(reading, tallies):
    """Compare the committed text between the two marker lines, byte for byte,
    with the table the receipts produce. Anything that looks like a table row or
    a population line outside the markers fails too: a row appended past the
    block, with or without its leading pipe, is not published."""
    lines = reading.split("\n")
    begins = [i for i, line in enumerate(lines) if line == BEGIN_MARKER]
    ends = [i for i, line in enumerate(lines) if line == END_MARKER]
    if len(begins) != 1 or len(ends) != 1 or begins[0] >= ends[0] or sum("lx3-syntax-table" in l for l in lines) != 2:
        raise ValueError("expected one published syntax table between its two marker lines")
    inside = range(begins[0], ends[0] + 1)
    for i, line in enumerate(lines):
        if i not in inside and (looks_like_table_row(line) or line.lstrip().startswith("Replay population:")):
            raise ValueError("published syntax table text outside its marker lines")
    published = "\n".join(lines[begins[0] + 1:ends[0]]) + "\n"
    if published != render_table(tallies):
        raise ValueError("published syntax table differs from the table the receipts produce")


def verify_compact_receipt(reading, receipt, cases, aggregate_sha256, population=None, *, withheld=None):
    if hashlib.sha256(receipt).hexdigest() != published_digest(reading, "Count receipt"):
        raise ValueError("compact count receipt does not match its published digest")
    if population is not None:
        if population.get("mode") != "later":
            raise ValueError("a rehearsal population cannot be published")
        if published_digest(reading, "Patched ledger") != population["patched_ledger_sha256"]:
            raise ValueError("published patched ledger differs from the later population")
    if receipt != compact_receipt(cases, aggregate_sha256, population, withheld=withheld):
        raise ValueError("compact count receipt differs from the full receipt or population")


def native_provenance(cases):
    """Which dialects' native grades this run measured and which it copied.

    A copied grade carries native_source "frozen" in the full receipt. A dialect is
    measured when it has native grades and none of them were copied."""
    copied, measured = [], []
    for dialect in sorted(cases):
        graded = [c for c in cases[dialect] if "door" in c and c["door"]["native"] is not None]
        frozen = [c for c in cases[dialect] if c.get("native_source") == "frozen"]
        if frozen and any(c.get("native_source") != "frozen" for c in graded):
            raise ValueError(f"{dialect} mixes copied and measured native grades")
        if frozen:
            copied.append(dialect)
        elif graded:
            measured.append(dialect)
    return measured, copied


measured_format = "Native grades measured on this host: {}."
copied_format = "Native grades copied from the earlier receipt, not measured on this host: {}."


def verify_native_disclosure(reading, cases):
    """The reading names the measured and the copied dialects exactly as the full
    receipt marks them, each once."""
    measured, copied = native_provenance(cases)
    for line in (measured_format.format(", ".join(measured)), copied_format.format(", ".join(copied))):
        if reading.split("\n").count(line) != 1:
            raise ValueError(f"reading does not disclose the native grade provenance exactly: {line}")
