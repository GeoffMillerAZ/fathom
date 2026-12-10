# LX-73g · Go import and embed completeness

**Verdict: development PASS.** The first independent holdout recorded B4 PASS
and B3 inconclusive. Campaign A4 recorded B3 PASS and B4 FAIL as graded.
The two-cohort record gives the native supply, frozen grades and five-case
diagnosis. [LX-73g independent holdouts](lx-73g-go-holdout.md)

The default measured reader adds `complete_kinds: ["embed", "import"]`
to 1,091 of 8,078 Go files across nine pinned development
repositories. The scope sits alongside `complete: false`. Each unknown
emission concerns package membership and cannot change the source's import
or embed edges. Own constraint lines and every other emission withhold the
scope under F115. The Go dependency cell stays partial. Its coverage measure
continues to count only fully complete files.

The baseline reader and CLI source is `05278ed19813b50dc51171db0eb6644ae9def7d7`.
The F115 cut P was frozen before product work at SHA-256
`93f8b8db546146156f175aa4bf359f7efe12e55104e261b965e9e8f00d4d8a90`. The F115 census used the same dependency
and CLI source on LAND-164. The product ran against every registered path
from the corresponding pin. Main and product SDK outputs match byte for
byte after removing the new Go field on exactly P. Edges, unknowns, scalar
completeness and batch errors retained the same bytes. The 261
JSON records matched without any normalization.

| Development pin | Commit prefix | Go files | Marked | Graded files | Graded file-arm pairs | Files selected for internal packages | Internal-package files withheld whole |
|---|---|---:|---:|---:|---:|---:|---:|
| cobra | 40b5bc1437a5 | 36 | 17 | 17 | 170 | 35 | 35 |
| cli | 45ffa3c668f7 | 737 | 22 | 22 | 196 | 724 | 37 |
| prometheus | 9ec59baffb54 | 618 | 88 | 87 | 816 | 585 | 168 |
| caddy | 0d98caea58f7 | 389 | 101 | 101 | 966 | 376 | 159 |
| etcd | 2e8a5c99e498 | 1,100 | 0 | 0 | 0 | 1,033 | 952 |
| tailscale | 7e9999a533f5 | 2,687 | 550 | 535 | 4,576 | 2,365 | 1,527 |
| rclone | e982ff36668f | 1,218 | 120 | 120 | 1,192 | 1,068 | 819 |
| pocketbase | 9d281ccaba65 | 461 | 58 | 58 | 580 | 304 | 141 |
| minikube | 7a9f6a841470 | 832 | 135 | 129 | 1,128 | 788 | 250 |
| Total | | 8,078 | 1,091 | 1,069 | 9,624 | 7,278 | 4,088 |

## B3 native comparison

The grader compared the product's actual default imports and embeds in both
directions to the frozen F107 native captures from each arm. The captures
use the owning module and list a skipped package explicitly when required.
Comparison includes import identities, pinned external versions and file
targets for embeds. Native exclusions, package errors and attribution gaps
remain in the coverage account and outside the graded count.

| Arm | N1 eligible files | Graded pairs | Missing | Wrong |
|---|---:|---:|---:|---:|
| darwin-amd64-cgo0 | 942 | 940 | 0 | 0 |
| darwin-amd64-cgo1 | 942 | 940 | 0 | 0 |
| darwin-arm64-cgo0 | 941 | 939 | 0 | 0 |
| darwin-arm64-cgo1 | 941 | 939 | 0 | 0 |
| linux-amd64-cgo0 | 967 | 965 | 0 | 0 |
| linux-amd64-cgo1 | 967 | 965 | 0 | 0 |
| linux-arm64-cgo0 | 966 | 964 | 0 | 0 |
| linux-arm64-cgo1 | 966 | 964 | 0 | 0 |
| windows-amd64-cgo0 | 1,006 | 1,004 | 0 | 0 |
| windows-amd64-cgo1 | 1,006 | 1,004 | 0 | 0 |
| Total | 9,644 | 9,624 | 0 | 0 |

