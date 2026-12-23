### Added

- `fathom-lang review -catalog FILE` (experimental) forecasts whether a changed CloudFormation property replaces its resource, from a catalog you built. `hazards.replacements` is always present, and every changed property reads `unknown` without a catalog. It finds 76 of the 715 replacements `cdk diff` reports on the measured record, under its bar of 0.80.
