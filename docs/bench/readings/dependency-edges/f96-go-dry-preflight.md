# F96 Go admission dry preflight

**Verdict: PASS.** Both subjects at the [F96 pins](f96-go-holdout-pins.md) passed the F96-R4 dry module preflight. This is an exclusion inventory, not a reader or native-truth grade.

| Subject | Tracked Go files | Excluded modules | Excluded Go files | Over 10% exclusion bar |
|---|---:|---:|---:|---|
| `pocketbase/pocketbase` | 461 | 0 | 0 | No |
| `kubernetes/minikube` | 832 | 0 | 0 | No |
| **Pooled** | **1,293** | **0** | **0** | **No** |

The instrument counted 5 active checksum manifests and 0 outside-build checksum files. The dry journal completed `freeze`, `prefill` and `publish`; it contains no `native`, `observe` or `aggregate` stage. There are no native captures, reader observations or worker markers. The full F96 campaign has not begun.

The public pin JSON SHA-256 is `2316c623a648dca975a8fc11c7290f8a3c9e7f50466ec612a290d4953fb761b9`. The private dry aggregate SHA-256 is `0ccb36befaeff709e53c3f692347c31bb3869019c29e6ea0dc8423efeb3cc09a`, the dry journal SHA-256 is `6ffd5ccd4eb50ce2e8bc890cc3c8b2e4f6b6fad3c009b4c9d624f8c8ee331e40`, and the checksum-count receipt SHA-256 is `ac33d4d22255114f464b7af8620723443ae195917c7148e6fa5f61dc4bb754c1`. Their files are under the isolated operator checkout's ignored `workspace/artifacts/f96-dry-preflight/`.

The exact four LAND-148 instrument paths were applied in private commit `e2e3a937a9a48578ecf99fab693d417fb3ed9d65`; the c2c74115a product base with only those files patched has tree `17cc84971fcfa4038fb74b0a8d204db45af843a7`. The production Go reader is unchanged. A full reader run requires the controller's separate release and the locked dry aggregate digest above.
