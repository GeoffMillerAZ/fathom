### Added

- The dependency reader (`pkg/lang/deps`) reads Rust (`.rs`) files through an exact core: plain `mod` children,
  `use` and code paths through the module tree, workspace members, path dependencies and crates.io pins from
  `Cargo.lock`, and the default build script. Every other construct, including macros outside a closed list,
  globs, embeds and the standard library crates, is reported as an unknown. Rust is unmeasured, so its files read
  complete only with `TrustUnmeasured("rust")`.
