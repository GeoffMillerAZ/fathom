"""LX-74d FIX 2 control: B2 rejects an emitted record the door did not return.

Needs the verified Node, the LX-74a oracle directory and a candidate build of
_adapter/delta.go: set LX74D_NODE, LX74D_ORACLE and LX74D_ADAPTER."""
import base64
import copy
import json
import os
import subprocess
import unittest
from pathlib import Path

import lx74d_predict as P

HERE = Path(__file__).resolve().parent
NODE, ORACLE, ADAPTER = (os.environ.get(k) for k in ("LX74D_NODE", "LX74D_ORACLE", "LX74D_ADAPTER"))
OTHER = "v1:sha256:" + "ab" * 32


def run(binary, request):
    out = subprocess.run([binary], input=(json.dumps(request) + "\n").encode(), stdout=subprocess.PIPE, check=True).stdout
    return json.loads(out)


def native(source, path):
    request = json.dumps({"path": path, "source": base64.b64encode(source).decode()})
    out = subprocess.run([NODE, str(HERE / "lx74d-native.cjs"), ORACLE], input=(request + "\n").encode(),
                         stdout=subprocess.PIPE, check=True).stdout
    return json.loads(out)


@unittest.skipUnless(NODE and ORACLE and ADAPTER, "set LX74D_NODE, LX74D_ORACLE and LX74D_ADAPTER")
class RecordBinding(unittest.TestCase):
    PATH = "sample.md"

    def case(self, before, after, edits=()):
        raw = [before.encode(), after.encode()]
        request = {"id": 1, "path": self.PATH, "paths": [self.PATH, self.PATH],
                   "source": [base64.b64encode(x).decode() for x in raw]}
        if edits:
            request["author"] = [{"side": i, "start_byte": b, "op": op} for i, b, op in edits]
        out = run(ADAPTER, request)
        actual = json.loads(base64.b64decode(out["document"]))
        results = [json.loads(base64.b64decode(x)) for x in out["results"]]
        sides = P.apply_edits([native(x, self.PATH) for x in raw], [e for e in edits if e[2] != "view-writes"])
        want, _ = P.predict(self.PATH, sides)
        return want, actual, results, sides

    def test_authored_inputs_agree(self):
        text = "# A\n## Repeat\nold\n# B\n## Repeat\nsame\n"
        member, ancestor, internal = text.index("## Repeat"), text.index("# B"), text.index("# B")
        for edits, reason in ((((0, member, "inexact"),), "no-fingerprint"),
                              (((0, ancestor, "inexact"),), "unknown-identity"),
                              (((0, internal, "drop"),), "unknown-identity")):
            want, actual, results, sides = self.case(text, text.replace("old", "new"), edits)
            self.assertEqual(P.grade_document(want, actual, results, sides), [], edits)
            self.assertIn(reason, {r["reason"] for r in actual["residuals"]}, edits)

    def path_entry(self, actual, side):
        return next(e for e in actual["entries"] if "heading_path" in e["identity"] and e.get(side))

    def test_true_document_agrees(self):
        want, actual, results, sides = self.case("# A\n## Repeat\nold\n# B\n## Repeat\nsame\n",
                                                 "# A\n## Repeat\nnew\n# B\n## Repeat\nsame\n")
        self.assertEqual(P.grade_document(want, actual, results, sides), [])

    def test_changed_before_body_fingerprint_is_rejected(self):
        want, actual, results, sides = self.case("# A\n## Repeat\nold\n# B\n## Repeat\nsame\n",
                                                 "# A\n## Repeat\nnew\n# B\n## Repeat\nsame\n")
        mutant = copy.deepcopy(actual)
        record = self.path_entry(mutant, "before")["before"]
        self.assertNotEqual(record["body_fingerprint"], OTHER)
        record["body_fingerprint"] = OTHER
        self.assertNotEqual(P.grade_document(want, mutant, results, sides), [])

    def test_changed_unattested_field_is_rejected(self):
        want, actual, results, sides = self.case("# A\n## Repeat\nold\n# B\n## Repeat\nsame\n",
                                                 "# A\n## Repeat\nold\n# B\n## Repeat\nsame\n# C\n## Repeat\nadded\n")
        for field, value in (("signature_fingerprint", OTHER), ("key", "sample.Other"), ("tier", "other")):
            mutant = copy.deepcopy(actual)
            self.path_entry(mutant, "after")["after"][field] = value
            self.assertNotEqual(P.grade_document(want, mutant, results, sides), [], field)

    def test_record_from_another_occurrence_is_rejected(self):
        want, actual, results, sides = self.case("# A\n## Repeat\nold\n# B\n## Repeat\nsame\n",
                                                 "# A\n## Repeat\nnew\n# B\n## Repeat\nsame\n")
        mutant = copy.deepcopy(actual)
        entry = self.path_entry(mutant, "before")
        other = next(s for s in results[0]["symbols"] if s["name"] == "Repeat" and s["node"] != entry["before"]["node"])
        for field in ("body_fingerprint", "signature_fingerprint"):
            entry["before"][field] = other.get(field, "")
        self.assertNotEqual(P.grade_document(want, mutant, results, sides), [])


    def test_view_writing_its_input_is_rejected(self):
        # The adapter captures the door results before the view runs; a view
        # that wrote into an input symbol would emit a record the door never
        # returned.
        text = "# A\n## Repeat\nold\n# B\n## Repeat\nsame\n"
        member = text.index("## Repeat")
        want, actual, results, sides = self.case(text, text.replace("old", "new"), ((0, member, "view-writes"),))
        self.assertEqual(self.path_entry(actual, "before")["before"]["body_fingerprint"], OTHER)
        self.assertNotEqual(P.grade_document(want, actual, results, sides), [])

    def test_changed_document_fields_are_rejected(self):
        _, actual, _, _ = self.case("# A\n## Repeat\nold\n# B\n## Repeat\nsame\n",
                                    "# A\n## Repeat\nnew\n# B\n## Repeat\nsame\n")
        self.assertEqual(P.header_issues(actual, copy.deepcopy(actual)), [])
        for field, value in (("path", "other.md"), ("partial", not actual["partial"])):
            self.assertNotEqual(P.header_issues(dict(actual, **{field: value}), actual), [], field)


if __name__ == "__main__":
    unittest.main()
