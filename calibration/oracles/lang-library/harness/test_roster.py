import unittest

from roster import classify, policy_result


class RosterTest(unittest.TestCase):
    def setUp(self):
        self.model = "gpt-6.3-astra"
        self.event = dict(
            host="codex",
            model=self.model,
            effort="xhigh",
            kind="spawn",
            session="isolated",
            decision="allow",
            codes=["allowed"],
            tier="deep",
            tool="collaborationspawn_agent",
            **{"class": "critic"},
        )

    def grade(self, events, out=None):
        return policy_result(events, "codex", self.model, "xhigh", "critic", out or {})

    def test_bind_identity_and_fail_closed_on_ambiguous_exit_zero(self):
        self.assertEqual(self.grade([self.event]), "deep")
        for case in (
            [],
            [self.event] * 2,
            [{**self.event, "host": "claude"}],
            [{**self.event, "session": "other"}],
            [{**self.event, "effort": "high"}],
            [{**self.event, "model": self.model + "-other"}],
            [{**self.event, "class": "worker"}],
            [{**self.event, "decision": "deny"}],
            [{**self.event, "codes": ["policy_invalid"]}],
        ):
            self.assertIsNone(self.grade(case))
        self.assertIsNone(
            self.grade([self.event], {"hookSpecificOutput": {"permissionDecision": "deny"}})
        )

    def test_cli_model_presence_does_not_authorize_alias_or_injected_argument(self):
        def trial(model):
            return classify("codex", model, "xhigh", "critic", None, None)

        for bad in ["--help", "astra", "gpt-6.3-astra\n", "gpt-6-astra[1m]", "gpt-6-astra;echo"]:
            self.assertIsNone(trial(bad))
        for bad in ["sonnet", "claude-sonnet", "claude-sonnet-5-6[1m]", "claude-opus-latest"]:
            self.assertIsNone(classify("claude", bad, "high", "critic", None, None))
