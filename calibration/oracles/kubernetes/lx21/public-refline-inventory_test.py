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
                    counts = inventory.audit_file(result, [right, wrong], Counter(), Counter())
                    self.assertEqual(counts["complete-files-with-located-references"], int(line == 1))


class DeclaredNameTest(unittest.TestCase):
    def test_name_owner_line_and_multiplicity_must_agree(self):
        ref = {"edge": "route-backend", "from": "x.HTTPRoute/shop", "to": "Service/api",
               "line": 5, "strategy": "entity-name"}
        expected = Counter({("x.HTTPRoute/shop", "route-backend", 5, "api"): 1})
        for change in ({}, {"from": "other"}, {"line": 6}, {"to": "Service/www"}, {"edge": "secret_ref"}):
            result = {"references": [{**ref, **change}], "facts": []}
            with self.subTest(change=change):
                self.assertEqual(inventory.declared_names(result) == expected, not change)
        self.assertNotEqual(inventory.declared_names({"references": [ref, ref], "facts": []}), expected)

    def test_port_and_unreadable_facts_have_no_public_reference(self):
        def fact(key, value, line):
            return {"entity": "owner", "key": "k8s.reference." + key, "line": line, "value": value}
        facts = [fact("spec.ports.0.targetPort.target.port", "web", 3),
                 fact("local.1.0.unavailable", "unreadable", 7),
                 fact("local.1.0", "service_account", 7)]
        names = inventory.declared_names({"references": [], "facts": facts})
        self.assertEqual(names, Counter({("owner", "target-port", 3, "web"): 1,
                                         ("owner", "service_account", 7, None): 1}))
        self.assertNotIn(("owner", "service_account", 7, None), inventory.declared_names(
            {"references": [], "facts": [{**facts[1], "value": "expression"}, facts[2]]}))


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
                counts = inventory.audit_file({"incomplete": False, "references": refs}, lines, expected, Counter())
                self.assertEqual(counts["complete-files-with-located-references"], int(matched))


if __name__ == "__main__":
    unittest.main()