The reading clears 800 distinct files, 6,000 file-arm pairs and four
subjects with at least 50 graded files. 6 subjects meet that per-subject
floor. Without tailscale, 534 files
in 5,048 pairs match with zero missing
and zero wrong. The 22 ungraded files are
2.02% of the mark. Each meets the
same product rule and remains ungraded by any native arm.

| Membership causes | Native gap | Files |
|---|---|---:|
| Own target name and sibling build constraint | No native arm selected the file | 3 |
| Own target name, sibling build constraint and sibling target name | No native arm selected the file | 15 |
| Own target name and sibling target name | No native arm selected the file | 2 |
| Sibling build constraint only | Every selecting arm had an embed attribution gap | 2 |

## T60-R9 whole-file withholding

At least one arm accepted 7,678
of the 8,078 files without a package error. This includes
7,278 ordinary or internal-test inputs and
400 additional external test inputs reported
by Go in `XTestGoFiles`. The reader proved
3,190
of the accepted files whole and withheld
4,488.
The withheld set includes
1,071 files now marked for imports and embeds
and 3,417 with no kind-specific
scope. This account uses native package selection. B3 above independently grades exact bindings. Whole-file
withholding remains identical to main. Each withheld file appears in one
unknown-code combination in the corresponding native cohort below.

| Unknown-code combination | Ordinary or internal-test files withheld whole |
|---|---:|
| `unsupported-construct` | 2,714 |
| `unresolved-alias` | 834 |
| `unresolved-alias+unsupported-construct` | 427 |
| `external-unpinned+unsupported-construct` | 49 |
| `external-unpinned` | 36 |
| `unbounded-glob` | 9 |
| `unbounded-glob+unsupported-construct` | 8 |
| `external-unpinned+unresolved-alias+unsupported-construct` | 6 |
| `external-unpinned+unresolved-alias` | 3 |
| `read-limit` | 1 |
| `read-limit+unsupported-construct` | 1 |

| Unknown-code combination | External-test files withheld whole |
|---|---:|
| `unresolved-alias+unsupported-construct` | 356 |
| `unsupported-construct` | 44 |

All 400 external tests retain the reader's external test-clause unknown.
The following source causes account for the `unsupported-construct` records
in ordinary or internal-test files. A file can have several. Own filename and test-clause checks share
an unlocated wire shape. The independent N1 site census further identifies
which own and sibling sites emitted evidence on these files.

| Source cause | Files |
|---|---:|
| package source check | 3,071 |
| directive:build | 1,134 |
| own target filename or test-clause check | 466 |
| directive:generate | 62 |
| native companion | 28 |
| directive:+build | 9 |
| directive:fix | 3 |
| cgo import | 2 |
| directive:noinline | 2 |
| directive:embed | 1 |

| N1 emission cause | Files |
|---|---:|
| `member:own-go-build` | 1,134 |
| `member:own-plus-build` | 9 |
| `member:own-target` | 317 |
| `member:sibling-constraint` | 2,415 |
| `member:sibling-constraint-other-clause` | 268 |
| `member:sibling-target` | 1,382 |
| `other:constrained-cgo-sibling` | 7 |
| `other:import-target-or-clause` | 745 |
| `other:own-directive` | 66 |
| `other:source-path` | 12 |

One native-selected file reached a reader read limit without emitting edges. The remaining
400 development files had no error-free
native membership in the measured arms.

| Native selection status | Files |
|---|---:|
| ignored | 380 |
| ignored+package-error | 1 |
| package-error | 19 |

## Consumers and controls

- B1 and B2. Exactly P gained the scope and every incumbent reader field
  matched main across all nine pins.
- B4. All 1,091 changes under a scope-only rule moved from
  unverified to clean and belonged to P. Focused controls preserve the
  violation for a known forbidden import and preserve unverified for a
  file with another emission, a mixed incomplete scope or a JSON-only scope.
