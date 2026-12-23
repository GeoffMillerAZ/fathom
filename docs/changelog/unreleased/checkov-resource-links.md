### Added

- `fathom-lang links` has an experimental `checkov-resource` family that joins each custom Checkov check to the Terraform resource and data blocks it examines. A check that cannot be decided reads `unknown` with a reason, and a check that matches no block reads `unmatched`. It missed its bar: too many checks read unknown.
- `extract` reports the conditions of a YAML graph check as `condition` references.
