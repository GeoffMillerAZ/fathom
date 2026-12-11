# LX-73f · Go closure for a named build

Across the ten configurations, 40.4% to 41.4% of accepted package seeds
read complete against native Go 1.27.4. Darwin amd64, Darwin arm64, Linux
amd64, Linux arm64 and Windows amd64 each run with cgo off and on. Dotted
tags are never assigned a truth value. The first sizing count was a miss
at 449 complete seeds against 500. A later sizing count reached 705 using
Go's build context. The best count under the product's closed evaluation
is 598.

## Scope

`closure -kinds deps -deps-kinds import` or `import,embed` takes one
explicit `-go-config`. The SDK additions are `GoBuildConfig` and
`WithGoBuildConfig`. The named build controls file selection by suffix,
leading build lines, and the cgo import. A Go package directory can
expand when membership is known, the package's files agree on its clause,
and the import still has an unconditional binder. Native companions and
other directory refusals keep their stoppers. A Go file seed outside the
configuration retains its existing unknowns and adds a line-zero
`unsupported-construct` stop.

## Frozen development count

The count used the 19 registered Go development pins on public LAND-180
(`d9cd9a2732195141a421ca0edb8237d420f54bb6`). The pool and native receipt
registration digest is
`e970431c69b156307b907d202894e1b7c1085027d13ca53a6db1a53d4383d8b1`.
ESCALATE-120 recorded K0–K5 before implementation. The foreman's separate
cold review reproduced the results for F142.

- K0 matched all 18 operating systems and 24 architectures in Go 1.27.4.
- K1 verified 190 native receipts and graded 68,961 of 73,330 candidate
  and configuration pairs with zero disagreements. There were 61,668
  in/in and 7,293 out/out matches, 4,127 unreported native directories
  and 242 undecided pairs. Native listed no invalid file or package
  error in the candidate pool.
- K2 accepted 14,555 seed and configuration pairs, refused 68 with an
  undecided candidate and counted 70 otherwise eligible pairs outside
  the native seed universe. The seed manifest was frozen at
  `cda2ecbf25220ab113bb07091a3870ae11424ad200bdf3b2b00a116ddf114d6a`.
- K3 graded all 5,954 complete seed and configuration pairs by the
  native C6 traversal. It found zero missing files and zero extra files.

| Configuration | K2 accepted | K3 graded complete | Share |
| --- | ---: | ---: | ---: |
| `darwin/amd64/cgo0` | 1,446 | 598 | 41.4% |
| `darwin/amd64/cgo1` | 1,449 | 598 | 41.3% |
| `darwin/arm64/cgo0` | 1,444 | 597 | 41.3% |
| `darwin/arm64/cgo1` | 1,447 | 597 | 41.3% |
| `linux/amd64/cgo0` | 1,475 | 596 | 40.4% |
| `linux/amd64/cgo1` | 1,476 | 596 | 40.4% |
| `linux/arm64/cgo0` | 1,474 | 596 | 40.4% |
| `linux/arm64/cgo1` | 1,475 | 596 | 40.4% |
| `windows/amd64/cgo0` | 1,434 | 590 | 41.1% |
| `windows/amd64/cgo1` | 1,435 | 590 | 41.1% |

- K4 found zero complete answers among 8,600 out or undecided file seeds
  and 41,350 test-file seeds. Of those, 110 had no original read.
- K5 found 202 file and configuration pairs stopped by release tags
  alone. The proposed LX-73m rule would decide all 202. A further 130
  importer and configuration pairs stopped solely because the target
  lacks an unconditional binder. These two counts size later rows.

## Product evidence

B1 reproduced the accepted seed sets at SHA-256
`0b378235481ca7fc25a4a08cb638bb50700713ceeb99c350ddcd206ffcbd78aa` and every complete reached file set at
`a2073dafe0e5310238b63b17c68439394b11462e87d9d236f668962c9e05b0c6` across the 190 subject and configuration
runs. The test replay used the F132 inventory bounds and the product's
file selector, reader, package expansion and graph. The command fixtures
exercised the public limits.

B2 graded all 5,954 complete product closures, with
598 in each best configuration. There were zero missing,
extra or ungraded complete sets. The product reproduced all
73,330 file verdict identities and states. Native Go graded
68,961, with zero disagreements and zero definite
verdicts on native-invalid files. The configured seed rule stopped all
8,600 out or undecided seeds and 41,350 test
seeds.

B3 compared the CLI graph walks and direct reads on all 19 development
pins. Standard output, standard error and status matched the exact base
in 546 unchanged CLI invocations. Tailscale's
`facts` read reached the 30-second cutoff and returned 1,177 dependency
rows on the base and 1,139 on the candidate. Repeating the base returned
1,160. Each common dependency prefix and every other field matched.
On the same root, the stock closure reported the same graph and reached
a different point in the tree read before its cutoff. Repeating the base
also moved that cutoff. The facts read and the seven queries using the
shared graph loader produced identical bytes with a matched three-minute
test deadline. The public cutoff is 30 seconds. The closure usage and
schema include the new option and field.

B4 validates the default and configured JSON and pins configured JSON
and DOT with goldens. A source scan enforces the build-context exclusion.
B5 records 39 synthetic cases in
3 native configurations, with
71 definite file verdicts compared. These
tests cover file names, header boundaries, cgo, package refusal, seed
stoppers and request scope. B6 rejects five mutations of the observed
file sets and seed verdicts. An explicit configuration produced the same
bytes after GOOS, GOARCH and CGO_ENABLED changed in the process.

Cold review added a control that supplies the SDK with source bytes
different from the configured tree bytes. Only a build comment in the
actual selected source earns a header site. Separate controls bound the
assignment work when a fixed target masks dotted tags and preserve
genuinely undecided expressions and repeated-tag tautologies. The revised
product reproduced the 190 seed and closure reports and all 73,330 file
verdicts byte-for-byte.

## Independent holdout

F142 fixes the complete-seed yield at 41.4% and the graded file-verdict
share at 94.0%. The native-only preflight must project 60 complete seeds
pooled and 10 in each of at least two subjects, and show that 2,000
graded verdicts are reachable. The grade requires 30 complete seeds
pooled, at least five in each of two subjects, and 2,000 graded verdicts,
with zero disagreements. The operator enrolls the public product pin
from `git ls-remote` and checks the preflight before running the product.
Development evidence leaves the existing closure capability state in place.

The [F162 holdout reading](lx-73f-go-holdout.md) records the independent
PASS across all ten configurations.
