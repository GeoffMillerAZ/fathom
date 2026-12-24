package fathom.verdict

import rego.v1

# violations is an array or a set. Any other value gives no answer below, so the default keeps it from passing.
default assess(_, _) := {"verdict": "unknown", "reason": "invalid-violations"}

assess(violations, _) := {"verdict": "fail", "reason": reasons[0]} if {
	reasons := [v | some v in violations]
	count(reasons) > 0
}

assess(violations, reason) := {"verdict": "unknown", "reason": reason} if {
	count(violations) == 0
}

# assess_cited can also pass. records are the coverage records the policy rests on, and families are the families
# it cites. It passes only when there is no violation, each cited family has a record and every record is vouched.
# Give each argument as an array or set comprehension, so that a missing input is empty and not an undefined call.
default assess_cited(_, _, _, _) := {"verdict": "unknown", "reason": "invalid-violations"}

assess_cited(violations, _, _, _) := {"verdict": "fail", "reason": reasons[0]} if {
	reasons := [v | some v in violations]
	count(reasons) > 0
}

assess_cited(violations, families, records, _) := {"verdict": "pass", "reason": "cited-families-vouched"} if {
	count(violations) == 0
	vouched(families, records)
}

assess_cited(violations, families, records, reason) := {"verdict": "unknown", "reason": reason} if {
	count(violations) == 0
	not vouched(families, records)
}

vouched(families, records) if {
	count(families) > 0
	every family in families {
		some record in records
		record.family == family
	}
	every record in records {
		record.family in families
		record.state == "vouched"
	}
}

# A pass has no message, so a policy that denies with the message exits zero only on a pass.
message(result) := sprintf("%s:%s", [result.verdict, result.reason]) if {
	result.verdict != "pass"
}
