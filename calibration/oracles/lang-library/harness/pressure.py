"""Admission for additional local specialists. Use measured MiB and seconds.

A busy machine may finish the job it owns. Do not reserve more work until
a fresh sample admits it. Provider authorization and test gates are separate.
"""

import math
from dataclasses import astuple, dataclass

from journal import sha
from route import natural


@dataclass(frozen=True)
class Sample:
    at: int
    cores: int
    load: float
    free_memory: int
    swap_growth: int
    free_work: int
    free_system: int
    gate_busy: bool


@dataclass(frozen=True)
class Lane:
    maximum: int
    cores_per_job: int
    memory_per_job: int
    scratch_per_job: int
    system_per_job: int
    reserve_memory: int
    reserve_system: int
    reserve_work: int


@dataclass(frozen=True)
class Benchmark:
    workers: int
    scope: str
    seconds: float
    replays: int
    passed: int  # verified, downstream-accepted controls in this matched sample
    wrong: int
    rejects: int
    retries: int
    tokens: int
    paid: int
    receipt: str  # digest of the complete run, including unique worker tickets


def finite(x):
    return type(x) in (float, int) and math.isfinite(x)


def safe_pair(series, scope):
    if (
        len(series) != 4
        or not sha(scope)
        or not all(isinstance(t, Benchmark) and sha(t.receipt) for t in series)
    ):
        return False
    if len({t.receipt for t in series}) != 4:
        return False
    one, two, repeat, second = series
    if tuple(t.workers for t in series) != (1, 2, 1, 2):
        return False
    if not all(
        natural(t.workers)
        and sha(t.scope)
        and t.scope == scope
        and finite(t.seconds)
        and t.seconds > 0
        and natural(t.replays)
        and natural(t.passed)
        and t.replays == one.replays == t.passed
        and t.passed > 0
        and all(natural(n) and n == 0 for n in [t.wrong, t.rejects, t.retries, t.tokens, t.paid])
        for t in series
    ):
        return False
    return max(two.seconds, second.seconds) < min(one.seconds, repeat.seconds)


@dataclass(frozen=True)
class Capacity:
    workers: int
    reason: str
    valid_until: int = 0


def admit(s, lane, now, series=(), *, scope=None):
    if not all(natural(n) and n > 0 for n in astuple(lane)) or lane.maximum > 2:
        return Capacity(0, "invalid lane bounds")
    if (
        not all(
            natural(n)
            for n in (now, s.at, s.cores, s.free_memory, s.swap_growth, s.free_work, s.free_system)
        )
        or not finite(s.load)
        or s.load < 0
        or not 0 <= now - s.at <= 10
    ):
        return Capacity(0, "missing or stale pressure data")
    if s.gate_busy is not False or s.swap_growth > 0:
        return Capacity(0, "busy lease or growing swap")
    bounds = {
        "operator ceiling": lane.maximum,
        "cpu": (s.cores - math.ceil(s.load)) / lane.cores_per_job,
        "memory": (s.free_memory - lane.reserve_memory) / lane.memory_per_job,
        "scratch": (s.free_work - lane.reserve_work) / lane.scratch_per_job,
        "system disk": (s.free_system - lane.reserve_system) / lane.system_per_job,
        "matched quality and throughput": 2 if safe_pair(series, scope) else 1,
    }
    binding = min(bounds, key=bounds.get)
    return Capacity(max(0, int(bounds[binding])), binding, s.at + 10)
