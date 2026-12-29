# Terraform policy reference cardinality

On 2026-12-28, OpenTofu v1.13.13 evaluated a synthetic variable declared as `list(string)` with default `["one", "two"]`. `jsonencode({Resource = var.arn})` returned `{"Resource":["one","two"]}`. This independently demonstrates that the name `arn` does not establish singleton cardinality. No provider or network was used.

`TestTerraformPolicyReferencesDoNotAssumeCardinality` checks that whole `var.arn` and `local.name` resources report `resource reference-list`, while an explicit list element retains its reference class. It also confirms that `policy = var.x` and `policy = local.doc` on recognized AWS policy attributes already report `document reference` at this revision. The historical LP2-48e corpus reading predates this change. It replaced references with singleton markers, so its grade cannot establish cardinality. The corpus has not been regraded.
