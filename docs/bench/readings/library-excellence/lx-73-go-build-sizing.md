# Go package unions and configured direct reads

Measured 2027-01-01 with Go 1.27.4 on darwin/arm64. This uses the
[four public LP2-122 pins](../library-platform/lp2-122-go-any-build.md).
The earlier [F142 reading](lx-73f-configured-go-closure.md) used 19
development pins and a separate holdout. These counts stand on their
own. They do not change the configuration list or promote a reader.

## Replay

Use clean checkouts named `chi`, `client_golang`, `cobra` and `gin` in
one directory. With that directory in `DIR`, run

```sh
FATHOM_GO_CONFIG_CORPUS="$DIR" FATHOM_ANY_BUILD_CORPUS="$DIR" \
  go test -race -count=1 -v ./pkg/lang/deps \
  -run '^TestGoBuildSizing|^TestGoAnyBuild|^TestGoDirectoryMembers|^TestGoUnion'
go test -race -count=1 ./pkg/depgraph/compose ./cmd/fathom-lang \
  -run 'TestReachWitness|TestGoPackage|TestClosureAnyBuild|TestClosureExpandsUnconditionalGoPackages'
```

The native list runs offline with read-only modules. Each project has
its own root. Ordinary files are the union of GoFiles and CgoFiles,
excluding tests. A synthetic control changes the target and a custom tag
independently. Another rejects a missing import, an extra import and a
wrong local target.

## LX-73n · Wider settings and individual tags

LX-73n verdict: SIZED

Start with the ten LX-73f settings. For each GOOS and GOARCH in
`go tool dist list -json`, use cgo off and also cgo on where supported.
The 47 pairs yielded 88 settings. Native Go accepted 347 of 352
project and setting pairs for this comparison. Five client_golang runs
required external linking with cgo off. The entire project listing was
withheld for android/386, android/amd64, android/arm, ios/amd64 and
ios/arm64. The family of supported named settings had no refusals.

| Project | Ten settings | Wider settings | Additional with tags | Directory union |
|---|---:|---:|---:|---:|
| chi | 36 | 36 | 2 | 38 |
| client_golang | 76 | 77 | 0 | 81 |
| cobra | 19 | 19 | 0 | 19 |
| gin | 50 | 50 | 5 | 55 |
| Total distinct ordinary files | 181 | 182 | 7 | 193 |

The extra file was `prometheus/process_collector_not_supported.go`.
For each tag below, compare against each of the same ten named settings
without extra tags. Additions and drops count file and setting pairs.

| Project | Tag | Settings changed | Added | Dropped |
|---|---|---:|---:|---:|
| chi | tinygo | 10 | 20 | 30 |
| client_golang | interactive | 0 | 0 | 0 |
| gin | appengine | 10 | 10 | 0 |
| gin | go_json | 10 | 10 | 10 |
| gin | jsoniter | 10 | 10 | 10 |
| gin | nomsgpack | 10 | 10 | 30 |
| gin | sonic | 10 | 10 | 10 |

The tags name command-line inputs. No alternative compiler, tag
combination or executable build was graded. Extra tags changed the
ordinary file set more than extra platforms did here. Revisit explicit
tag selection first if a caller needs one of these builds.

## LX-40f · Conditional directories

LX-40f verdict: DECIDED

Keep the existing LP2-122 representation. In any-build mode, a package
node has a `package-member` arc per admitted ordinary file. Mark each
conditional member arc with `build_tagged`. A caller needing one
specific build must use the configured walk. A union path can join
conditions that no single build satisfies.

In the 37 observed package directories, the SDK listed 193 members,
33 conditional, including every one of the 189 distinct native files.
Two directories contained only conditional members. The four members
outside the probes all came from client_golang. Two require `!go1.17`
and two require `js && !wasm`. This measures the union in directories
Go listed, without claiming every member builds on this toolchain.

