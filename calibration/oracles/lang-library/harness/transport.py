"""Prepare public, coordinator-approved requests. This process has no dispatch authority.

The host has to enforce account selection, sandbox and spend policy at dispatch.
These data structures carry no credentials. Request fields cannot certify a response.
"""

import secrets
from dataclasses import asdict, dataclass

from eligibility import assemble
from independence import candidate
from journal import require, sha
from route import Attempt, Offer, decide, natural, settle
from snapshot import canonical, digest, read_input


@dataclass(frozen=True)
class Packet:
    offer: Offer
    transport: str
    settings: dict
    identity: str
    ticket: str
    assessment: str | None
    rationale: str
    executed: bool = False

    def intact(self):
        return (
            not self.executed
            and self.transport == self.offer.deployment.adapter
            and sha(self.ticket, 32)
            and (sha(self.assessment) if self.offer.job == "review" else self.assessment is None)
            and self.identity
            == fingerprint(self.offer, self.settings, self.ticket, self.assessment, self.rationale)
        )


def fingerprint(offer, settings, ticket, assessment, rationale):
    return digest(
        canonical(
            dict(
                offer=asdict(offer),
                settings=settings,
                ticket=ticket,
                assessment=assessment,
                rationale=rationale,
            )
        )
    )


def propose_packet(
    request, limits, host, quality, history, public_text, approved_digest, *, review=None
):
    """Join the latest scoped observations before selecting a transport.

    The coordinator retains tickets and measurements separately from provider
    text. A planned or ambiguous attempt may not be presented as settled work.
    """
    events = tuple(history)
    require(
        all(
            isinstance(a, Attempt)
            and sha(a.packet)
            and natural(a.usage_tokens)
            and a.usage_tokens > 0
            for a in events
        ),
        "missing attempt evidence",
    )
    offers = assemble(request, limits, host, quality)
    return prepare(request, limits, offers, events, public_text, approved_digest, review=review)


def prepare(request, limits, offers, history, public_text, approved_digest, *, review=None):
    require(
        isinstance(public_text, str)
        and public_text.strip()
        and "\0" not in public_text
        and len(public_text.encode()) <= 8192
        and digest(public_text.encode()) == approved_digest,
        "unapproved public fixture",
    )
    ticket = secrets.token_hex(16)
    old = {attempt.ticket for attempt in history}
    require(
        sha(ticket, 32)
        and ticket not in old
        and len(old) == len(history)
        and all(sha(t, 32) for t in old),
        "unknown or repeated ticket",
    )
    if request.job == "review":
        require(review is not None, "unassessed reviewer")
        choice = candidate(request, limits, offers, history, review)
    else:
        choice = decide(request, limits, offers, history)
    require(choice.action == "propose" and choice.offer is not None, "no qualified route")
    o = choice.offer
    a = o.deployment.adapter
    if a == "native":
        cfg = dict(model=o.model, reasoning_effort=o.effort, fork_turns="none", message=public_text)
    elif a in ("codexcli", "claudecli", "openai", "anthropic"):
        # These fields belong to the Kit Request. Construction stays separate:
        # subscription-only CLI, API key profile, and no dispatch on this host.
        cfg = dict(Model=o.model, Effort=o.effort, Prompt=public_text)
    elif a in ("agy-job", "gemini"):
        require(not public_text.lstrip().startswith("-"), "unexpected option")
        query = ["-p", public_text, "--output-format", "json"]
        if a == "agy-job":
            remaining = min(limits.deadline, o.expires, o.allowance.expires) - limits.now
            require(remaining > 0, "no window")
            cfg = dict(
                argv=[
                    "agy-job",
                    "--model",
                    o.model,
                    "--",
                    *query,
                    "--print-timeout",
                    str(remaining) + "s",
                ]
            )
        else:
            cfg = dict(argv=["gemini", "--model", o.model, *query])
    elif a == "google":
        cfg = dict(
            path="/v1beta/models/" + o.model + ":generateContent",
            body={"contents": [{"role": "user", "parts": [{"text": public_text}]}]},
        )
    else:
        raise ValueError("unsupported adapter")
    identity = fingerprint(o, cfg, ticket, choice.assessment, choice.reason)
    return Packet(o, a, cfg, identity, ticket, choice.assessment, choice.reason)


def gemini_response(packet, status, wire):
    """Read candidate text. Only coordinator observations may settle an attempt."""
    require(
        packet.intact() and type(wire) is bytes and len(wire) <= 65536 and type(status) is int,
        "invalid packet",
    )
    row = read_input(wire)
    require(type(row) is dict and "error" not in row, "provider error")
    if packet.transport == "google":
        usage = row.get("usageMetadata")
        require(
            status == 200
            and row.get("modelVersion") == packet.offer.model
            and type(usage) is dict
            and natural(usage.get("totalTokenCount"))
            and usage["totalTokenCount"] > 0,
            "unknown usage or deployment",
        )
        items = row.get("candidates")
        require(
            type(items) is list
            and len(items) == 1
            and type(items[0]) is dict
            and items[0].get("finishReason") == "STOP",
            "no complete answer",
        )
        content = items[0].get("content")
        parts = content.get("parts") if type(content) is dict else None
        require(
            type(parts) is list
            and len(parts) == 1
            and type(parts[0]) is dict
            and set(parts[0]) == {"text"},
            "unsupported answer",
        )
        answer = parts[0]["text"]
    else:
        require(
            packet.transport in ("gemini", "agy-job")
            and status == 0
            and row.get("denied_actions", None if packet.transport == "agy-job" else []) == [],
            "CLI refusal",
        )
        if packet.transport == "gemini":
            require(type(row.get("stats")) is dict and row["stats"], "missing stats")
        answer = row.get("response")
    require(type(answer) is str and answer.strip(), "empty answer")
    return answer


def record(packet, identity, signal, *, ticket=None, **observations):
    """Return a coordinator attempt only. Even a successful packet is never a grade."""
    if packet.intact() and identity == packet.identity and ticket == packet.ticket:
        try:
            measured = settle(packet.offer, **observations) == "measured"
        except TypeError:
            measured = False
        if measured and signal in (
            "accepted",
            "transient",
            "ambiguous",
            "failed-gate",
            "disagree",
            "cancelled",
            "quota",
            "offline",
            "denied",
        ):
            return Attempt(
                packet.offer,
                signal,
                observations["charged_cents"],
                ticket,
                observations["usage_tokens"],
                identity,
            )
    return Attempt(packet.offer, "unknown-effect", None, packet.ticket, None, packet.identity)
