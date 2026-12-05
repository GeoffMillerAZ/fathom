LX-67 F82 verdict: GO for directory completeness. Both subjects read complete, with 0 missing and 0 extra over 107 pooled truth directories. B9 remains unestablished.

# LX-67 independent F82 holdout

An independent operator read both public release pins once using the LX-67d reader at commit
`74dedaadaa7a1f975e43d5f25ee75bfa3226f9f1`. Both subjects used the round 4 provider rule and omitted the consumer flag.
The [public pins](../../../../calibration/oracles/lx-needs/holdout-pins-f82.json) name the releases, peeled commits,
root trees and selected providers.

The F82 floor was 60 pooled truth directories and zero missing on each complete subject. Both subjects were
complete with no stoppers. The oracle counted 107 truth directories and the reader kept 107. Both missing
and extra counts were zero. The native oracle used offline `go list -e -deps -test` on all consumer packages
across darwin/arm64, darwin/amd64, linux/amd64, linux/arm64 and windows/amd64 after one module download per subject.

B9 checks that the consumer builds, vets and compiles its tests from the reported kept set. On the operator's Mac,
10 of 30 B9 steps passed. Helm encountered a Linux cgo compiler error and an upstream Windows `syscall.Umask`
error. Kind's Go 1.17 pin could not compile a dependency that uses `any`, and its Linux cgo run also hit the
host compiler. No B9 failure named a missing provider package or file. LX-67e records the remaining B9 work
on the same pins in a Linux session.

The preflight pins were committed before the read at
`7fb6b4df352e87115ca470a99ac69cf5e341d18d` with SHA-256
`dc74c0dae0248c42d59cfc26e929aebce05d3c793ccc5996bf455cb24936859c`.
The published pin record corrects two preflight `tree` values that repeated the commit IDs. The corrected
values are the root tree IDs in the public Git commit metadata. The selected commits, providers and measured result
are unchanged by that correction.
