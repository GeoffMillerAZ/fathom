# LX-40e · Reverse Go file closure

LX-40e verdict: PARTIAL

## Reverse completeness ruling

For a single unnamed root with only dependency arcs and an explicit
`import` or `import,embed` filter, follow the same proven membership
arcs in both directions. In reverse a member reaches its directory,
then the files that import that directory. Follow a second package
the same way. Keep the original orientation of the reported arcs.
The claim concerns written file paths. To ask about entire packages,
use the [separate package walk](../library-platform/lp2-60a-go-reverse.md).

A directory can lose its stop only when the forward reader can list
its members. Keep every independent inward stop outside the reached set.
At bounded depth also keep any inside stop that could put an outside
node within the limit. Apply the existing `complete` and `tree_complete`
rules. The union marks conditional arcs. It does not select a build.
Named roots, the default kinds and the forward-only `-go-config` scope
are unchanged.

In the CLI control, `lib/a.go` reaches `mid/use.go` in two hops and
`app.go` in four. A depth of two cuts the second path. The independent
manifest stop keeps both flags false. With both the manifest and the
member as seeds, the same fixture certifies the exact joint set. A
separate embedded asset reaches the app in five hops. Tests also cover
refused directories, test files, row output and the stoppers command.

## Initial native reading on 2027-01-01

Use the four public [LP2-122 pins](../library-platform/lp2-122-go-any-build.md)
with Go 1.27.4 on darwin/arm64. Set `FATHOM_GO_CONFIG_CORPUS` to the
parent of the four checkouts and run the following command.

```sh
go test -race -count=1 -v ./cmd/fathom-lang -run '^TestReverseGoPackage'
```

For each ordinary file reported by offline `go list` on linux/amd64
(cgo off), darwin/arm64 (on) and windows/amd64 (off), compare the
unbounded import-only reverse union with the native dependents of
that file. Cross-check written imports against the package import
list. Project union paths onto ordinary files active in that setting.
Exclude test-only paths and steps through inactive files from both
sides. Use explicit Go reader trust. Ignore only Git metadata when
checking inventory skips.

The minimum was 500 seed and setting pairs, no unsupported active
paths and exact membership for any walk claiming either completeness
flag. Count omissions even on partial walks. The synthetic control
detects a missing package step and an invented importer. The public
replay also checks each active import through a directory directly.

| Project | Seeds | Nonempty native sets | Exact nonempty sets | Native pairs | Found | Missed | Extra |
|---|---:|---:|---:|---:|---:|---:|---:|
| chi | 108 | 21 | 21 | 126 | 126 | 0 | 0 |
| client_golang | 217 | 175 | 63 | 2,787 | 399 | 2,388 | 0 |
| cobra | 54 | 39 | 0 | 195 | 0 | 195 | 0 |
| gin | 150 | 147 | 147 | 444 | 444 | 0 | 0 |
| Total | 529 | 382 | 231 | 3,552 | 969 | 2,583 | 0 |

None of the 529 single-file walks claimed either completeness flag.
This pool establishes positive paths and exposes omissions. It cannot
establish accuracy on complete public walks. Before the main module
exclusion fix only 570 pairs were found. The two `client_golang`
directories `prometheus` and `prometheus/collectors` contain excluded
generators and remain unexpanded. Cobra declares Go 1.15 and has
requirements that can hide another provider. Keep these refusals.

## Generator replay on 2027-01-01

A package with a generator guarded by `//go:build ignore` can still
supply ordinary files. Under `-any-build`, a valid listing now contributes
the admitted member paths and keeps `directory-dependency`. The excluded
generator supplies no member path. The SDK's `GoPackageMembers` map
continues to list settled directories only. An invalid build header,
mixed package, conflicting target or uninspectable member still prevents
expansion. The unconfigured and single-configuration walks are unchanged.

The second bar required every pair for chi, client_golang and gin, no
extra dependents or unsupported active steps, no incorrect complete set,
and intact directory stops. Keep all four projects in the totals.
The same native command and pins gave the following results.

| Project | Seeds | Exact nonempty sets | Native pairs | Found | Missed | Extra |
|---|---:|---:|---:|---:|---:|---:|
| chi | 108 | 21 | 126 | 126 | 0 | 0 |
| client_golang | 217 | 175 | 2,787 | 2,787 | 0 | 0 |
| cobra | 54 | 0 | 195 | 0 | 195 | 0 |
| gin | 150 | 147 | 444 | 444 | 0 | 0 |
| Total | 529 | 343 | 3,552 | 3,357 | 195 | 0 |

The two directories contained 35 and six admitted members in the union.
Forward walks reached all 97 active file and setting pairs (32 Linux,
33 Darwin and 32 Windows). Neither generator became a member. Both
directories kept their stop in each setting. The 529 reverse walks
again returned zero complete or tree-complete answers. For example,
a CLI walk from `prometheus/registry.go` reached 57 nodes and reported
44 stoppers, including workflow files, documentation and manifests.
Removing a manifest stop alone would not establish completeness.

In a local darwin/arm64 build with Go 1.27.3, CGO_ENABLED=0, `-trimpath`
and `-ldflags='-s -w'`, both CLI builds linked the same 260 nonstandard
packages. The stripped binary changed from 54,228,034 to 54,228,050 bytes.
This comparison measures the generator change against the initial reverse
walk. It adds no package.
