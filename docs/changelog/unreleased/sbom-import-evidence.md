### Added

- `fathom-lang sbom` lists the language packages that source files import directly, one component per package URL without its subpath, with each import's path and line (provisional). An external import without a URL is counted by reason in `fathom:import-withheld` and makes the composition incomplete. A dependency file the reader did not finish is a coverage stop with its code. No transitive package is listed. `export.AddImportEvidence` adds the same components to a `BOM`.
