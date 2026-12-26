### Added

- `fathom-lang facts` prints one JSON policy input with facts, resources, inventory and dependency gaps, and a provenance header, with a Rego verdict helper in the guide (provisional). `review`, `sbom` and `closure` carry the same header.
- `facts` lists declared language and tool versions with a support grade, and inline checker suppressions without their reason text (provisional). It marks a JSON Kubernetes manifest it cannot classify as not covered.
