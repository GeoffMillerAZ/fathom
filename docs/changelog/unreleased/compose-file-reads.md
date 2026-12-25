### Added

- `fathom-lang links` gives a `reads` edge for each file a Compose file reads: `env_file`, `label_file`, the `file` of a config or secret, and the source of a bind mount. An absent required file reads `missing`.
