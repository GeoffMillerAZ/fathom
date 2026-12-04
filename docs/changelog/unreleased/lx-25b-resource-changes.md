### Added

- `iac.DiffResources` compares two resource reads by declaration address, attribute class and written instance kind. Incomplete reads and conflicting CloudFormation source snapshots leave affected changes unknown. Matching snapshots support IF-C4 spelling comparison.
