"""The host owns version floors. A policy replay never authorizes dispatch."""

from eligibility import PolicyRow, valid_hash
from route import TIERS


def intersect(record, pins, available):
    if (
        record.get("evidence") != "policy only"
        or set(pins) != {"profile", "agent_hooks", "policy"}
        or record.get("sources") != pins
        or not all(valid_hash(s) for s in pins.values())
    ):
        raise ValueError("unbound eligibility capture")
    out = []
    seen = set()
    for row in record["rows"]:
        if row.get("source") == "control":
            continue
        if (
            row.get("source") != "cli-cache"
            or row.get("host") != "codex"
            or row.get("role", "worker") != "worker"
        ):
            raise ValueError("unrecognized source or class")
        m, e, t = row["model"], row["effort"], row["tier"]
        if (m, e) in seen:
            raise ValueError("repeated policy row")
        seen.add((m, e))
        if t in TIERS and e in available.get(m, ()):
            out.append(PolicyRow("worker", m, e, t, True))
    return tuple(out)
