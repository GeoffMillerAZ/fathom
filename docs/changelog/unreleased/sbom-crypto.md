### Added

- `fathom-lang sbom -crypto` (provisional) adds CycloneDX `cryptographic-asset` components for the
  algorithms and key sizes that Go `crypto` and Python `hashlib`, `hmac` and `ssl` calls name, with their
  call sites. An algorithm that was not read is counted and never becomes a component.
  `pkg/lang/export` gains `AddCryptoComponents`, and `BOMOccurrence` gains `Offset`.
