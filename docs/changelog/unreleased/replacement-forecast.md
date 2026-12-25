### Added

- `fathom-lang review -catalog FILE` (experimental) forecasts whether a changed CloudFormation property replaces its resource, from a catalog you built. `hazards.replacements` is always present, and every changed property reads `unknown` without a catalog.
- `fathom-lang catalog import -region` takes `-spec FILE`, the CloudFormation resource specification. Where it and the registry schemas differ on replacement the stricter one stands. `in-place` needs both, else the row reads `one-source-only`.
