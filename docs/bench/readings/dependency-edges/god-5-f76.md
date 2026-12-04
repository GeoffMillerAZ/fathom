Verdict: CEILING. The F76 harness newly completes 81 files across the two former holdout subjects against the F72 floor of 100. Native truth confirms every binding on those 81 files.

# GOD-5 F76 · Go workspace census with module-equivalent directives

The [first GOD-5 reading](god-5.md) records the F73 exact-core model and
its 0/100 ceiling. F76 changes one part of that test-only model. It
applies the production module-file checks to the workspace's parsed
`go` and `toolchain` directives. A Go floor above the native pin still
refuses the workspace. A syntactically accepted `toolchain` directive
can participate in the `use`-only model. All other workspace refusals,
the import projection and the native adapter use the F73 measurement
rules.

The pinned etcd file `api/authpb/deprecated.go` reads complete under
the amended harness and incomplete with the baseline reader. This
race-enabled real-subject preflight ran before the single amended
census. The synthetic cases separately cover accepted toolchain syntax,
a Go floor above the pin, malformed toolchain syntax, and the existing
workspace and independent import refusals.

## Count

Both arms use the same frozen tracked views and trusted-unmeasured Go.
The five input manifest digests and baseline counts match the first
census, and each of the four non-workspace subject rows matches it
exactly.

| Development subject | Selected | Only workspace or alias stoppers | Baseline complete | Modeled complete | Newly complete | Imports newly bound |
|---|---:|---:|---:|---:|---:|---:|
| cobra | 36 | 0 | 0 | 0 | 0 | 0 |
| cli | 737 | 0 | 336 | 336 | 0 | 0 |
| prometheus | 618 | 0 | 302 | 302 | 0 | 0 |
| caddy, former holdout | 389 | 0 | 54 | 54 | 0 | 0 |
| etcd, former holdout | 1,100 | 787 | 0 | 81 | 81 | 688 |
| Former holdout subtotal | 1,489 | 787 | 54 | 135 | 81 | 688 |
| Development total | 2,880 | 787 | 692 | 773 | 81 | 688 |

The stopper column describes the baseline. It requires a built-in
workspace unknown and admits only `unresolved-alias` as an additional
stopper. The 688 newly bound imports include 685 in files that still
have a stopper.

## Native comparison

Go 1.27.4 on darwin/arm64 used default workspace discovery, with
`GOWORK` unset and `GOENV=off`. It discovered the etcd workspace from
13 module directories. The two native contexts covered all 81 newly
complete files and yielded identical adapted truth.

| Context | Newly complete | Compared | Written import bindings | Missing | Wrong |
|---|---:|---:|---:|---:|---:|
| cgo off | 81 | 81 | 3 | 0 | 0 |
| cgo on | 81 | 81 | 3 | 0 | 0 |

Three of the newly complete files have a written import binding. The
other 78 have none. The comparison grades the whole newly-complete
population. The fixed coverage floor determines the ceiling.

## Remaining stoppers

Counts are distinct files per construct or code. A file may appear in
multiple rows.

| Stopper | cobra | cli | prometheus | caddy | etcd | Former holdout subtotal | All development |
|---|---:|---:|---:|---:|---:|---:|---:|
| `unresolved-alias` | 11 | 11 | 18 | 6 | 1,006 | 1,012 | 1,052 |
| Other `unsupported-construct` | 26 | 401 | 302 | 333 | 313 | 646 | 1,375 |
| `external-unpinned` | 9 | 0 | 41 | 13 | 0 | 13 | 63 |
| `unbounded-glob` | 0 | 0 | 1 | 0 | 0 | 0 | 1 |

The workspace ceiling attributed to the `toolchain` directive in F73
has no remaining files under F76. Workspace parse failure,
`replace`, an outside-tree use and a use without a module file each stop
zero files in this pool. The synthetic refusals retain those barriers.

## Reproduction

Use the pins and separate campaign directory described in the
[first reading](god-5.md). The first run used the F73 harness at
`f2ca6bcfb6ca1b63edaaa7367af30c7cfaed235b`. The F76 preflight ran
against a clean pinned source view. The subsequent census used fresh
copies of the same five pinned checkouts.

```sh
GOMAXPROCS=4 FATHOM_GOD5_WITNESS=1 FATHOM_GOD5_ROOT="$campaign" \
  go test -p 2 -race -count=1 -run '^TestGOD5(Harness|F76EtcdReachability)' -v ./pkg/lang/deps
GOMAXPROCS=4 FATHOM_GOD5_CENSUS=1 FATHOM_GOD5_ROOT="$campaign" \
  go test -p 2 -race -count=1 -run '^TestGOD5WorkspaceCensus$' -v ./pkg/lang/deps
GOMAXPROCS=4 python3 -B pkg/lang/deps/testdata/god5/native.py \
  "$campaign" "$development_cache" "$former_holdout_cache"
```

The figures describe the test-only harness. Go's public admission is
unmeasured. Public aggregate SHA-256
`def857faacde97b9c77d53ed5e484f824941359f92109c5c1526677f7ed59f52`.
