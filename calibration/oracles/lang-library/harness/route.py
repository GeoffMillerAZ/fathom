"""Offline proposals from scoped observations. No network, credentials, dispatch or grants."""

import re
from dataclasses import dataclass

from roster import EXPLICIT

TIERS = ("fast", "standard", "deep")
PROFILES = {
    "discovery": ("fast", {"read"}),
    "mechanical": ("fast", {"edit"}),
    "feature": ("standard", {"edit", "test"}),
    "diagnosis": ("deep", {"read", "test"}),
    "review": ("deep", {"read", "review"}),
}
# Supported forms are also limited by the observed deployment-specific pairs.
# No row in this table is evidence of a model being installed.
TRANSPORTS = {
    ("codex", "native", "subscription"): "codex",
    ("codex", "codexcli", "subscription"): "codex",
    ("claude", "claudecli", "subscription"): "claude",
    ("gemini", "agy-job", "subscription"): "gemini",
    ("gemini", "gemini", "subscription"): "gemini",
    ("openai", "openai", "api"): "codex",
    ("anthropic", "anthropic", "api"): "claude",
    ("google", "google", "api"): "gemini",
}
LEVELS = {
    "codex": ("low", "medium", "high", "xhigh", "max", "ultra"),
    "claude": ("low", "medium", "high", "xhigh", "max"),
    "gemini": ("fixed",),
}


@dataclass(frozen=True)
class Deployment:
    machine: str
    provider: str
    adapter: str
    billing: str
    account: str
    version: str


@dataclass(frozen=True)
class Request:
    deployment: Deployment
    job: str
    profile: str
    job_id: str
    snapshot: str
    policy: str
    role: str
    override: tuple | None = None


@dataclass(frozen=True)
class Limits:
    now: int
    deadline: int
    max_tier: str
    max_effort: str
    attempts: int
    reserve_percent: int
    api_cents: int


@dataclass(frozen=True)
class Allowance:
    # Minimum remaining percentages across the model group's buckets.
    model: str
    group: str
    weekly: int
    five_hour: int
    credits: bool
    seen: int
    expires: int

    def eligible(self, model, now, reserve):
        return (
            self.model == model
            and isinstance(self.group, str)
            and bool(self.group.strip())
            and self.credits is False
            and natural(self.seen)
            and natural(self.expires)
            and self.seen <= now < self.expires
            and natural(self.weekly)
            and max(5, reserve) < self.weekly <= 100
            and natural(self.five_hour)
            and max(10, reserve) < self.five_hour <= 100
        )


@dataclass(frozen=True)
class Offer:
    deployment: Deployment
    model: str
    effort: str
    tier: str
    role: str
    profile: str
    snapshot: str
    policy: str
    job_id: str
    capabilities: tuple
    seen: int
    expires: int
    granted: bool
    available: bool
    isolated: bool
    observed_billing: str
    max_cents: int
    quota_left: int | None
    host_policy: str
    quality: str
    preference: int
    job: str
    allowance: Allowance | None = None


@dataclass(frozen=True)
class Attempt:
    offer: Offer
    signal: str
    cents: int | None
    ticket: str | None = None
    usage_tokens: int | None = None
    packet: str | None = None


@dataclass(frozen=True)
class Decision:
    action: str
    reason: str
    offer: Offer | None = None
    executed: bool = False
    assessment: str | None = None


def natural(value):
    return type(value) is int and value >= 0


def same_scope(r, o):
    return all(
        getattr(r, k) == getattr(o, k)
        for k in ("deployment", "snapshot", "policy", "role", "profile", "job_id", "job")
    )


