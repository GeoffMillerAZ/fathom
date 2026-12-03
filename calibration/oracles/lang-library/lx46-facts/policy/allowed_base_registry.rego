package allowed_base_registry

import data.fathom.verdict
import rego.v1

result := verdict.assess([], "registry-evidence-ceiling")

deny contains verdict.message(result)
