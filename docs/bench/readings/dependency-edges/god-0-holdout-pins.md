# GOD-0 Go holdout custody

**Selection verdict:** Caddy and etcd are the first two candidates in the ordered list that pass every G1 check. Their 1,489 selected files exceed the 300-file minimum. The primary native oracle collected truth for 885 files in the combined pool. This is a collection attestation, not a reader measurement or admission result.

Selection date: 2026-12-01. The custodian made no Go reader changes. The pool is separate from the COV-M3 development corpus and the earlier coverage program's sealed pools.

## Fixed selection rule

Walk `caddyserver/caddy`, `gohugoio/hugo`, `etcd-io/etcd`, `gin-gonic/gin`, `grafana/k6`, `minio/minio` in order at each repository's latest published upstream release on the selection date. Accept a candidate only if it is not a COV-M3 subject, has a tracked regular root `go.mod`, has at least 100 selected files, and completes the GO-D6 offline native oracle after verified module prefill. Stop at the first two passing candidates if they have at least 300 selected files together; otherwise take a third.

Selection includes every tracked mode `100644` or `100755` file with the case-sensitive `.go` suffix. The SHA-256 digest hashes its byte-sorted repository-relative paths, each followed by a NUL byte. No source content or individual selection member is published here.

| Candidate | Release | Not COV-M3 | Root module | At least 100 | Offline native | Decision |
|---|---|---|---|---|---|---|
| `caddyserver/caddy` | `v2.11.9` | Pass | Pass | Pass, 389 | Pass | Select |
| `gohugoio/hugo` | `v0.171.0` | Pass | Pass | Pass, 916 | Fail, a tracked module root lacks a module declaration | Skip |
| `etcd-io/etcd` | `v3.7.4` | Pass | Pass | Pass, 1,100 | Pass | Select |

The remaining candidates were not visited after the threshold was met. Native collection used the preregistered Go executable and both cgo contexts. The successful truth-only run published only `collected` and the combined primary-context count of 885 files with native truth. The failed candidate published no aggregate. Native output and per-file evidence remain sealed.

## Selected pins

| Repository | Commit | Selected files | Selection SHA-256 |
|---|---|---:|---|
| `caddyserver/caddy` | `0d98caea58f794f88e709b1bef2880996a471bca` | 389 | `47913cdd35bf4be3dcc19fcb50b34c61cf7374369d7c87d1cdbd4ec636f4f6f1` |
| `etcd-io/etcd` | `2e8a5c99e4982c8d4c521be15364ea4c5c68a489` | 1,100 | `8fec3db5914017ef28b84a20f72fcb81210d998971efe09929c1f09032b6f9cc` |

The machine-readable corpus list is `calibration/oracles/dep-coverage/god_holdout_pins.json`.
