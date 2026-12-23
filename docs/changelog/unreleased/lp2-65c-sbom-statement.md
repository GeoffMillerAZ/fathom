### Added

- `fathom-lang sbom -statement` wraps the CycloneDX document in an unsigned in-toto v1 Statement. Its subjects are the files the tree read, each with its SHA-256, and its predicate is the unchanged document. It refuses with a named reason and prints nothing when no file was read or when the credential check withholds a subject path. The output is not signed.
