# HK-17 · Rebuild a pinned kit mirror

**PASS.** Stock `task sync-kit` reproduced both LAND-155 pin stamps,
mirror trees and keep lists byte for byte. `go.mod` and `go.sum`
also matched after the task and after each individual stock sync.

## Diagnosis replay

The archive-and-rewrite bootstrap has to inspect a full kit mirror.
The module tidy at `8b373f72d` correctly dropped requirements for
code outside the reduced closure. Strict wildcard discovery then
failed before applying the mirror exclusion. The initial app-kit sync
was last recorded passing at `f3c029f0e`. Replays used Go 1.27.4 and
each revision's unchanged app-kit and agentic-kit pins.

| Replayed arm | Revision | Stock sync |
|---|---|---|
| Before app-kit closure | `624d100a9` | PASS |
| App-kit closure introduced | `c79097e3d` | PASS |
| Last passing app-kit sync | `f3c029f0e` | PASS |
| Consumer requirements pruned | `8b373f72d` | FAIL |
| Public main before merge | `c175a45db` | PASS |
| First public failure | `b4e2e263c` | FAIL |

## F109 controls

Discovery now runs `go list -e` and emits import paths. It excludes
the mirrors before reading the consumer dependencies and keeps both
dependency traversals strict and readonly. An invocation error or an
empty consumer root set still aborts the sync. A package error in a
consumer root reaches the strict traversal and names the missing
dependency.

Reduced mirrors and their fully rewritten pinned inputs produced
equal sets in all five contexts with cgo on. Each number is an equal
set count on both trees.

| Platform | Consumer roots | Consumer dependencies | App-kit command dependencies | Agentic-kit command dependencies |
|---|---:|---:|---:|---:|
| `darwin/arm64` | 218 | 1344 | 489 | 66 |
| `darwin/amd64` | 218 | 1345 | 491 | 66 |
| `linux/amd64` | 218 | 1321 | 492 | 68 |
| `linux/arm64` | 218 | 1320 | 490 | 68 |
| `windows/amd64` | 218 | 1334 | 493 | 73 |

The fixture for an unrelated mirror package's missing import fails
on LAND-155 and passes with this repair. The consumer-root and
kit-command missing-import cases still fail in strict traversal.
Discovery rejects a fixture with no consumer package. All 24 shell
fixture checks passed, both stock closure checks matched LAND-155,
and both reduced mirrors matched their pins under vendor-check.

CI uses the existing shell fixture gate. The full sync needs kit
checkouts, while CI works from the reduced committed mirrors. The
sync is a maintainer script outside the compatibility surface.
