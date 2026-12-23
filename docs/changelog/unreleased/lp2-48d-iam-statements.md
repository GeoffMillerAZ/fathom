### Added

- `fathom-lang resources -policies` (provisional) lists the IAM policy statements of JSON policy documents and CloudFormation or SAM templates: position, effect, action patterns, resource and principal classes, condition operators and condition keys in the `service:Name` form. No condition value is printed. `pkg/lang/iac` adds `ReadPolicyStatements`.
