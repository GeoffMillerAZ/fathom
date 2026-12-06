# F107 Go admission dry preflight

**Verdict: PASS.** Both subjects at the committed F107 pins passed the F96-R4 dry module preflight. This is an exclusion inventory, not native-truth or reader grading.

| Sealed subject slot | Tracked Go files | Excluded modules | Excluded Go files | Over 10% exclusion bar |
|---|---:|---:|---:|---|
| 1 | 763 | 0 | 0 | No |
| 2 | 283 | 0 | 0 | No |
| **Pooled** | **1,046** | **0** | **0** | **No** |

The instrument counted 2 active checksum manifests and 0 outside-build checksum files. The dry journal completed `freeze`, `prefill` and `publish`; it has no native, observe or aggregate stage. No native capture, reader observation or worker marker exists. The Go 1.27.4 toolchain and both pinned cgo contexts were used for module preflight. Free disk space after publication was 36 GiB, above the 25 GiB gate.

F4 pin commit: `966a0afa71a89e4d4a1c8e1778730e365b42a6b6`; pin JSON SHA-256: `ddbaf1bb17c40d56768cbe15e3a41c238eb313b9ee6309d5442f970628c5e5fe`. The private dry aggregate SHA-256 is `1b78c93203b86575fee6551c6a91829f547e0c28e02dbf904b5e796132fcd031`; the journal SHA-256 is `6ffd5ccd4eb50ce2e8bc890cc3c8b2e4f6b6fad3c009b4c9d624f8c8ee331e40`; the checksum-count receipt SHA-256 is `bb4cd0d7330bcccdcff23b05196b9cdf88370f9d7ac4d9e71d3856337a1632fb`. Private evidence stays under this operator checkout's ignored `workspace/artifacts/f107-dry-preflight/`.

No product reader run has started. The one full campaign requires a separate controller release after this dry result is reviewed.
