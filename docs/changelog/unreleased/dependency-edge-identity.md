### Fixed

- The dependency edge CUE schema now rejects external edges missing both a package URL and a reason for withholding it. Regenerate older outputs that omit both fields before validating them.
