Verdict: PASS. The trusted reader completes exactly the 629 files projected
for the original development pool, plus 182 tailscale files and 46 rclone
files. Go 1.27.4 agrees on 4,257 importer and import pairs with zero
directory disagreements against the floor of 1,000.

# LX-73a · Go package constraints on existing imports

The F87 count retains the original development reading. F88 registers the
two additions from the public LX-67 development pins before grading.
Tailscale is v1.106.3 at `7e9999a533f50c39f18919e1879bc48cd963036c`.
Rclone is v1.76.0 at `e982ff36668f5130d94b4f70409babb3d964df42`.

| Development cohort | Files | Newly complete | A1 unknowns removed | Attested pairs |
|---|---:|---:|---:|---:|
| Original frozen pool | 2,880 | 629 | 6,159 | 980 |
| tailscale | 2,687 | 182 | 27,743 | 1,820 |
| rclone | 1,218 | 46 | 5,673 | 1,457 |
| Pooled | 6,785 | 857 | 39,575 | 4,257 |

The race-enabled product replay matches the preregistered projected
result for each file, including the full sorted edge array. A3 projects
and removes zero additional unknowns on these pins. Default untrusted
SDK output matches the before reading byte for byte. The 1,100 workspace
files have identical edges and unknowns, and the LX-72 test-only replay
reproduces the 688-site ledger byte for byte.

The native rerun uses `go list -e -deps -test -json` with `GOTOOLCHAIN=local`,
`GOWORK=off` and read-only module resolution. Darwin arm64 and amd64,
Linux arm64 and amd64, and Windows amd64 run with cgo off and on. Each
attested pair agrees in every arm in which the importing file is selected
and its package lists the import. The frozen pool includes 154 pairs with
the importing file excluded in every arm. The 16 alternate-clause import
possibilities and 328 conditional-only target imports remain LX-73d evidence.

The focused race suite covers 23 fixtures. The toolchain records 69 native
listings, including both outcomes for a conditional different package clause,
all three native-companion forms, and the workspace controls. The five public
LX-67 `needs` reports, including the workspace negative control, byte-match.
Closure, pathfilters, boundaries and rollup outputs on the constrained-package
fixture also byte-match under default Go options. With Go trust, closure and
pathfilters drop the importer source stopper and retain the directory stopper.
The importer's direct boundary becomes clean, and rollup's importer unit becomes
complete while the target retains its own incomplete member.

Go remains unmeasured. Every removal requires an accepted existing directory
edge and a parseable constrained target path whose spelling can be disclosed.
Workspace and sibling scopes keep their existing handling. The held admission
pool is reserved for a later row.
