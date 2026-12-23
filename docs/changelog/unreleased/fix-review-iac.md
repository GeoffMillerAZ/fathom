### Fixed

- A policy document given by reference now reads as a `document` gap on `aws_ssoadmin_permission_set_inline_policy`, `policy_document` resources that hold IAM statements and the `aws_organizations_*policy` `content` attribute.
- A `Ref` or other intrinsic in a CloudFormation policy property such as `RepositoryPolicyText`, `ResourcePolicy` or `InlinePolicy` now reads as a `document` gap with reason `reference`.
- A Bazel call through a name that a nested or repeated assignment may bind to a download rule now gives an unresolved entry instead of nothing.
- Inventory now lists one helm-chart entry for each `helmChartInflationGenerator` item of a kustomization.
- A kustomization source written as `user@host:path` is now remote: its text is withheld and inventory lists it as `kustomize-remote`.
- A Kubernetes selector no longer links one of two copies of an object when only one copy's labels match. It now reports `ambiguous`.
