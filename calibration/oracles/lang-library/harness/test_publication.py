import unittest
from unittest.mock import patch

from publication import observe, verified_count
from snapshot import digest


class PublicationTest(unittest.TestCase):
    def setUp(self):
        self.rev = "9" * 40
        self.ref = "refs/heads/example"
        self.gate = "a" * 64
        self.summary = "8 tasks total; 6 claimed: 6 verified, 0 failing"
        self.log = ("\n".join((self.summary, "Matched remote example " + self.rev)) + "\n").encode()
        self.remote = (self.rev + "\t" + self.ref + "\n").encode()
        self.rows = [self.rev, self.rev]

    def record(self, *, ref=None, status=0, log=None):
        def read(*args, **kwargs):
            if args[:2] == ("git", "ls-remote"):
                self.assertEqual(args[2:], ("--refs", "--exit-code", "origin", self.ref))
                return self.remote
            if args[:2] == ("git", "symbolic-ref"):
                return (self.ref + "\n").encode()
            self.assertEqual(
                args,
                (
                    "bin/fathom",
                    "gate",
                    "receipt",
                    "check",
                    "--tree",
                    self.rev,
                    "--command",
                    "validate",
                ),
            )
            return (self.gate + "\n").encode()

        with (
            patch("publication.clean_head", side_effect=self.rows),
            patch("publication.command", side_effect=read),
        ):
            return observe(self.rev, ref or self.ref, status, self.log if log is None else log)

    def test_fetch_the_pushed_tip_and_verify_the_local_gate(self):
        observation = self.record()
        self.assertEqual(observation.proof.remote, self.rev)
        self.assertEqual(observation.proof.gate, self.gate)
        self.assertEqual(observation.claimed, 6)
        self.assertEqual(observation.log, digest(self.log))

    def test_stale_review_receipt_and_different_remote_refuse(self):
        for case in [
            dict(status=1),
            dict(status=False),
            dict(ref="refs/heads/elsewhere"),
            dict(log=self.log.splitlines()[0]),
            dict(log=b"pre-push: validate skipped\n" + self.log),
            dict(log=b"fathom verify: operational error (fail-open)\n" + self.log),
            dict(log=self.log + self.log),
            dict(log=self.log.replace(b"6 verified", b"5 verified")),
        ]:
            with self.subTest(case=case), self.assertRaises(ValueError):
                self.record(**case)
        self.rows = [self.rev, "a" * 40]
        with self.assertRaises(ValueError):
            self.record()
        self.rows = [self.rev, self.rev]
        self.gate = "missing"
        with self.assertRaises(ValueError):
            self.record()
        self.gate = "a" * 64
        for wire in [
            self.remote + self.remote,
            self.remote.replace(b"9", b"8"),
            b"",
            self.remote.replace(b"example", b"changed"),
        ]:
            self.remote = wire
            with self.assertRaises(ValueError):
                self.record()

    def test_negative_partial_or_no_claims_cannot_authorize(self):
        for line in [
            "6 tasks total; 0 claimed: 0 verified, 0 failing",
            "1 tasks total; 2 claimed: 2 verified, 0 failing",
            "2 tasks total; 2 claimed: 1 verified, 1 failing",
            self.summary + "\n" + self.summary,
        ]:
            with self.assertRaises(ValueError):
                verified_count(line.encode())
