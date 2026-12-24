package no_written_secret

import data.fathom.verdict
import rego.v1

violations := ["written-kubernetes-secret" |
	some file in input.resources
	some resource in file.result.resources
	resource.tool == "kubernetes"
	endswith(resource.type, "/Secret")
]

records := [record | some record in input.coverage]

result := verdict.assess_cited(violations, {"resources"}, records, "resource-coverage-not-vouched")

deny contains verdict.message(result)
