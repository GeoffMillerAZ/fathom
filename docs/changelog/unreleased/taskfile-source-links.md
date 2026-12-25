### Added

- `fathom-lang links` now says which files a Taskfile task reads, with the `reads` edge: each file its `sources` match and each `dotenv` file. `closure -reverse -kinds links` then names the Taskfile for a changed source. An entry that cannot be decided reads `unknown` with its reason.
