"""The coordinator owns this database. Worker reports are evidence, never commands."""

import tempfile
import unittest
from dataclasses import replace
from pathlib import Path

from journal import Journal, Proof, Publication, Review


class JournalTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.db = self.root / "jobs.sqlite"
        self.rev = "1" * 40
        self.scope = "2" * 64
        self.candidate = "3" * 40
        self.job = "fact/typescript/span"
        self.next = "fact/python/refline"
        self.j = Journal(self.db, self.rev, self.scope, 2)
        self.addCleanup(self.j.close)
        self.j.load([self.job, self.next], 1)
        self.proof = Proof(
            self.candidate, "4" * 64, "5" * 64, "6" * 64, "7" * 64, 2, True, True, True
        )
        self.pub = Publication(self.candidate, self.candidate, "8" * 64, True, True)

    def lease(self, owner="worker", now=10, capacity=1):
        return self.j.claim(owner, now, 30, capacity)

    def review(self, lease):
        return Review(
            "reviewer",
            self.candidate,
            self.proof.fingerprint(),
            lease.attempt,
            True,
            "9" * 64,
            lease.ticket,
        )

    def test_reopen_duplicate_batch_and_capacity(self):
        self.j.load([self.job, self.next], 2)
        self.assertEqual(self.j.counts(), {"queued": 2})
        with self.assertRaises(ValueError):
            self.j.load(["fact/go/read", self.next, self.next], 3)
        self.assertEqual(self.j.counts(), {"queued": 2})
        first = self.lease()
        self.assertEqual(first.key, self.job)
        another = Journal(self.db, self.rev, self.scope, 2)
        self.addCleanup(another.close)
        self.assertIsNone(another.claim("other", 11, 5, 1))
        self.assertIsNone(another.claim("worker", 11, 5, 2))
        second = another.claim("other", 11, 5, 2)
        self.assertEqual(second.key, self.next)
        self.assertNotEqual(first.ticket, second.ticket)
        with self.assertRaises(ValueError):
            Journal(self.db, "c" * 40, self.scope, 2)
        with self.assertRaises(ValueError):
            Journal(self.db, self.rev, "d" * 64, 2)

    def test_hard_stop_before_more_work_and_forged_lease(self):
        self.assertIsNone(self.lease(capacity=0))
        a = self.lease()
        for forged in (
            replace(a, owner="other"),
            replace(a, key=self.next),
            replace(a, ticket="bad"),
            replace(a, attempt=2),
            replace(a, expires=300),
        ):
            with self.assertRaises(ValueError):
                self.j.submit(forged, self.proof, 11)
        self.j.cancel(a.key, 12)
        with self.assertRaises(ValueError):
            self.j.submit(a, self.proof, 13)
        self.assertIsNone(self.lease("other", 14))
        self.j.reconcile(a, "cancelled", "local process ended", 15)
        self.assertEqual(self.lease("other", 16).key, self.next)

    def test_timeout_never_overlaps_or_accepts_late_result(self):
        a = self.lease()
        self.assertIsNone(self.lease("other", 40))
        self.assertEqual(self.j.counts(), {"uncertain": 1, "queued": 1})
        with self.assertRaises(ValueError):
            self.j.submit(a, self.proof, 41)
        self.j.reconcile(a, "retry", "worker confirmed stopped", 42)
        b = self.lease(now=43)
        self.assertEqual(b.attempt, 2)
        self.assertNotEqual(b.ticket, a.ticket)
        with self.assertRaises(ValueError):
            self.j.submit(a, self.proof, 44)
        self.j.failure(b, "transient", "connection closed", 45)
        self.assertEqual(self.j.counts(), {"blocked": 1, "queued": 1})

    def test_negative_exits_and_missing_evidence_are_not_proof(self):
        a = self.lease()
        for field, value in (
            ("tests", 0),
            ("tests", True),
            ("clean", False),
            ("heldout", False),
            ("negatives", False),
            ("oracle", ""),
            ("reader", ""),
            ("downstream", ""),
            ("tree", ""),
            ("tree", self.rev),
        ):
            with self.assertRaises(ValueError):
                self.j.submit(a, replace(self.proof, **{field: value}), 11)
        self.j.failure(a, "unknown", "cell-grade exit 2", 12)
        self.assertEqual(self.j.counts(), {"blocked": 1, "queued": 1})
        self.assertIn("cell-grade exit 2", str(self.j.history(self.job)))

    def test_review_of_a_shared_tree_cannot_approve_another_job(self):
        left = self.lease()
        self.j.submit(left, self.proof, 11)
        right = self.lease("other", 12)
        self.j.submit(right, self.proof, 13)
        # Both jobs use one real combined diff, test stream and receipt.
        self.j.review(left.key, self.review(left), 14)
        with self.assertRaises(ValueError):
            self.j.review(right.key, self.review(left), 15)
        self.assertEqual(self.j.counts(), {"approved": 1, "review": 1})
        self.j.review(right.key, self.review(right), 16)

    def test_review_cannot_cross_recreated_assignment(self):
        original = self.lease()
        self.j.submit(original, self.proof, 11)
        twin = Journal(self.root / "other.sqlite", self.rev, self.scope, 2)
        self.addCleanup(twin.close)
        twin.load([self.job], 9)
        other = twin.claim(original.owner, 10, 30, 1)
        twin.submit(other, self.proof, 11)
        with self.assertRaises(ValueError):
            twin.review(other.key, self.review(original), 12)
        twin.review(other.key, self.review(other), 13)

    def test_reviewer_identity_and_attempt_are_exact(self):
        job = self.lease()
        self.j.submit(job, self.proof, 11)
        for field, alias in (("actor", job.owner + " "), ("actor", "WORKER"), ("attempt", True)):
            with self.subTest(field=field, alias=alias), self.assertRaises(ValueError):
                self.j.review(job.key, replace(self.review(job), **{field: alias}), 12)

    def test_malformed_owner_cannot_duplicate_identity(self):
        self.lease()
        for bad in (" worker", "WORKER", "worker ", "worker\x00", "worker\n"):
            with self.subTest(owner=bad), self.assertRaises(ValueError):
                self.j.claim(bad, 11, 5, 2)

    def test_review_reject_and_fresh_proof(self):
        a = self.lease()
        self.j.submit(a, self.proof, 11)
        audit = self.review(a)
        for field, value in (
            ("actor", a.owner),
            ("tree", self.rev),
            ("evidence", "f" * 64),
            ("attempt", 2),
            ("log", ""),
            ("accepted", None),
        ):
            with self.assertRaises(ValueError):
                self.j.review(a.key, replace(audit, **{field: value}), 12)
        self.j.review(a.key, replace(audit, accepted=False), 13)
        b = self.lease(now=14)
        self.assertEqual(b.key, a.key)
        self.j.submit(b, self.proof, 15)
        with self.assertRaises(ValueError):
            self.j.review(b.key, audit, 16)
        self.assertEqual(self.j.counts(), {"review": 1, "queued": 1})

    def test_publication_requires_integrated_replay_and_remote_tip(self):
        a = self.lease()
        self.j.submit(a, self.proof, 11)
        with self.assertRaises(ValueError):
            self.j.publish(a.key, self.pub, 12)
        self.j.review(a.key, self.review(a), 13)
        for field, value in (
            ("tree", self.rev),
            ("remote", self.rev),
            ("gate", ""),
            ("validated", False),
            ("verified", False),
        ):
            with self.assertRaises(ValueError):
                self.j.publish(a.key, replace(self.pub, **{field: value}), 14)
        self.j.publish(a.key, self.pub, 15)
        self.assertEqual(self.j.counts(), {"integrated": 1, "queued": 1})
        self.assertEqual(len(self.j.history(a.key)), 5)

    def test_calibration_is_not_production_acceptance(self):
        a = self.lease()
        for name in ("accepted", "passed", "failed"):
            with self.assertRaises(ValueError):
                self.j.baseline(a, name, "2" * 64, 11)
        self.j.baseline(a, "unmeasured", "2" * 64, 11)
        self.assertEqual(self.j.counts(), {"needs_work": 1, "queued": 1})
        self.assertEqual(self.lease(now=12).key, self.next)

    def test_uncertain_lease_retains_process_identity_across_restart(self):
        import unittest.mock

        lease = self.lease()
        handle = dict(pgid=24680, start="Sat Jan 2 00:10:15 2027")
        self.j.started(lease, handle, 11)
        self.j.failure(lease, "timeout", "lost coordinator", 12)
        second = Journal(self.db, self.rev, self.scope, 2)
        self.addCleanup(second.close)
        for state in ("active", "changed", "unknown"):
            with unittest.mock.patch("runner.status", return_value=state):
                with self.assertRaises(ValueError):
                    second.reconcile(lease, "retry", "no side effects", 13)
        with unittest.mock.patch("runner.status", return_value="exited"):
            second.reconcile(lease, "retry", "no side effects", 14)
        self.assertEqual(second.counts(), {"queued": 2})
