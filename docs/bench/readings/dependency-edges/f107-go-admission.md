**PASS: B1, B2 and B3 pass, and 749 graded complete files clear the pooled floor of 100. B4 labels coverage low at 71.61% complete-file share.**

# F107 Go dependency admission holdout

An independent operator ran the one F107 campaign on the two preregistered pins after [dry preflight](f107-go-dry-preflight.md) passed with no exclusions. The checkout used exact ACK-152 product and F101 instrument `fbad1de0fd0f5fc6299a7af64e20fde524bfa756`, pinned Go 1.27.4 in both cgo contexts, and a race test worker. The journal completed freeze, prefill, native, observe, aggregate and publish once. The reader was invoked, so both subjects are spent under F96-R4.

| Measure | Sealed holdout aggregate |
|---|---:|
| Selected / graded files | 1,046 / 1,046 |
| Files with native truth | 1,017 |
| Reader-complete / graded complete files | 749 / 749 |
| Complete files without native truth | 0 |
| Graded-complete floor | 749 >= 100, met |
| Complete-file share | 749 / 1,046 = 71.61%; below B4's 0.80 coverage label threshold |
| Complete expected / emitted edges | 10,113 / 10,113 |
| B1 missing local bindings | 0, **PASS** |
| B2 wrong / inconclusive bindings | 0 / 0, **PASS** |
| B3 repeat and relocated stability | **PASS** |
| B4 extra / comparable edges | 0 / 17,246 |
| Complete binding disagreements between cgo contexts | 0 |
| External-as-local / rejected inputs | 0 / 0 |
| Excluded modules / Go files | 0 / 0 in both sealed subject slots |
| Unknown findings | 610 |

F101's explicit-package subpopulation is empty on this holdout: in each cgo context, selected 0, native truth 0, complete 0 and graded complete 0; all of its miss counters are 0. The full campaign's module exclusions and checksum counts matched the locked dry receipt before native grading or reader observation. B4's low-coverage label is reported unchanged; B1–B3 and the pooled graded-complete floor support admission on the measured scope. The product's trust setting changes only in a separate architect-controlled records bundle.

F4 pin commit: `966a0afa71a89e4d4a1c8e1778730e365b42a6b6`; pin JSON SHA-256: `ddbaf1bb17c40d56768cbe15e3a41c238eb313b9ee6309d5442f970628c5e5fe`. Private aggregate SHA-256: `69fe93f7972741f00a4a97c64ca27dc4dd403fb6a3d05138a8c217fb08fe4c4f`. Full journal SHA-256: `e2fb62a7f5a2a17386debce91fac61d1d9aa8a033c2fcf15a5ef8916d7ca14c6`. The dry and full checksum-count receipts match at SHA-256 `bb4cd0d7330bcccdcff23b05196b9cdf88370f9d7ac4d9e71d3856337a1632fb`. Race worker SHA-256: `ca0d06745b7f3c5a1f7dd3f0e46a330d327bdd265ded5e923f6c0245581cc69e`. Per-file truth, native transcripts and reader observations remain only under the isolated operator checkout's ignored `workspace/artifacts/f107-held-run/`.
