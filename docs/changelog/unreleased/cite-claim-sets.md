### Added

- `fathom-lang cite -claims FILE` and `claim.EvaluateClaimSet` join claims with `all`, `any`, `not` and `forall` over a named set of files. The answer is `yes`, `no` or `unknown`, with each leaf's answer and ground and the leaves that decided it. A set that was not read whole never lets `forall` hold. Both are provisional (LP2-51c).
