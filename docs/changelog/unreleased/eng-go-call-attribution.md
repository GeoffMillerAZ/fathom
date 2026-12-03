### Fixed

- B1: a Go parameter or local variable named like a same-file func or method is no longer recorded as a call or reference to that func.
- B2: a Go call through an explicit alias of a `/vN` (N of 2 or more) or `gopkg.in/x.vN` import is recorded under the package name (`semver.NewVersion`), not the version suffix (`v3.NewVersion`); a `/v0` or `/v1` last segment is a package directory and keeps its name (`v1.Now`).
