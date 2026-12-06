# LX-70b · Written qualified Go names by provider package

LX-70b verdict: PASS

With the historical Fathom repeat removed, LX-70b admitted 1,554 of
1,566 importing pairs (99.23%) and matched all
1,509 native-graded pairs. The registered pool with the repeat
counts 1,788 of 1,800 admitted, 1,737 graded and
zero differences. F113 requires at least 80% admitted, 1,000 admitted
pairs with native truth and zero differences.

| Snapshot | Importing pairs | Admitted | Blank-only pairs | Equal native pairs |
|---|---:|---:|---:|---:|
| cli | 57 | 57 | 0 | 56 |
| fathom | 234 | 234 | 0 | 228 |
| mirror-agentic-kit | 234 | 234 | 0 | 228 |
| mirror-app-kit | 174 | 172 | 0 | 172 |
| prometheus | 45 | 0 | 0 | 0 |
| rclone | 63 | 63 | 55 | 61 |
| tailscale | 1,038 | 1,028 | 44 | 992 |

The Prometheus control had 45 importing pairs and zero admissions.
The first reader refusal for each control pair was:

| First refusal detail | Pairs |
|---|---:|
| a vendor directory or workspace file may map it into the tree | 45 |

The positive cohort refused these pairs by their first cause.

| First refusal | Pairs |
|---|---:|
| `alias-identifier-outside-selector` | 12 |

## Product reading

The product captures a consumer import at the existing reader decision
that resolves it to a provider directory. A known alias and qualified
identifier are checked in the full Go syntax tree. Per name, the report
counts distinct consumer files. Blank imports are counted separately.
An unknown alias, ambiguous alias occurrence, dot import or unreadable
syntax has a named refusal. Refusals make the written-name set a lower
bound. A known declaration set counts exported package-level declarations
in admitted non-test files, excluding files that name the ignore tag.
The share measures how many declared names were written as qualified names.

The test-only observer captured statements from the actual package exposure
builder and matched its per-name aggregates to the returned view. Rclone
retains its whole-report refusal, so its oracle grades the same package
builder through the test observer. No package names are published for
a withheld report.

The typed oracle checked exported package-scope bindings with tests loaded
on Darwin arm64 and amd64, Linux amd64 and arm64, and Windows amd64.
All 30 positive-cohort arms ran with cgo off, pinned local Go commands,
workspace off, readonly offline module resolution and the F111 serialized
test-only overlay under race. Each admitted pair had to agree in every
error-free arm that loaded it. Unavailable native pairs supplied no
agreement. The independent holdout remains a separate reading.

## Default output parity

With the exposure flag omitted, the SDK report bytes match the exact
pre-change reader for plain and checked reports on every input. The table
gives the checksum of both reports encoded together per snapshot. The
CLI also matched stdout, stderr and exit status for both modes on both
mirrors.

| Snapshot | Bytes | SHA-256 |
|---|---:|---|
| cli | 902,947 | `06262bf2268c79d3f4aa5fd38191a0fa1872e0b01459dde4dc6016d5fd358da7` |
| fathom | 466,204 | `f1ee50d0c8b09f19d6737a918decab83ad4ddfa954d846f6155310f566840072` |
| mirror-agentic-kit | 277,736 | `6e7abe9c42458e0cffa2c0a1795a5b54f2ecfa8ecc4c7521a50942e0bd85d919` |
| mirror-app-kit | 163,518 | `a3b2a577f0d6d704de73f727e63ba215dc054ef3b481e0c93d9c797eb7753c53` |
| prometheus | 51,004 | `8b8595caaa383c7542880956678d2f8c8fdccd78772b89a504d9f70229224dd7` |
| rclone | 414,515 | `73997a1782e52c35fa6576c30a0d6c208cde974a38f0e1978b9e27cd0fa33a56` |
| tailscale | 538,962 | `49202ab7d5baa383370a4a14735e876ff1c4bc15ad2eb44147ab82d16b8cbd00` |

The three published schema copies match. The CLI example and focused
SDK and CLI tests passed under race, including qualified, blank, dot,
shadowed, unknown-default-alias, invalid-syntax and withheld controls.