def matches(o, r, limit, spent):
    d = r.deployment
    family = TRANSPORTS.get((d.provider, d.adapter, d.billing))
    if family is None or not all(
        (d.machine, d.account, d.version, r.snapshot, r.policy, r.profile, r.job_id)
    ):
        return False
    if (
        not same_scope(r, o)
        or not o.host_policy
        or not o.quality
        or o.observed_billing != d.billing
    ):
        return False
    if not (
        o.granted is True
        and o.available is True
        and o.isolated is True
        and o.seen <= limit.now < o.expires
    ):
        return False
    pattern = EXPLICIT.get(family, r"gemini-[0-9]+(?:\.[0-9]+)?-[a-z][a-z0-9-]*")
    if not re.fullmatch(pattern, o.model) or o.model.endswith(("-latest", "-auto")):
        return False
    floor, caps = PROFILES[r.job]
    if not caps.issubset(o.capabilities) or o.tier not in TIERS or limit.max_tier not in TIERS:
        return False
    if not TIERS.index(floor) <= TIERS.index(o.tier) <= TIERS.index(limit.max_tier):
        return False
    levels = LEVELS[family]
    if o.effort not in levels or not natural(o.preference) or not natural(o.max_cents):
        return False
    if family != "gemini":
        if limit.max_effort not in levels or levels.index(o.effort) > levels.index(
            limit.max_effort
        ):
            return False
    if d.billing == "subscription":
        # This check can decline a proposal. The live wrapper remains authoritative.
        if d.adapter == "agy-job" and (
            not isinstance(o.allowance, Allowance)
            or not o.allowance.eligible(o.model, limit.now, limit.reserve_percent)
        ):
            return False
        reserve = max(5 if d.adapter == "agy-job" else 0, limit.reserve_percent)
        return o.max_cents == 0 and natural(o.quota_left) and reserve < o.quota_left <= 100
    return 0 < o.max_cents <= limit.api_cents - spent


def decide(r, limit, offers, history=()):
    if r.job == "replay":
        return Decision("local", "deterministic oracle")
    if r.job not in PROFILES or r.role != ("critic" if r.job == "review" else "worker"):
        return Decision("hold", "unrecognized work or role")
    if not all(
        natural(v)
        for v in (limit.now, limit.deadline, limit.attempts, limit.reserve_percent, limit.api_cents)
    ):
        return Decision("hold", "unknown limits")
    if limit.now >= limit.deadline or len(history) >= limit.attempts:
        return Decision("stop", "attempt or time limit")
    spent = 0
    for a in history:
        if (
            not same_scope(r, a.offer)
            or not natural(a.cents)
            or not natural(a.offer.max_cents)
            or a.cents > a.offer.max_cents
            or a.offer.tier not in TIERS
        ):
            return Decision("reconcile", "foreign attempt or unknown spend")
        spent += a.cents
        if a.signal in ("accepted", "cancelled"):
            return Decision("stop", a.signal)
        if a.signal == "unknown-effect":
            return Decision("reconcile", a.signal)
        if a.signal not in ("transient", "failed-gate", "ambiguous", "disagree"):
            return Decision("hold", a.signal)

    # A newer refusal at the same deployment and scope shadows older grants.
    # At a tie require agreement, including provenance.
    latest = {}
    for o in offers:
        if not same_scope(r, o):
            continue
        if not natural(o.seen) or not natural(o.expires):
            return Decision("hold", "undated evidence")
        key = (o.model, o.effort)
        existing = latest.get(key, [])
        if not existing or o.seen > existing[0].seen:
            latest[key] = [o]
        elif o.seen == existing[0].seen:
            latest[key].append(o)
    eligible = [
        group[0]
        for key, group in latest.items()
        if all(o == group[0] for o in group)
        and (r.override is None or r.override == key)
        and matches(group[0], r, limit, spent)
    ]
    reason = "lowest qualifying tier and measured preference"
    if history:
        last = history[-1]
        if last.signal == "transient" and (len(history) == 1 or history[-2].signal != "transient"):
            eligible = [
                o for o in eligible if (o.model, o.effort) == (last.offer.model, last.offer.effort)
            ]
            reason = "retry same route once"
        else:
            eligible = [o for o in eligible if TIERS.index(o.tier) > TIERS.index(last.offer.tier)]
            reason = "escalate after " + last.signal
    if not eligible:
        return Decision("hold", "no qualified deployment within exact scope and bounds")
    best = min(eligible, key=lambda o: (TIERS.index(o.tier), o.preference, o.model, o.effort))
    return Decision("propose", reason, best)


def settle(
    offer, *, model, effort, billing, job_id, snapshot, deployment, usage_tokens, charged_cents
):
    if (
        not natural(usage_tokens)
        or not usage_tokens
        or not natural(charged_cents)
        or charged_cents > offer.max_cents
    ):
        return "reconcile"
    observed = model, effort, billing, job_id, snapshot, deployment
    expected = (
        offer.model,
        offer.effort,
        offer.observed_billing,
        offer.job_id,
        offer.snapshot,
        offer.deployment,
    )
    return "measured" if expected == observed else "reconcile"
