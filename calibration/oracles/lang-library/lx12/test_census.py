"""Grade the LX-12 authored positions and mutation controls on a built CLI.

Run test_census.py FATHOM_LANG from the repository root. The companion
census.py still accepts an older binary to describe the original miss.
"""

from collections import Counter
from pathlib import Path
import sys

from census import CODE, observe

NONE = "no-file-match"
STRATEGY = "strategy-target"

# Every reference and withheld operand in cases.json. The two records for
# Terraform and Kustomize each project a single written site twice.
TOOLS = {
    "cloudformation": [("ref", "", 6, "not-declared-in-source")],
    "docker-compose": [("runs", "demo:1", 3, STRATEGY), ("depends_on", "missing", 5, NONE)],
    "dockerfile": [
        ("call", "alpine", 1, NONE), ("docker.base_image", "alpine", 1, "external-image"),
        ("call", "base", 2, "joined"), ("docker.from_stage", "base", 2, "joined"),
        ("docker.copy_from", "", 3, "expression"),
    ],
    "github-actions": [("needs", "missing", 5, NONE)],
    "helm": [("include", "missing", 4, STRATEGY)],
    "kubernetes": [("service_account", "missing", 5, STRATEGY), ("runs", "demo:1", 8, STRATEGY)],
    "kustomize": [("resource", "missing.yaml", 4, STRATEGY), ("resource", "missing.yaml", 4, "joined")],
    "terraform": [("references", "terraform.address=var.missing", 2, STRATEGY),
                  ("references", "var.missing", 2, NONE)],
}


def expected(dialect, lines):
    if dialect in CODE:
        known = {"go": "u.known", "csharp": "Known"}.get(dialect, "known")
        reason = NONE if dialect in ("csharp", "java") else "joined"
        missing = "Missing" if dialect == "csharp" else "missing"
        return [("call", known, lines[0], reason)] + [("call", missing, line, NONE) for line in lines]
    return TOOLS[dialect]


def observations(result):
    for ref in result["references"]:
        reason = ref.get("to_key_reason")
        if ref["to_key"]:
            if "to_key_reason" in ref:
                raise ValueError("file key and reason are mutually exclusive")
            reason = "joined"
        lines = ref.get("lines") or [ref["line"]]
        if ref["line"] != lines[0]:
            raise ValueError("first position changed")
        for line in lines:
            yield ref["edge"], ref["to"], line, reason
    for row in result["unresolved"]:
        yield row["edge"], row["raw"], row["line"], row["reason"]


def check(dialect, lines, actual):
    want = Counter(expected(dialect, lines))
    got = Counter(actual)
    if want != got:
        raise ValueError(f"{dialect}: missing {want - got} extra {got - want}")


def run(binary):
    sites = records = rejected = 0
    for dialect, lines, result, _ in observe(binary):
        actual = list(observations(result))
        check(dialect, lines, actual)
        sites += len(lines)
        records += len(actual)
        for i, (edge, target, line, reason) in enumerate(actual):
            rest = actual[:i] + actual[i+1:]
            for altered in (rest, actual + [actual[i]], rest + [(edge, target, line+1, reason)],
                            rest + [(edge, target, line, "")]):
                try:
                    check(dialect, lines, altered)
                except ValueError:
                    rejected += 1
                else:
                    raise ValueError(f"{dialect}: accepted mutation of record {i}")
    if sites != 26 or rejected != 4 * records:
        raise ValueError("hand-listed population changed")
    print(f"{sites} authored controls, {records} records, {rejected} mutations rejected")


if __name__ == "__main__":
    run(Path(sys.argv[1]).resolve())
