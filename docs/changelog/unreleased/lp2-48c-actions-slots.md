### Added

- `fathom-lang` reads GitHub Actions `env` entries of workflows, jobs and steps, and `with` entries of steps, as facts.
  Each has a class: literal, secret-reference, expression or unknown. Secret names are printed. No other value text is.
