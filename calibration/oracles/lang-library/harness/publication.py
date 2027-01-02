"""Verify a completed branch push before integrating any local result.

The owner's wrapper captures the unfiltered push output, its exit status and
the tip it observed. Recheck the checkout and remote independently and use
Fathom to validate the native full-gate receipt. None of these checks attests
the origin of the native answers or makes a model its own reviewer.
"""

import re
from dataclasses import dataclass

from journal import Publication, require, sha
from snapshot import clean_head, command, digest


@dataclass(frozen=True)
class Observation:
    proof: Publication
    branch: str
    log: str
    claimed: int


def verified_count(log):
    complete = re.compile(rb"(\d+) tasks total; (\d+) claimed: (\d+) verified, (\d+) failing")
    rows = [m for line in log.splitlines() if (m := complete.fullmatch(line))]
    require(len(rows) == 1, "missing or competing plan verdicts")
    total, claimed, verified, failed = map(int, rows[0].groups())
    require(total >= claimed == verified > 0 and failed == 0, "incomplete plan verification")
    return claimed


def observe(revision, ref, status, log):
    require(
        type(status) is int and status == 0 and type(log) is bytes and log, "no successful push"
    )
    require(sha(revision, 40) and clean_head() == revision, "different checkout")
    require(
        isinstance(ref, str)
        and ref.startswith("refs/heads/")
        and command("git", "symbolic-ref", "HEAD", timeout=10) == ref.encode() + b"\n",
        "different branch",
    )
    require(
        log.splitlines()[-1]
        == f"Matched remote {ref.removeprefix('refs/heads/')} {revision}".encode(),
        "unconfirmed push",
    )
    for line in log.splitlines():
        require(
            not (
                line.startswith(b"fathom verify:")
                and (b"fail-open" in line or b"operational error" in line)
            )
            and not line.startswith(b"pre-push: validate skipped"),
            "gate not established",
        )
    claimed = verified_count(log)
    gate = (
        command(
            "bin/fathom",
            "gate",
            "receipt",
            "check",
            "--tree",
            revision,
            "--command",
            "validate",
            timeout=180,
        )
        .decode()
        .strip()
    )
    require(sha(gate), "missing local gate receipt")
    tip = command("git", "ls-remote", "--refs", "--exit-code", "origin", ref, timeout=60)
    require(tip == f"{revision}\t{ref}\n".encode(), "published branch moved")
    require(
        clean_head() == revision
        and command("git", "symbolic-ref", "HEAD", timeout=10) == ref.encode() + b"\n",
        "checkout changed during verification",
    )
    return Observation(Publication(revision, revision, gate, True, True), ref, digest(log), claimed)
