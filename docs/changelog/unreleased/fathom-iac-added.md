### Added

- `fathom iac` manages local provider and CloudFormation catalogs that you build from files you fetched, and nothing is downloaded. With one installed, `symbol_context` and `review_diff` report unknown, missing, deprecated and replacement-forcing attributes.
- IaC resource reads and review results list the inputs read and unread, with reasons for unknowns.
- `review_diff` has an `iac` review dimension that reports unchecked coverage and why, for missing, incomplete or capped work.
