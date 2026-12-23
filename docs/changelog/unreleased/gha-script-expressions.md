### Added

- GitHub Actions extraction (provisional) classifies each `${{ }}` expression in a `run` script or an `actions/github-script` `script` input as untrusted, indirect, trusted or unknown, in `gha.script.expression` facts. `fathom-lang facts` includes them.
