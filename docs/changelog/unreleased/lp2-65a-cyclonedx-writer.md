### Added

- `pkg/lang/export` exports `WriteCycloneDX`, which writes the CycloneDX 1.6 document that `fathom-lang sbom` prints. A Go caller gets the same bytes from the same inputs. The `sbom` verb output is unchanged.
