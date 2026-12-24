### Added

- `fathom-lang cite` and `claim.CiteClaims` of the new package `pkg/lang/claim` answer claims that a file defines a symbol, that a symbol encloses a line or that a file imports a target. Each answer is `yes`, `no` or `unknown` with a ground and a coverage record, and `no` needs vouched coverage. The policy helper `verdict.rego` gains `assess_cited`, which passes when there is no violation and every cited coverage family is vouched. The verb, the package and the helper are provisional (LP2-79).
