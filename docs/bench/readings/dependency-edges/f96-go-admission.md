**FAIL: 698 graded complete files meet the pooled floor of 100, but B1 and B2 do not pass because 3 reader-complete files lack native truth. The graded complete files have zero missing or wrong bindings.**

# F96 Go dependency admission holdout

An independent operator ran the one F96 campaign on the [fixed public pins](f96-go-holdout-pins.md), after [dry preflight](f96-go-dry-preflight.md) passed with no exclusions. The product reader remained at `c2c74115a5e85b720cf6712e6992c396dd08961f`. Only the four landed LAND-148 instrument paths were applied, with patch-only tree `17cc84971fcfa4038fb74b0a8d204db45af843a7`. The race worker used the F96 test adapter and the pinned Go 1.27.4 native toolchain in both cgo contexts. The full campaign journal completed freeze, prefill, native, observe, aggregate and publish once.

| Measure | Holdout aggregate |
|---|---:|
| Selected / reader files | 1,293 / 1,293 |
| Files with native truth | 1,198 |
| Reader-complete files | 701 (54.22% of selected) |
| Graded complete files | 698 (53.98% of selected) |
| Complete files without native truth | 3 |
| Complete expected / emitted edges | 9,798 / 9,798 |
| B1 missing local bindings | 0, **FAIL** because complete truth is absent for 3 files |
| B2 wrong / inconclusive bindings | 0 / 0, **FAIL** because complete truth is absent for 3 files |
| B3 repeat and relocated stability | **PASS** |
| B4 extra / comparable edges | 0 / 19,105 |
| Complete-file share against B4's 0.80 label threshold | 54.22%, below threshold |
| Complete binding disagreements between cgo contexts | 0 |
| Rejected inputs / rejected files with native truth | 0 / 0 |
| Excluded modules / Go files | 0 / 0 in each subject |

The pooled graded-complete count clears F91's floor. B1 and B2 remain false by the committed scorer's rule that every complete file needs unique native truth. Native truth is absent for 3 complete files; the instrument does not count them as correct. B3 passes. B4 reports zero extra edges on comparable files and a complete-file share below the 0.80 label threshold. No module exclusion exceeded F96's 10% subject bar. This is a measured bar miss, not an instrument stop or a floor-inconclusive reading. Go remains unmeasured and still requires explicit trust.

The public pin JSON SHA-256 is `2316c623a648dca975a8fc11c7290f8a3c9e7f50466ec612a290d4953fb761b9`. The private aggregate SHA-256 is `4205aa541b77fae22b87e58bef8518ac11808c489adcb6e22e2e473f75c5069c`; the full journal SHA-256 is `e2fb62a7f5a2a17386debce91fac61d1d9aa8a033c2fcf15a5ef8916d7ca14c6`. The dry and full checksum-count receipts match byte for byte at SHA-256 `ac33d4d22255114f464b7af8620723443ae195917c7148e6fa5f61dc4bb754c1`. The race worker SHA-256 is `bdc5be9d620b957de289439cd99c3798c37302b07ad386a3eb242c1cea267b66`. Raw native transcripts, per-file truth and reader observations remain only under the isolated operator checkout's ignored `workspace/artifacts/f96-held-run/`.
