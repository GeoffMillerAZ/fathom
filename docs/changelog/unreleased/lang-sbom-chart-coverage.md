### Fixed

- `fathom-lang sbom` now applies Helm dependency coverage only to a declared chart in `Chart.yaml`. Values and templates keep their coverage warnings even when they supply observed components.
