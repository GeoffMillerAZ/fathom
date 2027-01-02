import unittest
from dataclasses import replace

from pressure import Benchmark, Lane, Sample, admit


class CapacityTest(unittest.TestCase):
    def setUp(self):
        self.host = Sample(
            at=20,
            cores=10,
            load=3.3,
            free_memory=3900,
            swap_growth=0,
            free_work=40000,
            free_system=5000,
            gate_busy=False,
        )
        self.lane = Lane(
            maximum=2,
            cores_per_job=1,
            memory_per_job=400,
            scratch_per_job=800,
            system_per_job=300,
            reserve_memory=1500,
            reserve_system=2500,
            reserve_work=4000,
        )
        self.a = Benchmark(1, "a" * 64, 10, 10, 10, 0, 0, 0, 0, 0, "b" * 64)
        self.b = replace(self.a, workers=2, seconds=6, receipt="c" * 64)
        self.c = replace(self.a, receipt="d" * 64)
        self.d = replace(self.b, receipt="e" * 64)
        self.series = (self.a, self.b, self.c, self.d)

    def count(self, *results, host=None, lane=None, now=22, scope="a" * 64):
        return admit(host or self.host, lane or self.lane, now, results, scope=scope).workers

    def test_serial_without_a_fair_repeatable_quality_gain(self):
        self.assertEqual(self.count(), 1)
        self.assertEqual(self.count(self.a, self.b), 1)
        self.assertEqual(self.count(self.a, self.b, self.a, self.b), 1)
        self.assertEqual(self.count(*self.series), 2)
        self.assertEqual(self.count(*self.series, scope="f" * 64), 1)
        self.assertEqual(self.count(*self.series, scope=None), 1)
        for bad in [
            dict(receipt="b" * 64),
            dict(receipt="f" * 63),
            dict(receipt=False),
            dict(scope="b" * 64),
            dict(seconds=10),
            dict(replays=9),
            dict(passed=9),
            dict(wrong=1),
            dict(rejects=1),
            dict(retries=1),
            dict(tokens=1),
            dict(paid=1),
            dict(seconds=float("nan")),
            dict(workers=True),
        ]:
            trial = replace(self.d, **bad)
            with self.subTest(bad=bad):
                self.assertEqual(self.count(self.a, self.b, self.c, trial), 1)
        self.assertEqual(self.count(*self.series, lane=replace(self.lane, maximum=1)), 1)

    def test_pressure_and_unknowns_stop_admission(self):
        for en in [
            dict(at=45),
            dict(at=1),
            dict(cores=0),
            dict(load=14),
            dict(load=float("nan")),
            dict(free_work=4701),
            dict(free_memory=1700),
            dict(swap_growth=201),
            dict(free_system=2502),
            dict(free_system=None),
            dict(gate_busy=True),
        ]:
            with self.subTest(en=en):
                self.assertEqual(self.count(host=replace(self.host, **en)), 0)
        for field, val in [
            ("memory_per_job", 0),
            ("system_per_job", False),
            ("reserve_memory", -20),
            ("maximum", 5),
        ]:
            self.assertEqual(self.count(lane=replace(self.lane, **{field: val})), 0)
        self.assertEqual(self.count(*self.series, host=replace(self.host, free_memory=2070)), 1)
