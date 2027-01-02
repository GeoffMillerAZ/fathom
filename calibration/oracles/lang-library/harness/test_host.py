import unittest
from pathlib import Path
from unittest.mock import patch
import tempfile
import fcntl

from host import darwin, busy, resource_limit
from pressure import Lane


class HostTest(unittest.TestCase):
    lane = Lane(2, 1, 400, 800, 300, 1500, 2500, 4000)
    stats = b"Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free:           153600.\nPages active:        370000.\n"
    swap = b"total = 512.00M  used = 81.00M  free = 431.00M  (encrypted)\n1\n"

    def test_normal(self):
        self.assertEqual(darwin(self.stats, self.swap), (2400, 84934656))
        for raw, reading in [
            (b"", self.swap),
            (self.stats, self.swap[:-2]),
            (self.stats, self.swap[:-2] + b"2\n"),
            (self.stats, self.swap.replace(b"M", b"G")),
        ]:
            with self.assertRaises(ValueError):
                darwin(raw, reading)

    def test_kernel_lease_survives_stale_label(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "gate.lock"
            with p.open("wb") as f:
                self.assertFalse(busy(p))
                fcntl.flock(f, fcntl.LOCK_EX)
                self.assertTrue(busy(p))
            self.assertFalse(busy(p))

    def test_refuse_incomplete_pressure_or_increasing_swap(self):
        with (
            tempfile.TemporaryDirectory() as d,
            patch("host.busy", return_value=False),
            patch("host.os.cpu_count", return_value=10),
            patch("host.os.getloadavg", return_value=(1, 2, 3)),
            patch("host.free", return_value=20000),
            patch("host.memory") as memory,
        ):
            for first, second, expected in [
                ((2500, 400), (2400, 400), 1),
                ((2500, 400), (2400, 401), 0),
                ((2100, 400), (1200, 350), 0),
            ]:
                memory.side_effect = [first, second]
                result = resource_limit(Path(d), self.lane, sleep=lambda _: None)
                self.assertEqual(result.workers, expected)
            memory.side_effect = PermissionError("unavailable")
            self.assertEqual(resource_limit(Path(d), self.lane, sleep=lambda _: None).workers, 0)
            memory.side_effect = [(2500, 400), (2400, 400)]
            with patch("host.busy", return_value=True):
                self.assertEqual(
                    resource_limit(Path(d), self.lane, sleep=lambda _: None).workers, 0
                )
