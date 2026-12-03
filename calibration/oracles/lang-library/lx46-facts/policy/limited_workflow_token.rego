package limited_workflow_token

import data.fathom.verdict
import rego.v1

allowed := scopes if {
	scopes := data.fathom_policy.allowed_workflow_write_scopes
	is_array(scopes)
	every scope in scopes {
		is_string(scope)
	}
}

permissions := [fact |
	some file in input.files
	file.dialect == "github-actions"
	some fact in object.get(file, "facts", [])
]

forbidden_grant(fact) if {
	fact.key in {"gha.workflow.permissions", "gha.job.permissions"}
	fact.value == "write-all"
}

forbidden_grant(fact) if {
	fact.value == "write"
	parts := split(fact.key, ".")
	count(parts) == 5
	parts[0] == "gha"
	parts[1] in {"workflow", "job"}
	parts[2] == "permissions"
	parts[4] == "grant"
	scopes := allowed
	not parts[3] in scopes
}

violations := ["written-workflow-write-grant" |
	some fact in permissions
	forbidden_grant(fact)
]

unknown_reason := "workflow-allowlist-unobserved" if {
	not is_array(allowed)
} else := "workflow-permissions-unresolved" if {
	some file in input.files
	some gap in object.get(file, "unresolved", [])
	gap.reason == "unsupported-permission-grant"
} else := "proof-of-absence-unavailable"

result := verdict.assess(violations, unknown_reason)

deny contains verdict.message(result)
