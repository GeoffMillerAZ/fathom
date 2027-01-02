from collections import Counter
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("inventory", Path(__file__).with_name("public-refline-inventory.py"))
inventory = importlib.util.module_from_spec(spec)
spec.loader.exec_module(inventory)


class EmbeddedPositionsTest(unittest.TestCase):
    def test_embedded_reference_requires_its_written_target(self):
        for edge, name, right, wrong in [
            ("uses_variable", "env", "chart ${env:csv}", "chart $environment"),
            ("uses_variable", "env", "source: [[env]]", "env"),
            ("uses_variable", "env", "source: $env", "source: $other"),
            ("receiver", "pager", '    "receiver": "pager"', '    - name: pager'),
        ]:
            for line in (1, 2, 0):
                with self.subTest(edge=edge, line=line, right=right):
                    ref = {"edge": edge, "to": "config/" + name, "strategy": "", "line": line}
                    result = {"references": [ref], "incomplete": False}
                    counts = inventory.audit_file(result, [right, wrong], Counter())
                    self.assertEqual(counts["complete-files-with-located-references"], int(line == 1))


class ServiceSelectorPositionsTest(unittest.TestCase):
    def test_score_refuses_omitted_or_shifted_selector(self):
        owner = "service.Service/demo/web"
        reference = {"edge": "selects", "from": owner, "to": "app=web", "line": 5, "strategy": "label-selector"}
        expected = Counter({(owner, 5, "app=web"): 1})
        lines = ["apiVersion: v1", "kind: Service", "metadata: {name: web, namespace: demo}",
                 "spec:", "  selector:", "    app: web"]
        for name, refs, matched in [
            ("exact", [reference], True),
            ("removed", [], False),
            ("in-bounds wrong line", [{**reference, "line": 6}], False),
            ("duplicate", [reference, reference], False),
        ]:
            with self.subTest(name=name):
                counts = inventory.audit_file({"incomplete": False, "references": refs}, lines, expected)
                self.assertEqual(counts["complete-files-with-located-references"], int(matched))


if __name__ == "__main__":
    unittest.main()
