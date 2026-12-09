### Fixed

- Go typed loading no longer races inside the type checker. Two packages that use a lazily expanded generic type from a shared, already-checked dependency could be checked at the same moment (golang/go#81122). Packages are now type-checked one at a time within a load, and parsing stays parallel. Typed Go loading takes about 45 to 55% longer in wall time at 12 CPUs and 10 to 25% at 4, with CPU time unchanged. The serialization is removed when the toolchain pinned in `go.mod` carries the upstream fix.
