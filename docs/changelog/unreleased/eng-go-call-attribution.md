### Fixed

- B1: a Go parameter or local variable named like a same-file func or method is no longer recorded as a call or reference to that func.
- B2: a Go call through an explicit alias of a `/vN` or `gopkg.in/x.vN` import is recorded under the package name (`semver.NewVersion`), not the version suffix (`v3.NewVersion`).
