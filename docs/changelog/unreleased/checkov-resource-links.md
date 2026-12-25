### Added

- `fathom-lang links` has an experimental `checkov-resource` family that joins each custom Checkov check to the Terraform resource and data blocks it examines. A check that cannot be decided reads `unknown` with a reason, and a check that matches no block reads `unmatched`. A check of provider blocks reads `provider` and names the provider. A Python type list bound once at module level of the same file is read.
- `extract` reports the conditions of a YAML graph check as `condition` references.
