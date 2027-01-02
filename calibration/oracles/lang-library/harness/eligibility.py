"""Join coordinator observations. No observation here is a credential, execution or grant."""

import re
from dataclasses import dataclass

from route import PROFILES, TIERS, TRANSPORTS, Allowance, Deployment, Offer, decide, natural


@dataclass(frozen=True)
class MeasuredMode:
    model: str
    effort: str
    served_effort: str
    billing: str
    capabilities: tuple
    max_cents: int = 0
    allowance: Allowance | None = None


@dataclass(frozen=True)
class PolicyRow:
    role: str
    model: str
    effort: str
    tier: str | None
    allowed: bool


@dataclass(frozen=True)
class Host:
    deployment: Deployment
    policy: str
    seen: int
    expires: int
    observed_billing: str
    signed_in: bool
    authorized: bool
    isolated: bool
    fallback: bool
    conflicting_auth: bool
    quota: int | None
    modes: tuple
    rules: tuple


@dataclass(frozen=True)
class Quality:
    deployment: Deployment
    policy: str
    profile: str
    job: str
    role: str
    model: str
    effort: str
    seen: int
    expires: int
    trials: int
    passed: int
    heldout: int
    heldout_passed: int
    regressions: int
    cost: int
    report: str
    independent: bool


def valid_hash(s):
    return isinstance(s, str) and bool(re.fullmatch("[0-9a-f]{64}", s)) and int(s, 16) > 0


def current(obs, now):
    return all(natural(n) for n in (obs.seen, obs.expires, now)) and obs.seen <= now < obs.expires


def measured(r, m, now, records):
    relevant = [
        q
        for q in records
        if (q.deployment, q.policy, q.profile, q.job, q.role, q.model, q.effort)
        == (r.deployment, r.policy, r.profile, r.job, r.role, m.model, m.effort)
    ]
    if not relevant or not all(natural(q.seen) for q in relevant):
        return None
    q = max(relevant, key=lambda x: x.seen)
    if (
        any(other != q and other.seen == q.seen for other in relevant)
        or not current(q, now)
        or not valid_hash(q.report)
        or q.independent is not True
    ):
        return None
    if not all(
        natural(n) for n in (q.trials, q.passed, q.heldout, q.heldout_passed, q.regressions, q.cost)
    ):
        return None
    # Calibration is separate from a particular candidate's acceptance.
    if not (q.trials == q.passed > 0 and q.heldout == q.heldout_passed > 0 and q.regressions == 0):
        return None
    return q


def assemble(r, limit, host, quality):
    d = r.deployment
    if (
        r.job not in PROFILES
        or not valid_hash(r.policy)
        or host.deployment != d
        or host.policy != r.policy
        or host.observed_billing != d.billing
        or not current(host, limit.now)
        or (d.provider, d.adapter, d.billing) not in TRANSPORTS
    ):
        return ()
    if (
        not all(b is True for b in (host.signed_in, host.authorized, host.isolated))
        or host.fallback is not False
        or host.conflicting_auth is not False
    ):
        return ()
    if d.billing == "api" and host.quota is not None:
        return ()
    # Never treat two contradictory independent inventories as a union.
    mode_ids = [(m.model, m.effort) for m in host.modes]
    rules = {(row.model, row.effort, row.role): row for row in host.rules}
    if len(set(mode_ids)) != len(mode_ids) or len(rules) != len(host.rules):
        return ()
    output = []
    for mode in host.modes:
        row = rules.get((mode.model, mode.effort, r.role))
        if (
            row is None
            or row.allowed is not True
            or row.tier not in TIERS
            or TIERS.index(row.tier) < TIERS.index(PROFILES[r.job][0])
            or mode.effort != mode.served_effort
            or mode.billing != d.billing
            or not isinstance(mode.capabilities, tuple)
        ):
            continue
        q = measured(r, mode, limit.now, quality)
        if q is None:
            continue
        output.append(
            Offer(
                d,
                mode.model,
                mode.effort,
                row.tier,
                r.role,
                r.profile,
                r.snapshot,
                r.policy,
                r.job_id,
                mode.capabilities,
                max(q.seen, host.seen),
                min(q.expires, host.expires),
                host.authorized,
                host.signed_in,
                host.isolated,
                mode.billing,
                mode.max_cents,
                host.quota,
                host.policy,
                q.report,
                q.cost,
                r.job,
                mode.allowance,
            )
        )
    return tuple(output)


def propose(r, limit, host, quality, history=()):
    return decide(r, limit, assemble(r, limit, host, quality), history)
