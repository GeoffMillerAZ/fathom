package fathom.verdict

import rego.v1

assess(violations, _) := {"verdict": "fail", "reason": violations[0]} if {
	count(violations) > 0
}

assess(violations, reason) := {"verdict": "unknown", "reason": reason} if {
	count(violations) == 0
}

message(result) := sprintf("%s:%s", [result.verdict, result.reason])
