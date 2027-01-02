"""Two small offline executables. Test parallel control without dispatching any model."""

import queue
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest.mock import patch

from journal import Journal
from pressure import Capacity
from snapshot import digest
from specialists import Command, run_group


class SpecialistTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.db = Journal(self.root / "state.sqlite", "1" * 40, "a" * 64, 2)
        self.addCleanup(self.db.close)
        self.keys = ["fact/one/unit", "fact/two/unit"]
        self.db.load(self.keys, int(time.time()))
        self.seen = []

    def admit(self):
        return Capacity(2, "test only", int(time.time()) + 10)

    def worker(self, lease, src):
        return Command((sys.executable, "-IBS", "-c", src), 5)

    def done(self, lease, process):
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual(process.stderr, b"")
        self.seen.append(process.stdout.decode().strip())
        self.db.baseline(lease, "unmeasured", digest(process.stdout), int(time.time()))

    def test_interleaving_is_real_and_process_identity_precedes_output(self):
        def command(lease):
            # Read-only visibility into a fixture journal verifies both launches before either exits.
            return self.worker(
                lease,
                """
import os,pathlib,sqlite3,time
con=sqlite3.connect("%s",uri=True)
assert con.execute("select count(*) from workers where ticket=?",("%s",)).fetchone()[0]==1
for i in range(150):
 if con.execute("select count(*) from workers").fetchone()[0]==2:break
 time.sleep(0.02)
else:raise SystemExit(1)
pathlib.Path("private").write_text("fixture")
print(os.getcwd())
"""
                % ((self.root / "state.sqlite").as_uri() + "?mode=ro", lease.ticket),
            )

        r = run_group(self.db, self.keys, command, self.done, self.admit, self.root, ttl=10)
        self.assertEqual(r, 2)
        self.assertEqual(len(set(self.seen)), 2)
        self.assertEqual(self.db.counts(), {"needs_work": 2})
        self.assertTrue(all(not Path(s).exists() for s in self.seen))

    def test_backpressure_consumes_no_attempt_or_checkout(self):
        def never(*args):
            self.fail("admission bypassed")

        self.assertEqual(
            run_group(
                self.db, self.keys, never, never, lambda: Capacity(0, "busy"), self.root, ttl=10
            ),
            0,
        )
        self.assertEqual(self.db.counts(), {"queued": 2})
        self.assertEqual(self.db.db.execute("select sum(attempt) from jobs").fetchone()[0], 0)

    def test_one_slot_and_peer_failure_never_launch_the_tail(self):
        def prepare(lease):
            raise OSError("scratch missing")

        with self.assertRaises(OSError):
            run_group(
                self.db,
                self.keys,
                prepare,
                self.done,
                lambda: Capacity(1, "bound", int(time.time()) + 10),
                self.root,
                ttl=10,
            )
        self.assertEqual(self.db.counts(), {"queued": 2})
        self.assertEqual(
            self.db.db.execute("select attempt from jobs order by rowid").fetchall()[1][0], 0
        )

    def test_persist_failure_holds_side_effects(self):
        marker = self.root / "marker"
        with (
            patch.object(self.db, "started", side_effect=OSError("journal full")),
            self.assertRaises(OSError),
        ):
            run_group(
                self.db,
                self.keys,
                lambda lease: self.worker(lease, "open(%r,'w').close()" % str(marker)),
                self.done,
                self.admit,
                self.root,
                ttl=10,
            )
        self.assertFalse(marker.exists())
        self.assertNotIn("needs_work", self.db.counts())

    def test_late_registration_during_shutdown_has_no_waiter(self):
        import runner
        import specialists

        lease = self.db.claim("late", int(time.time()), 20, 1)
        halted = threading.Event()

        def enqueue_then_stop(event):
            halted.set()

        mailbox = queue.Queue()
        mailbox.put = enqueue_then_stop
        with self.assertRaisesRegex(runner.Stopped, "cancel before registration"):
            specialists._child(
                lease, self.worker(lease, "raise SystemExit(1)"), self.root, halted, mailbox
            )

    def test_all_setup_precedes_worker_handshakes(self):
        import specialists

        calls = []

        def build(lease):
            calls.append(lease.key)
            return self.worker(lease, "print('ok')")

        original = specialists.ThreadPoolExecutor.submit

        def submit(pool, *args, **kwargs):
            self.assertEqual(calls, self.keys)
            return original(pool, *args, **kwargs)

        with patch.object(specialists.ThreadPoolExecutor, "submit", submit):
            self.assertEqual(
                run_group(self.db, self.keys, build, self.done, self.admit, self.root, ttl=10), 2
            )

    def test_new_pressure_blocks_second_reservation(self):
        answers = iter((self.admit(), Capacity(1, "growing workload", int(time.time()) + 10)))
        count = run_group(
            self.db,
            self.keys,
            lambda lease: self.worker(lease, "print('ok')"),
            self.done,
            lambda: next(answers),
            self.root,
            ttl=10,
        )
        self.assertEqual(count, 1)
        self.assertEqual(self.db.counts(), {"needs_work": 1, "queued": 1})

    def test_cancel_after_registration_blocks_authorization(self):
        marker = self.root / "marker"

        def registered_then_cancelled(lease, handle, now):
            started(lease, handle, now)
            self.db.cancel(lease.key, now)

        started = self.db.started
        from concurrent.futures import Future

        class DelayAfterSending(Future):
            def set_result(self, result):
                super().set_result(result)
                # Force the child to run before the coordinator polls SQLite again.
                for _ in range(50):
                    if marker.exists():
                        break
                    time.sleep(0.01)

        with (
            patch("specialists.Future", DelayAfterSending),
            patch.object(self.db, "started", registered_then_cancelled),
            self.assertRaises(ValueError),
        ):
            run_group(
                self.db,
                self.keys[:1],
                lambda lease: self.worker(lease, "open(%r,'w').close()" % str(marker)),
                self.done,
                self.admit,
                self.root,
                ttl=10,
            )
        self.assertFalse(marker.exists())
        self.assertEqual(self.db.counts(), {"cancelling": 1, "queued": 1})

    def test_dispatch_is_single_use_and_requires_a_registered_worker(self):
        lease = self.db.claim("fixture", int(time.time()), 45, 1)
        handle = dict(pgid=666666, start="ident")
        with self.assertRaises(ValueError):
            self.db.dispatch(lease, handle, int(time.time()))
        self.db.started(lease, handle, int(time.time()))
        with self.assertRaises(ValueError):
            self.db.dispatch(lease, dict(handle, start="elsewhere"), int(time.time()))
        self.db.dispatch(lease, handle, int(time.time()))
        with self.assertRaises(ValueError):
            self.db.dispatch(lease, handle, int(time.time()))

    def test_expired_sample_never_enters_setup(self):
        with patch("specialists.now", return_value=101):
            count = run_group(
                self.db,
                self.keys,
                self.fail,
                self.fail,
                lambda: Capacity(2, "old", 100),
                self.root,
                ttl=20,
            )
        self.assertEqual(count, 0)
        self.assertEqual(self.db.counts(), {"queued": 2})
