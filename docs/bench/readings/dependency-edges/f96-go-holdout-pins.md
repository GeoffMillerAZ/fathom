# F96 Go dependency admission holdout pins

F96 names `pocketbase/pocketbase` release `v0.40.6` and `kubernetes/minikube` release `v1.39.0` before any reading. On 2026-12-06 UTC, the independent operator verified each tag with `git ls-remote --tags`, checked out the peeled commit, and checked root eligibility. Both pass; the sole `FiloSottile/age` fallback is not used.

Selection rule: every tracked regular file (mode `100644` or `100755`) whose path ends in the case-sensitive `.go` suffix. SHA-256 hashes the byte-sorted repository-relative selected paths, each followed by a NUL byte. Only the counts and digests are public.

| Repository | Release tag | Peeled commit | Selected files | Selection SHA-256 | Eligibility |
|---|---|---|---:|---|---|
| `pocketbase/pocketbase` | `v0.40.6` | `9d281ccaba65f2686eb7b0b614ccda72d1116a1b` | 461 | `a1cfcacbba3134a683e765cb4e677fb876cdccd0b4cdc8ef6fe8f530a4f7564c` | Pass: regular root `go.mod`, no root `replace`, no tracked workspace file, no root `vendor/`, clean pinned tree and not a prior Go admission subject |
| `kubernetes/minikube` | `v1.39.0` | `7a9f6a841470a207de8cf4bafcccee0969d8ba10` | 832 | `380a6a15ef40e79d110c80a5d3d143581be2f8844ab9357dafde1370bfe66d27` | Pass: regular root `go.mod`, no root `replace`, no tracked workspace file, no root `vendor/`, clean pinned tree and not a prior Go admission subject |

The population is 1,293 selected Go files. The machine-readable pins are `calibration/oracles/dep-coverage/f96_holdout_pins.json`. Dry preflight follows the controller's ACK of LAND-148; any reader run needs a separate release after its aggregate exclusion report is reviewed.
