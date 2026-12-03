### Added

- The dependency reader (`pkg/lang/deps`) reads Rust (`.rs`) files through an exact core: plain `mod` children,
  `use` and code paths through the module tree, workspace members a package lists as dependencies, path
  dependencies and crates.io pins from `Cargo.lock`, and the default build script. The sysroot crates `std`,
  `core`, `alloc`, `proc_macro` and `test` read as `runtime` edges (`rust:std`) against a list pinned to rustc
  1.98.1, unless a dependency key, member, `extern crate` rename or binding in scope takes the name; the
  dependency-edge schema admits those five targets for `rust` files and Go's inventory for `go` files only. Every other
  construct, including macros outside a closed list, macros in attribute values, globs and embeds, is reported as
  an unknown. Rust is unmeasured, so its files read complete only with `TrustUnmeasured("rust")`.
