"""A private, coordinator-written record of one frozen matrix and its attempts.

Claims are transactions. Missing workers reserve their slot until reconciliation.
Workers never open this file. The coordinator validates the evidence files and
Kit reports before submitting their identities here.
"""

import hashlib
import json
import re
import secrets
import sqlite3
from contextlib import contextmanager
from dataclasses import asdict, dataclass


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def sha(value, size=64):
    return (
        isinstance(value, str) and re.fullmatch(f"[0-9a-f]{{{size}}}", value) and int(value, 16) > 0
    )


def identity(value):
    """Coordinator labels are canonical. Model eligibility is checked separately."""
    return type(value) is str and re.fullmatch(r"[a-z0-9][a-z0-9._-]{0,127}", value) is not None


def encode(data):
    return json.dumps(data, sort_keys=True, separators=(",", ":"), allow_nan=False)


@dataclass(frozen=True)
class Lease:
    key: str
    owner: str
    ticket: str
    attempt: int
    expires: int


@dataclass(frozen=True)
class Proof:
    tree: str
    oracle: str
    reader: str
    downstream: str
    receipt: str
    tests: int
    clean: bool
    negatives: bool
    heldout: bool

    def fingerprint(self):
        return hashlib.sha256(encode(asdict(self)).encode()).hexdigest()


@dataclass(frozen=True)
class Review:
    actor: str
    tree: str
    evidence: str
    attempt: int
    accepted: bool
    log: str
    # The same evidence can cover several cells on the same attempt.
    # Bind a decision to one specific assignment, including across restarts.
    ticket: str


@dataclass(frozen=True)
class Publication:
    tree: str
    remote: str
    gate: str
    validated: bool
    verified: bool


