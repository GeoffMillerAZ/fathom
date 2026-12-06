import unittest
from seed_context import stratified_draw

class StratifiedDrawTest(unittest.TestCase):
    def test_preserves_available_groups_and_redistributes(self):
        sources = {"a": iter((1,)), "b": iter((2, 3, 4)), "c": iter((5, 6))}
        self.assertEqual(list(stratified_draw(sources, 2, 6)), [
            ("a", 1), ("b", 2), ("b", 3), ("c", 5), ("c", 6), ("b", 4)])

    def test_real_shortage_remains_explicit(self):
        with self.assertRaisesRegex(ValueError, "native supply 3 below pooled floor 4"):
            list(stratified_draw({"a": iter((1,)), "b": iter((2, 3))}, 2, 4))

if __name__ == "__main__":
    unittest.main()