- B5. Actual graph inputs on all nine development trees produced identical
  graphs and stop metadata under both the default dependency kinds and
  `-deps-kinds import,embed`. Forward and reverse closure, cycles and paths
  serialized the same output and exit status with each input. Scoped
  pathfilter coverage, module rollup and changed-side review also matched.
  The test-only replay feeds the verified dependency records into each
  consumer. The facts dependency array and row output changed only by the
  new Go field. The CLI fixture round-trips a written import and an embed
  through nested deps, rows and facts.
- B6 and B7. Scratch fixtures record native package selection and errors
  across Linux amd64 with cgo off and on and Darwin arm64 with cgo off.
  Five mutations each fail the comparator. They add a mark with an
  other-site emission, remove a mark on P, drop an import on P, change an
  unknown or turn a scope-only verdict clean outside P.
- B8. Graph stops from Go membership retain the inward direction and the
  `may` class for both kind selections. The fixture tests distinguish
  the JSON kind-scoped read from the Go marked read. The checked CUE schema
  admits the closed Go shape and refuses the incorrect shapes.

The LX-73h projection in the F115 count estimated a rise from 1,192 to
1,733 complete import-and-embed closure starts. The LX-73c census found
23 files with membership unknowns and 27 without whose other emissions
come only from `go:generate`, `go:noinline` or `go:fix` lines. Own build-constraint
lines remain registered under LX-73k.

The independent operator first checks the native-only supply on each
holdout bar before any product run. That set bounds the marked files only
together with the never-selected tracked files: files every native arm
excludes through the build, with no package error in that arm. The
never-selected count, N3, holds them apart (K641). F117 requires at least
100 graded files
with zero missing and zero wrong edges, and at least 100 boundary verdicts
moved, each attributed to a marked file. A bar is inconclusive if its
preflight cannot reach its fixed floor.

## First independent holdout

The independent operator ran the product once at LAND-168
`7f762483412f419f402d3f950b7ab48f9d1001fe` across 516 tracked Go files.
B4 passed. All 149 boundary verdicts that changed moved from unverified to
clean on marked files, above the floor of 100.

B3 is inconclusive. The raw grade reported 486 missing and 486 extra edges
across 436 file-arm comparisons and 53 files. Each pair came from the
native instrument classifying a versioned dependency as a repository
directory because its cached directory sat inside the checkout. F121 records
that result without adjusting the grade. Both subjects are spent.

The repaired native adapter requires native module identity to establish a
repository directory import. A versioned or foreign module target is external.
Incomplete identity withholds the file from grading. Native preflight resolves
`GOMODCACHE`, `GOCACHE` and each `GOPATH` entry and refuses a location inside
the subject checkout. Campaign A4 used the repaired instrument.

## Development grade on the two spent subjects

F121-R4 grades the two spent pins in development using the reader from
`6304a2131145cc9a0406c2ead68f0b97222517dc`, whose dependency source matches
LAND-168, and the repaired native instrument. Each subject ran in ten arms
across Darwin arm64 and amd64, Linux arm64 and amd64, and Windows amd64,
with cgo off and on. The module cache, build cache and GOPATH all resolved
outside each clean, pinned checkout.

| Spent development pin | Go files | Marked | Graded files | Graded file-arm pairs | Missing edges | Wrong edges |
|---|---:|---:|---:|---:|---:|---:|
| ebpf | 404 | 114 | 114 | 1,010 | 0 | 0 |
| tcell | 112 | 35 | 35 | 350 | 0 | 0 |
| Total | 516 | 149 | 149 | 1,360 | 0 | 0 |

Every marked file graded in at least one arm. Of the ungraded file-arm
pairs, 122 were excluded by the native build
selection and 8 had a refused
explicit package listing. The grade compared both import and embed sets
in both directions, including archive module, package and version identity.
The fresh development run clears B3's 100-file floor with zero missing
and zero wrong edges. The first holdout's B3 remains inconclusive.
