### Added

- `fathom-lang occurrences` (provisional) also reads Terraform and OpenTofu files. A dotted name such as `var.region`, `local.tags` or `module.net.vpc_id` lists the expressions that read it, and a reference to the whole object holding the name is listed as `unknown`.
