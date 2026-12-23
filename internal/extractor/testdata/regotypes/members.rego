package members

import future.keywords.in

roles[r] {
	some r in input.resource_changes
	r.type in {"aws_iam_role", "aws_iam_policy"}
}
