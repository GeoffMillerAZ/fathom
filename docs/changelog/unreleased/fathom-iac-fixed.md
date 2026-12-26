### Fixed

- CloudFormation reviews no longer infer complete coverage from empty resource reads.
- IaC inventory and facts no longer report a wrong provider address or managed resources for a lone override file, and policy documents given by reference and unresolved Bazel download rules are now reported as gaps.
- Attribute values no longer disclose whole lists or misread list defaults and ignored index steps, remote kustomization sources are read correctly and a Kubernetes selector over two copies reads `ambiguous`.