class Journal:
    def __init__(self, path, rev, scope, attempts, *, existing=False):
        require(
            sha(rev, 40) and sha(scope) and type(attempts) is int and 1 <= attempts <= 3,
            "need a bounded, versioned assignment",
        )
        self.rev, self.attempts = rev, attempts
        identity = encode(dict(revision=rev, scope=scope, tries=attempts, schema=1))
        if existing:
            require(
                path.is_file() and not path.is_symlink() and path.stat().st_size > 0,
                "missing journal, recover the existing queue",
            )
            self.db = sqlite3.connect(path.resolve().as_uri() + "?mode=rw", uri=True, timeout=5)
            self.db.row_factory = sqlite3.Row
            try:
                schema = {
                    row[0]
                    for row in self.db.execute("SELECT name FROM sqlite_master WHERE type='table'")
                }
                require(
                    {"meta", "jobs", "events", "workers"}.issubset(schema), "incomplete journal"
                )
                row = self.db.execute("SELECT body FROM meta WHERE id=1").fetchone()
                require(row and row[0] == identity, "different snapshot, policy or retry bound")
            except BaseException:
                self.close()
                raise
            return
        self.db = sqlite3.connect(path, timeout=5)
        self.db.row_factory = sqlite3.Row
        self.db.executescript("""
            CREATE TABLE IF NOT EXISTS meta(id INTEGER PRIMARY KEY CHECK(id=1), body TEXT NOT NULL);
            CREATE TABLE IF NOT EXISTS jobs(
                key TEXT UNIQUE NOT NULL, state TEXT NOT NULL, attempt INT NOT NULL DEFAULT 0,
                owner TEXT, ticket TEXT, expires INTEGER, tree TEXT, evidence TEXT);
            CREATE TABLE IF NOT EXISTS events(
                seq INTEGER PRIMARY KEY, key TEXT NOT NULL, at INTEGER NOT NULL,
                state TEXT NOT NULL, body TEXT NOT NULL);
            CREATE TABLE IF NOT EXISTS workers(ticket TEXT PRIMARY KEY, body TEXT NOT NULL);
            CREATE INDEX IF NOT EXISTS by_job ON events(key,seq);
        """)
        with self.db:
            self.db.execute("INSERT OR IGNORE INTO meta(id,body) VALUES(1,?)", (identity,))
            actual = self.db.execute("SELECT body FROM meta WHERE id=1").fetchone()[0]
        if identity != actual:
            self.close()
            raise ValueError("different snapshot, policy or retry bound")

    def close(self):
        self.db.close()

    @contextmanager
    def write(self, now):
        require(type(now) is int and now >= 0, "missing coordinator clock")
        with self.db:
            self.db.execute("BEGIN IMMEDIATE")
            previous = self.db.execute("SELECT at FROM events ORDER BY seq DESC LIMIT 1").fetchone()
            require(previous is None or now >= previous[0], "clock moved backwards")
            yield

    def record(self, key, now, state, body):
        self.db.execute("UPDATE jobs SET state=? WHERE key=?", (state, key))
        self.db.execute(
            "INSERT INTO events(key,at,state,body) VALUES(?,?,?,?)", (key, now, state, encode(body))
        )

    def load(self, keys, now):
        seen = set()
        with self.write(now):
            for key in keys:
                require(
                    re.fullmatch(r"[a-z-]+/[a-z0-9][a-z0-9._-]*/[a-zA-Z0-9][a-zA-Z0-9._-]*", key)
                    and key not in seen,
                    "invalid or duplicate work item",
                )
                seen.add(key)
                cur = self.db.execute(
                    "INSERT OR IGNORE INTO jobs(key,state) VALUES(?,'queued')", (key,)
                )
                if cur.rowcount:
                    self.record(key, now, "queued", {})

    def claim(self, owner, now, ttl, capacity, *, expected=None):
        require(
            type(capacity) is int
            and 0 <= capacity <= 16
            and type(ttl) is int
            and ttl > 0
            and identity(owner),
            "invalid capacity, owner or duration",
        )
        with self.write(now):
            active = self.db.execute(
                "SELECT key,owner,expires,state FROM jobs WHERE "
                "state IN ('leased','cancelling','uncertain')"
            ).fetchall()
            for row in active:
                if row["state"] == "leased" and row["expires"] <= now:
                    self.record(row["key"], now, "uncertain", {"reason": "lease expired"})
            if len(active) >= capacity or any(row["owner"] == owner for row in active):
                return None
            row = self.db.execute(
                "SELECT key,attempt FROM jobs WHERE state='queued' ORDER BY rowid LIMIT 1"
            ).fetchone()
            if row is None:
                return None
            require(expected is None or expected == row["key"], "out-of-order claim")
            lease = Lease(row["key"], owner, secrets.token_hex(16), row["attempt"] + 1, now + ttl)
            self.db.execute(
                "UPDATE jobs SET owner=?, ticket=?, attempt=?, expires=?, tree=NULL, evidence=NULL "
                "WHERE key=?",
                (owner, lease.ticket, lease.attempt, lease.expires, lease.key),
            )
            self.record(lease.key, now, "leased", asdict(lease))
            return lease

    def job(self, key, *states):
        row = self.db.execute("SELECT * FROM jobs WHERE key=?", (key,)).fetchone()
        require(row is not None and row["state"] in states, "unexpected job state")
        return row

    def current(self, lease, now, *states):
        row = self.job(lease.key, *states)
        require(all(row[k] == v for k, v in asdict(lease).items()), "stale worker")
        require(row["state"] != "leased" or now < row["expires"], "lease expired")

    def cancel(self, key, now):
        with self.write(now):
            row = self.job(key, "queued", "leased", "review", "approved")
            self.record(key, now, "cancelling" if row["state"] == "leased" else "cancelled", {})

    def started(self, lease, handle, now):
        with self.write(now):
            self.current(lease, now, "leased")
            require(
                set(handle) == {"pgid", "start"}
                and type(handle["pgid"]) is int
                and handle["pgid"] > 1
                and handle["start"],
                "bad process identity",
            )
            self.db.execute("INSERT INTO workers VALUES(?,?)", (lease.ticket, encode(handle)))

    def dispatch(self, lease, handle, now):
        """Commit once before releasing a waiting process. Competes with cancel().

        A cancellation committed first prohibits release. Once dispatch commits
        the worker is considered in flight, even across a coordinator crash.
        """
        with self.write(now):
            self.current(lease, now, "leased")
            row = self.db.execute(
                "SELECT body FROM workers WHERE ticket=?", (lease.ticket,)
            ).fetchone()
            require(row is not None and row[0] == encode(handle), "unregistered process")
            # Additive to existing journals. Never reconstruct an old grant from a pid.
            self.db.execute(
                "CREATE TABLE IF NOT EXISTS dispatches(ticket TEXT PRIMARY KEY, at INTEGER NOT NULL)"
            )
            grant = self.db.execute(
                "INSERT OR IGNORE INTO dispatches VALUES(?,?)", (lease.ticket, now)
            )
            require(grant.rowcount == 1, "duplicate dispatch")

    def finished(self, lease):
        import runner

        row = self.db.execute("SELECT body FROM workers WHERE ticket=?", (lease.ticket,)).fetchone()
        if row is not None:
            require(runner.status(json.loads(row[0])) == "exited", "process exit unverified")

    def reconcile(self, lease, outcome, why, now):
        with self.write(now):
            self.current(lease, now, "uncertain", "cancelling")
            self.finished(lease)
            require(
                outcome in ("cancelled", "blocked", "retry") and why.strip(),
                "unrecorded resolution",
            )
            if self.job(lease.key, "uncertain", "cancelling")["state"] == "cancelling":
                require(outcome == "cancelled", "cancellation cannot retry")
            if outcome == "retry":
                outcome = "queued" if lease.attempt < self.attempts else "blocked"
            self.record(lease.key, now, outcome, {"reason": why})

    def failure(self, lease, signal, detail, now):
        with self.write(now):
            self.current(lease, now, "leased")
            require(signal and detail.strip(), "missing cause")
            disposition = "blocked"
            if signal == "transient" and lease.attempt < self.attempts:
                disposition = "queued"
            elif signal in ("timeout", "unknown-effect"):
                disposition = "uncertain"
            if disposition != "uncertain":
                self.finished(lease)
            self.record(lease.key, now, disposition, {"signal": signal, "reason": detail})

    def submit(self, lease, proof, now):
        with self.write(now):
            self.current(lease, now, "leased")
            self.finished(lease)
            require(
                sha(proof.tree, 40)
                and proof.tree != self.rev
                and type(proof.tests) is int
                and proof.tests > 0
                and all(x is True for x in (proof.clean, proof.negatives, proof.heldout))
                and all(
                    sha(h) for h in (proof.oracle, proof.reader, proof.downstream, proof.receipt)
                ),
                "incomplete proof",
            )
            self.db.execute(
                "UPDATE jobs SET tree=?,evidence=? WHERE key=?",
                (proof.tree, proof.fingerprint(), lease.key),
            )
            self.record(lease.key, now, "review", asdict(proof))

    def review(self, key, review, now):
        with self.write(now):
            row = self.job(key, "review")
            require(
                identity(review.actor)
                and review.ticket == row["ticket"]
                and type(review.attempt) is int
                and review.actor != row["owner"]
                and sha(review.log)
                and type(review.accepted) is bool
                and review.attempt == row["attempt"]
                and review.tree == row["tree"]
                and review.evidence == row["evidence"],
                "stale or missing review",
            )
            next_state = "queued" if row["attempt"] < self.attempts else "blocked"
            self.record(key, now, "approved" if review.accepted else next_state, asdict(review))

    def publish(self, key, proof, now):
        with self.write(now):
            row = self.job(key, "approved")
            require(
                row["tree"] == proof.tree == proof.remote
                and sha(proof.gate)
                and proof.validated is True
                and proof.verified is True,
                "missing integrated proof",
            )
            self.record(key, now, "integrated", asdict(proof))

    def counts(self):
        return dict(self.db.execute("SELECT state,count(*) FROM jobs GROUP BY state"))

    def history(self, key):
        return [
            dict(row)
            for row in self.db.execute("SELECT * FROM events WHERE key=? ORDER BY seq", (key,))
        ]

    def baseline(self, lease, outcome, log, now):
        with self.write(now):
            self.current(lease, now, "leased")
            self.finished(lease)
            if outcome == "missing-state" and sha(log):
                self.record(
                    lease.key,
                    now,
                    "blocked",
                    {"signal": outcome, "receipt": log, "ticket": lease.ticket},
                )
                return
            require(outcome in ("missed", "unmeasured") and sha(log), "unexpected preflight grade")
            self.record(
                lease.key,
                now,
                "needs_work",
                {"signal": outcome, "receipt": log, "ticket": lease.ticket},
            )
