"""Owner-controlled local specialists. No command comes from a plan or model response.

The coordinator claims and releases every ticket and owns SQLite. Threads
wait on local processes. Each process must wait on a durable startup record.
Workspaces for these read-only commands are distinct disposable directories.
"""

import queue
import signal
import tempfile
import threading
import time
from concurrent.futures import Future, ThreadPoolExecutor
from dataclasses import dataclass
from pathlib import Path

import runner
from journal import require
from pressure import Capacity


@dataclass(frozen=True)
class Command:
    argv: tuple
    seconds: int


def now():
    return int(time.time())


def _child(lease, command, parent, halt, requests):
    def register(handle):
        response = Future()
        requests.put((lease, handle, response))
        # The coordinator may finish draining requests before another
        # subprocess reaches its handshake. Never wait on a closed mailbox.
        if halt.is_set():
            raise runner.Stopped("cancel before registration")
        response.result(timeout=5)

    def stopped():
        return halt.is_set() or now() >= lease.expires

    with tempfile.TemporaryDirectory(dir=parent, prefix="worker-") as directory:
        root = Path(directory)
        return runner._run(
            command.argv,
            root,
            runner.isolated_environment(root),
            command.seconds,
            stopped,
            65536,
            register,
        )


def run_group(db, keys, build, finish, admission, scratch, *, ttl):
    """Return the number reconciled from this ordered prefix. A hold consumes no retry."""
    require(0 < len(keys) <= 2 and len(set(keys)) == len(keys), "invalid group size")
    require(scratch.resolve(strict=True) == scratch and scratch.is_dir(), "unresolved scratch")
    require(type(ttl) is int and 1 <= ttl <= 3600, "unbounded work")

    def observe():
        sample = admission()
        require(
            isinstance(sample, Capacity)
            and type(sample.workers) is int
            and 0 <= sample.workers <= 2
            and type(sample.valid_until) is int,
            "invalid capacity",
        )
        if sample.workers and not now() <= sample.valid_until <= now() + 10:
            return Capacity(0, "stale capacity")
        return sample

    authorized = observe()
    if not authorized.workers:
        return 0
    requests = queue.Queue()
    halt = threading.Event()
    previous = {}
    leases = []
    pending = {}

    def cancel(*_):
        halt.set()

    try:
        for sig in (signal.SIGTERM, signal.SIGINT):
            previous[sig] = signal.signal(sig, cancel)
        with ThreadPoolExecutor(max_workers=authorized.workers) as workers:
            try:
                commands = {}
                sample = authorized
                for i, key in enumerate(keys[: authorized.workers]):
                    if i:
                        sample = observe()
                        if sample.workers <= i:
                            break
                    require(not halt.is_set(), "group cancelled")
                    lease = db.claim("local-" + str(i), now(), ttl, sample.workers, expected=key)
                    if lease is None:
                        break
                    leases.append(lease)
                    try:
                        cmd = build(lease)
                        require(
                            isinstance(cmd, Command)
                            and type(cmd.argv) is tuple
                            and cmd.argv
                            and Path(cmd.argv[0]).is_absolute()
                            and type(cmd.seconds) is int
                            and 0 < cmd.seconds < ttl,
                            "invalid command budget",
                        )
                    except Exception as exc:
                        db.failure(lease, "transient", "setup: " + str(exc), now())
                        raise
                    commands[lease] = cmd
                # Complete synchronous preparation before any child waits for us.
                if now() > sample.valid_until and leases:
                    sample = observe()
                    if sample.workers < len(leases):
                        for lease in leases:
                            db.failure(lease, "transient", "capacity expired during setup", now())
                        return 0
                for lease, cmd in commands.items():
                    db.current(lease, now(), "leased")
                    if halt.is_set() or now() > sample.valid_until:
                        raise runner.Stopped("admission expired or cancelled")
                    pending[lease] = workers.submit(_child, lease, cmd, scratch, halt, requests)
                registered = set()
                while pending:
                    if halt.is_set():
                        raise runner.Stopped("group cancelled")
                    for lease, job in list(pending.items()):
                        db.current(lease, now(), "leased")
                        # Finish callbacks may be slow. Service all outstanding
                        # handshakes before entering one of them.
                        if job.done() and (
                            lease not in registered or len(registered) == len(leases)
                        ):
                            result = job.result()
                            if halt.is_set():
                                raise runner.Stopped("late cancellation")
                            finish(lease, result)
                            require(
                                db.history(lease.key)[-1]["state"] != "leased",
                                "missing disposition",
                            )
                            del pending[lease]
                    if not pending:
                        break
                    try:
                        lease, handle, reply = requests.get(timeout=0.05)
                    except queue.Empty:
                        continue
                    try:
                        db.started(lease, handle, now())
                        if halt.is_set() or now() > sample.valid_until:
                            raise runner.Stopped("dispatch expired or cancelled")
                        db.dispatch(lease, handle, now())
                        registered.add(lease)
                    except BaseException as exc:
                        reply.set_exception(exc)
                        raise
                    reply.set_result(True)
            finally:
                halt.set()
                while not requests.empty():
                    _, _, waiter = requests.get_nowait()
                    waiter.cancel()
        return len(leases)
    except BaseException:
        for lease in leases:
            if db.history(lease.key)[-1]["state"] == "leased" and now() < lease.expires:
                db.failure(
                    lease, "unknown-effect", "group interrupted before reconciliation", now()
                )
        raise
    finally:
        for sig, handler in previous.items():
            signal.signal(sig, handler)
