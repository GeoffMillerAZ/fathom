LX-5a verdict: PASS (Go exact core over 1,027 file revisions; other dialects remain unmeasured)

The rebuilt delta uses the LX-54 signature and body fingerprints of Go
syntax nodes. It compares dialect, kind, written name, recorded owner and
occurrence index. Repeated identities use disjoint node offsets to establish
one-based source order. Equal normalized tokens produce no change entry.
An unmatched admitted occurrence is added or removed. A rename therefore
produces one of each.

## Native-node replay

The 200 Go-touching commits and first-parent file snapshots are unchanged
from the earlier LX-5a population pinned at
`df1d8001b244ef02dac3e0475ee2917c40529de0`. The grader enumerates native Go
nodes independently and compares normalized token sequences over their
physical byte spans. It grades identity, ordinal, position and change class
in both directions, and reconciles all source observations against native
populations and per-side residual counts.

| Measure | Result |
| --- | ---: |
| File revisions / complete file revisions | 1,027 / 1,027 |
| Added / removed / changed entries | 4,348 / 140 / 926 |
| Pairs with equal tokens | 9,787 |
| Native occurrences, before / after | 18,816 / 25,351 |
| Residual symbol occurrences, before / after | 7,963 / 10,290 |
| Missing entries / invalid entries | 0 / 0 |
| Population, residual or partial mismatches | 0 |

The reading stream SHA-256 is
`b2854e15eef6aca6d2704da31353749107d3045fbbf4ef3358aee7634a6dc811`.
The input stream SHA-256 is
`eb9b9f529c51f7b9bc233bea61f0efa37d4fe64ab42c03717c630f0f2295967f`.

## Scope

The remaining observations stay at document scope. Missing fingerprints,
unknown identity, different kinds or dialects, and syntax needing F46's
const-group, directive, explicit build or cgo context have refusal reasons.
A supported declaration with a syntactically absent body can still use its
signature. Facts, references and unresolved references have per-side counts.
Seventeen ring-one goldens exercise the wire. The negative grader controls
cover an omitted change, false identity, index, span and change class,
duplicate entries and an invented residual count.

The Go fingerprint remains partial under LX-54. The exact scope proves
only the reported token changes. Follow-on matching and context are gated
by their own rows.

[Replay procedure](../../../../calibration/oracles/lang-library/lx5-delta/README.md).
