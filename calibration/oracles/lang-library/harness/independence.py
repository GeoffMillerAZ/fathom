"""Select independent review proposals using Kit. No review substitutes for a native grade."""

import re
import subprocess
from dataclasses import asdict, dataclass, replace

from journal import require, sha
from route import PROFILES, TIERS, Decision, Offer, decide, natural
from snapshot import canonical, digest, read_input


@dataclass(frozen=True)
class Session:
    # Coordinator observation of the actual session and its full ancestry.
    offer: Offer
    session: str
    history: tuple[str, ...]

    def identities(self):
        require(
            isinstance(self.history, tuple)
            and sha(self.session)
            and all(sha(x) for x in self.history),
            "unknown history",
        )
        group = {self.session, *self.history}
        require(len(group) == len(self.history) + 1, "duplicate ancestry")
        return group


@dataclass(frozen=True)
class Assessment:
    action: str
    reasons: tuple[str, ...]
    receipt: str


def catalog_projection(raw, pin):
    # Minimal pinned projection. Go decoders also accept differently cased field names.
    require(
        isinstance(raw, bytes) and 0 < len(raw) <= 1024 * 1024 and digest(raw) == pin,
        "unbound catalog",
    )
    data = read_input(raw)
    require(
        type(data) is dict
        and set(data) == {"models"}
        and type(data["models"]) is dict
        and data["models"],
        "bad catalog",
    )
    for key, m in data["models"].items():
        require(
            type(m) is dict
            and set(m) == {"id", "family", "lineage", "cost_tier", "deprecated"}
            and m["id"] == key
            and type(m["lineage"]) is list
            and type(m["deprecated"]) is bool
            and natural(m["cost_tier"])
            and m["cost_tier"] > 0,
            "incomplete model",
        )
        require(
            all(
                isinstance(s, str) and re.fullmatch("[a-z0-9][a-z0-9._-]{0,95}", s)
                for s in (key, m["family"], *m["lineage"])
            ),
            "noncanonical identity",
        )
    return data


def assess(tools, raw, pin, producer, judge, now):
    catalog = catalog_projection(raw, pin)
    a, b = producer.offer, judge.offer
    require(
        (a.job_id, a.snapshot) == (b.job_id, b.snapshot)
        and a.role == "worker"
        and a.job != "review"
        and b.role == "critic"
        and b.job == "review"
        and natural(now),
        "different work",
    )
    for item in (a, b):
        require(
            item.job in PROFILES
            and item.tier in TIERS
            and TIERS.index(item.tier) >= TIERS.index(PROFILES[item.job][0])
            and PROFILES[item.job][1].issubset(item.capabilities)
            and item.granted is True
            and item.available is True
            and item.isolated is True
            and item.seen <= now < item.expires
            and sha(item.policy)
            and sha(item.quality)
            and item.model in catalog["models"]
            and not catalog["models"][item.model]["deprecated"],
            "unqualified reviewer or author",
        )
    same = producer.session == judge.session
    overlap = bool(producer.identities() & judge.identities())
    body = dict(
        producer=a.model, judge=b.model, same_session=same, shared_history=overlap, catalog=catalog
    )
    reasons = set()
    if a.model == b.model:
        reasons.add("same_model")
    else:
        tools.check()
        proc = subprocess.run(
            [tools.kit, "-independence"],
            input=canonical(body),
            capture_output=True,
            env={},
            timeout=5,
        )
        tools.check()
        require(proc.returncode == 0 and not proc.stderr, "Kit refused lineage")
        result = read_input(proc.stdout)
        require(
            type(result) is dict
            and set(result) == {"reasons"}
            and type(result["reasons"]) is list
            and all(isinstance(r, str) and r for r in result["reasons"]),
            "invalid reviewer check",
        )
        reasons.update(result["reasons"])
    if same:
        reasons.add("same_session")
    if overlap:
        reasons.add("shared_history")
    ordered = tuple(sorted(reasons))
    identity = digest(
        canonical(
            dict(
                producer=asdict(producer),
                judge=asdict(judge),
                catalog=pin,
                tools=tools.binding,
                at=now,
                reasons=ordered,
            )
        )
    )
    return Assessment("advisory" if reasons else "independent", ordered, identity)


@dataclass(frozen=True)
class Review:
    tools: object
    raw: bytes
    pin: str
    producer: Session
    reviewers: tuple[Session, ...]


def candidate(request, limits, offers, history, review):
    """Exclude rejected identities only after resolving grants, supersessions and ceilings."""
    require(request.job == "review" and request.role == "critic", "expected review")
    require(
        type(review) is Review
        and type(review.producer) is Session
        and type(review.reviewers) is tuple
        and all(type(item) is Session for item in review.reviewers),
        "unbound review",
    )
    pool = list(offers)
    while pool:
        proposal = decide(request, limits, pool, history)
        if proposal.action != "propose":
            return proposal
        # Resolve and assess the exact selected session here. A cached result
        # for some other reviewer is never an input to this decision.
        sessions = [s for s in review.reviewers if s.offer == proposal.offer]
        require(len(sessions) <= 1, "ambiguous reviewer")
        if sessions:
            verdict = assess(
                review.tools, review.raw, review.pin, review.producer, sessions[0], limits.now
            )
            if verdict.action == "independent":
                return replace(proposal, assessment=verdict.receipt)
        refused = proposal.offer
        pool = [o for o in pool if (o.model, o.effort) != (refused.model, refused.effort)]
    return Decision("hold", "no independent route")
