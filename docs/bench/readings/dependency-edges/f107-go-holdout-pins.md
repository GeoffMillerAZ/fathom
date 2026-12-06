# F107 Go admission holdout pins

The independent operator froze the two F107-R2 primary releases on 2026-12-06 UTC before any reader run. Each release tag was verified with `git ls-remote --tags` and checked out at its peeled commit. Both passed eligibility, so the reserved fallback was not visited.

Select every tracked regular file (mode `100644` or `100755`) whose path ends in case-sensitive `.go`. SHA-256 hashes byte-sorted repository-relative selected paths, each followed by a NUL byte. Membership lists stay private.

| Repository | Release | Peeled commit | Selected files | Selection SHA-256 | Eligibility |
|---|---|---|---:|---|---|
| `coredns/coredns` | `v1.15.0` | `a6fde3fe339c6ec848447e11cc9796be8c97b4e0` | 763 | `e21a16f914b13bd100c0168287028f43acc7a6897d7be7cffd5a201137eb933c` | Pass: regular root `go.mod`, no root `replace`, no tracked `go.work`, no root `vendor/`, clean pinned tree, at least 100 selected files |
| `gogs/gogs` | `v0.14.4` | `ee8f68306c6b8631fb9c3bb9753331affb8b8af4` | 283 | `be402250f32ccdf74101deadbaad64a5822ec0f9ba62e3e5b654940a12dcb1fa` | Pass: regular root `go.mod`, no root `replace`, no tracked `go.work`, no root `vendor/`, clean pinned tree, at least 100 selected files |

Combined selected files: 1,046, above the 300-file minimum. The machine-readable pins are `calibration/oracles/dep-coverage/f107_holdout_pins.json`. This record contains only F4 public metadata; native, reader and per-file evidence remain in the isolated operator workspace.
