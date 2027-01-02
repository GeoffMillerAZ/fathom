import copy
import unittest

from python_units import compare


class TestProjectComparison(unittest.TestCase):
    def test_assignment_and_edge_mutations(self):
        a, b = "python-project:a", "python-project:b"
        units = {a: ".", b: "sub"}
        owners = {"one.py": a, "sub/two.py": b}
        rows = [
            {"path": "one.py", "complete": True, "edges": []},
            {"path": "sub/two.py", "complete": False, "edges": [
                {"kind": "import", "resolution": "file", "to": "one.py"},
                {"kind": "import", "resolution": "unknown", "to": ""},
            ]},
        ]
        doc = {
            "units": [
                {"id": a, "kind": "python-project", "key": "a", "dir": ".", "members": ["one.py"]},
                {"id": b, "kind": "python-project", "key": "b", "dir": "sub", "members": ["sub/two.py"]},
            ],
            "edges": [{"from": b, "to": a, "kind": "import", "file_edges": 1, "member_files": 1}],
            "unresolved": [{"unit": b, "kind": "import", "file_edges": 1, "member_files": 1}],
            "internal": [],
            "skipped": [],
            "dependents": {"of": a, "units": [b], "complete": False, "incomplete_units": 1},
        }
        self.assertEqual(compare(doc, units, owners, rows), [1, 0, 1])
        for name, mutate in {
            "wrong unit": lambda d: d["units"][0].update(members=["sub/two.py"]),
            "double count": lambda d: d["edges"][0].update(file_edges=2),
            "wrong file count": lambda d: d["edges"][0].update(member_files=2),
            "reversed": lambda d: d["edges"][0].update({"from": a, "to": b}),
            "missing dependent": lambda d: d["dependents"].update(units=[]),
            "false complete": lambda d: d["dependents"].update(complete=True),
            "unknown dropped": lambda d: d["unresolved"].clear(),
        }.items():
            with self.subTest(name=name), self.assertRaises(AssertionError):
                changed = copy.deepcopy(doc)
                mutate(changed)
                compare(changed, units, owners, rows)


if __name__ == "__main__":
    unittest.main()
