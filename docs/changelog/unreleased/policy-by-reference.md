### Fixed

- `fathom-lang resources -policies` no longer reads complete when a policy document is written by reference (a Terraform variable, local or data source read elsewhere, or a CloudFormation `Ref` or `GetAtt`) or when a SAM resource declares `Connectors`.
- A principal written as a literal is no longer lost when a second `principals` block of the same type is computed.