The graph now marks an explicitly requested package's conditional
members even when no import names it. A conflicting suffix and header
retain the directory stop. The earlier CLI emitted a path to a
Windows-only file named `a_linux.go`. The regression requires that path
to be absent and the directory stop to remain. The toolchain's
header-only inventory used for module requirements stays intact.

## LX-73p · Direct dependencies

LX-73p verdict: SIZED

Pass the same native-selected file inputs to the SDK with
`TrustUnmeasured("go")`, first on the plain tree and then through
`WithGoBuildConfig`. Compare each source's written imports using
`go/parser` and each package's aggregate with `go list`. Exclude the
pseudo-import C. Check in-tree imports against the native directory
for that import path. A certified set requires either a whole file
read or import in `CompleteKinds`.

| Project | File and setting pairs | Whole in either run | Plain certified | Configured certified | Exact sets in each run |
|---|---:|---:|---:|---:|---:|
| chi | 360 | 0 | 330 | 280 | 360 |
| client_golang | 724 | 120 | 160 | 160 | 394 |
| cobra | 180 | 0 | 70 | 78 | 130 |
| gin | 500 | 30 | 460 | 500 | 500 |
| Total | 1,764 | 150 | 1,020 | 1,018 | 1,384 |

All certified import sets agreed. Both runs left 380 unmatching sets
uncertified. The configured directory selector settled membership for
1,300 file and setting pairs with zero disagreements. Intersecting
that set with certified imports gives 930 plain and 928 configured.
An exact written set alone does not prove package membership or
resolution of external modules.

The configured read gained 40 certifications on four gin files and
eight on cobra's `command_notwin.go`. It lost 50 on five chi middleware
files that import the root package, where dotted release tags remain
undecided. Keep `-go-config` scoped to its existing consumers. This
reading gives no net gain for a new direct-read CLI option.

### Replay after binding the main module on 2027-01-01

With the same inputs, [the exclusion fix](../library-platform/lp2-122-go-any-build.md#main-module-exclusion-replay-on-2027-01-01)
raises exact import sets for `client_golang` from 394 to 724 in each
run. Whole reads there rise from 120 to 160 and certified imports from
160 to 200. Each run now has 190 whole reads and 1,714 exact sets out
of 1,764. Plain and configured certify 1,060 and 1,058 sets respectively,
including 970 and 968 with settled directory membership. All certified
sets agree. The 50 remaining differences are in cobra. The comparison
between the two modes and the CLI decision are unchanged.

## LX-73m · Release tags under the module's Go line

LX-73m verdict: SIZED

For the ten named settings, take the package's governing Go version from
`go list`. Read ordinary and ignored non-test sources in listed packages.
Consider a single modern `go1.N` constraint, optionally negated, on a
source without cgo or a platform suffix. Where the module requires Go
1.21 or later, the minimum toolchain decides a release at or below that
line. A newer release remains undecided because the actual toolchain may
be newer. Mixed expressions and patch-level or unrelated dotted tags
stay outside this measurement.

On client_golang, the go 1.23.0 line settled five `go1.17` sources in
and two `!go1.17` sources out per setting. Native Go agreed on all 50
included and 20 excluded pairs. The 40 pairs from chi involved a go
1.20 line and mixed expressions with `tinygo`. All stayed undecided.
Cobra and gin had no qualifying release expression. A control checks that
the native list supplies both the module line and ignored sources.

The [earlier F142 K5 reading](lx-73f-configured-go-closure.md#frozen-development-count)
reported 202 pairs stopped solely by release tags on its own pool. This
replay measures header decisions only. It cannot establish that lifting
a particular stop would make an entire package or closure complete.
Production still leaves dotted tags undecided.

## LX-73r · Packages without an unconditional binder

LX-73r verdict: SIZED

[F142 K5](lx-73f-configured-go-closure.md#frozen-development-count)
counted 130 importer and setting pairs stopped solely by the absence
of an unconditional binder. The four-project union above found two
directories with exclusively conditional members. The counts use
different units and different inputs. The named configuration still
requires an unconditional binder.
