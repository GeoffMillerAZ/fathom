### Fixed

- `fathom-lang links` no longer reports a key of a `kubernetes.io/service-account-token` Secret as `undeclared`. The token controller writes its keys, so the check reads `unknown`.
