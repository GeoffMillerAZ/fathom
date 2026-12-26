### Added

- `fathom-lang resources` and `pkg/lang/iac` read what Terraform, OpenTofu, CloudFormation, SAM, Pulumi YAML and Kubernetes declare, with a class per attribute. Values print only under `-values` and secrets never do.
- `resources -policies` lists IAM policy statements from JSON, CloudFormation and Terraform (provisional). A policy it sees only by reference reads incomplete.
- `resources` can also read Terraform blocks without values with `-declarations` and compare two reads with `iac.DiffResources`. Reads list the inputs they could not read and why, and `-values` also prints Kubernetes scaling bounds.
