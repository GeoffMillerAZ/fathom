**Inconclusive under GO-D8's floor of 100 graded complete files. Development has 638 of 1,391 complete and the holdout has 54 of 1,489, with zero missing or wrong bindings among the 54 complete holdout files.**

# GOD-M1 · Go dependency admission

An independent operator used a clean checkout of the published GOD-3b
reader at `5d935ef6066002e1ecb53eb2609ea2c5e6248123`, tree
`e8faf2b599ab6fe62373a7221825ea6a8b40656a`. The preregistered Go 1.27.4
oracle used both cgo contexts on the frozen pools. It verified module
payload checksums during prefill and then collected native import
identities offline. The same reader was run again and from a relocated
checkout for B3. Only pooled results cross the sealed custody route.

| Pool | Context | Selected | Native truth | Graded complete | Complete share | B1 | B2 | B3 | B4 extra / comparable |
|---|---|---:|---:|---:|---:|---|---|---|---:|
| Development | cgo off | 1,391 | 1,339 | 638 | 45.87% | PASS | PASS | PASS | 0/14,151 |
| Development | cgo on | 1,391 | 1,339 | 638 | 45.87% | PASS | PASS | PASS | 0/14,151 |
| Holdout | cgo off | 1,489 | 885 | 54 | 3.63% | PASS | PASS | PASS | 1,042/13,144 |
| Holdout | cgo on | 1,489 | 885 | 54 | 3.63% | PASS | PASS | PASS | 1,042/13,144 |

GO-D8 requires at least 100 graded complete files in each pool. The
holdout has 54, so the admission result is inconclusive. In both
pools, every complete file had native truth. Complete files have zero
missing, wrong or extra edges, and no complete file changed binding
between contexts. The development levers improved the three
development subjects. That coverage did not carry over to the held
pool, where 3.63% of files are complete. The final held run is spent.

All 1,042 holdout B4 extras are workspace configuration references.
The reader records 521 workspace-manifest and 521 workspace-checksum
references on files graded by the native oracle. Go's default workspace
mode reads these inputs when workspace configuration is present. The
pinned native oracle ran with `GOWORK=off`, so its truth omits those
references. Both import classes are zero. The raw B4 result remains
1,042 extras of 13,144 comparable edges, with zero extras in the
remaining 12,102.

The workspace mode is a gap in the comparison protocol. A native truth
pinned to workspace-disabled mode cannot grade the reader's
default-workspace configuration references on a workspace tree. Any
later Go admission records the workspace mode on both sides before
running and uses the reader's assumed mode for native truth.

| Pool | Context | Unknown code | Count | Share of unknowns |
|---|---|---|---:|---:|
| Development | cgo off | external-unpinned | 81 | 1.78% |
| Development | cgo off | unbounded-glob | 1 | 0.02% |
| Development | cgo off | unresolved-alias | 46 | 1.01% |
| Development | cgo off | unsupported-construct | 4,426 | 97.19% |
| Development | cgo on | external-unpinned | 81 | 1.78% |
| Development | cgo on | unbounded-glob | 1 | 0.02% |
| Development | cgo on | unresolved-alias | 46 | 1.01% |
| Development | cgo on | unsupported-construct | 4,426 | 97.19% |
| Holdout | cgo off | external-unpinned | 17 | 0.12% |
| Holdout | cgo off | unresolved-alias | 7,156 | 50.54% |
| Holdout | cgo off | unsupported-construct | 6,986 | 49.34% |
| Holdout | cgo on | external-unpinned | 17 | 0.12% |
| Holdout | cgo on | unresolved-alias | 7,156 | 50.54% |
| Holdout | cgo on | unsupported-construct | 6,986 | 49.34% |

Holdout unknowns by distinct files stopped. A code stops a file alone
when the file has no other unknown code. Both cgo contexts agree.

| Unknown code | Files stopped | Files stopped alone |
|---|---:|---:|
| unsupported-construct | 1,433 | 405 |
| unresolved-alias | 1,017 | 0 |
| external-unpinned | 13 | 2 |

The collective `unsupported-construct` code breaks down as follows
from the recorded reader outputs. A file can appear in multiple rows.
A construct stops a file alone when the file has no other unknown
code or construct class.

| Construct shown by recorded evidence | Files stopped | Files stopped alone |
|---|---:|---:|
| Workspace manifest present | 1,100 | 78 |
| Sibling Go construct, cause ambiguous | 532 | 29 |
| Conditional sibling filename | 374 | 4 |
| Located finding with blank operand, cause ambiguous | 98 | 2 |
| Test-source form, cause ambiguous | 95 | 24 |
| Conditional filename of the read source | 38 | 0 |

Of the 405 files stopped by `unsupported-construct` alone, 137 have
a single construct class and 268 have multiple classes. The released
construct breakdown SHA-256 is
`3f3db5a7f8d3a519708ae53e3fe7dbae755dc1825c56dd75d44aaf684e7bf9c7`.

The spent subjects may join the next Go development pool. Any later Go
admission pins a fresh holdout before it starts.

The independent development aggregate SHA-256 is
`2caeeb7aca4b0a52928adeaf86236987e44725e91414d3c1b51b91f5bcab42fe`.
The holdout aggregate SHA-256 is
`9da0c092be0282bdb94a066e1772956ff938e0739ba028e6912e109096dc4872`.
The pooled classification SHA-256 is
`b0a9c79c3a3c57699333d01d7885afb7b6762c0dd498c7cdd9949f38417c042e`.
The release receipts bind the aggregates to the public checkout, race
worker, pinned toolchain and stage journals.

Go stays unmeasured. To inspect dependency evidence for Go, pass
`-trust-unmeasured go` to `fathom-lang deps`. The reader still
discloses any unknowns. The JavaScript and Python runtime follow-up
keeps its existing Go-admission trigger.

The two stage journals both reached publication. The development journal
digest is `e73b184e04bb1568b4d171512069b13354591022e5d15a2f6a0a813e53118108`.
The holdout journal digest is `e2fb62a7f5a2a17386debce91fac61d1d9aa8a033c2fcf15a5ef8916d7ca14c6`.
The race worker digest for both pools is `16c68126ddad74a58b4505d137b274761846a7c629708b3965d96fc67d1df9e0`.
The pinned Go executable digest is `05f88ad8cc1e19f455104bd936e255e9ac9acf7b7725df96fb59e7260b425252`.
