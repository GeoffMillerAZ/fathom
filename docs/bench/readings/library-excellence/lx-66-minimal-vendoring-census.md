LX-66 verdict: CEILING
C1 missing / extra truth packages, pooled over 3 subjects and 1,847 truth packages: part one 1,847 / 0 (a ceiling by construction); part two 19 / 0.

# LX-66 minimal vendoring: the count before build

Row LX-66 of [the library excellence plan](../../../plans/library-excellence.md), design
[minimal vendoring](../../../design/minimal-vendoring.md) (use case U19). Development subjects only: nothing
here is a holdout, and none is owed by this census. A holdout is owed by LX-67 when it grades `needs`.

## 1. The count

Instrument: `pkg/lang/deps/lx66_vendoring_census_test.go`, opt-in (`FATHOM_LX66_CENSUS=1`), skipped without it.
It reads with the Go dependency reader as it is on main under `TrustUnmeasured("go")` (the Go reader is an
unmeasured dialect: this whole reading is labelled **trusted unmeasured**). Reach is the forward directory closure
taken from `depgraph.Dependents` over reversed units; no second graph is written. No product code changed.

### C1 subjects with native truth

Pins: `calibration/oracles/lx-vendoring/pins.json`, registered before the first run. Rule: the highest
`vMAJOR.MINOR.PATCH` tag with no prerelease suffix, peeled. Each has a root `go.mod` and a committed `vendor/`,
so no substitute was needed.

| Subject | Tag | Commit | Truth packages |
|---|---|---|---:|
| runc | v1.6.0 | `8445dfbfd07c1253fbe1264277655037e62bb1d6` | 54 |
| containerd | v2.4.3 | `4c315d1b6e22360ebab31214e9e4302f503988df` | 738 |
| buildkit | v0.35.1 | `412cc86ad3c4252b82e929f9b1b1ad167376ded8` | 1,055 |

Truth is the package lines of `vendor/modules.txt`. It is used because `go mod vendor -o SCRATCH` at each pin
(go1.27.3, `GOTOOLCHAIN=local`, a scratch module cache, the network used for that one preparation step only)
reproduced all three files byte for byte. Roots are every main-module package directory (no `testdata`, no `.`
or `_` directory, no nested module) read with its `_test.go` files and under every constraint, because the reader
evaluates none.

**Part one, the reader as it is on main.** A ceiling by construction: with `vendor/` beside `go.mod`, the reader
sets the module ambiguous, so every import is an unknown and the closure reaches no vendored package.

| Subject | Main-module files | Import sites | Resolved | Unknown by code | Complete files |
|---|---:|---:|---:|---|---:|
| runc | 180 | 1,067 | 0 | `unresolved-alias` 1,062, `unsupported-construct` 5 (`import "C"`) | 0 |
| containerd | 1,252 | 10,146 | 0 | `unresolved-alias` 10,146 | 0 |
| buildkit | 1,111 | 9,289 | 0 | `unresolved-alias` 9,289 | 0 |

Missing 54, 738 and 1,055 (all of truth), extra 0. Part one never counts toward the gate.

**Part two, a vendor resolver harness.** A test-only resolver passed through `WithResolver("go", ...)`: an import
maps to `vendor/<path>` when that directory exists, a main-module import to its directory, a standard-library
import to the runtime, anything else stays `unresolved-alias`. It is a harness and is never shipped.

Extra 0 holds by construction, not by measurement: the harness resolver maps an import only to an existing
`vendor/<path>` directory, only `vendor/` directories are counted, and `go mod vendor` writes only the packages
`modules.txt` lists. The harness records the `vendor/` directories that hold a `.go` file and are not truth
packages: 0 for runc, 0 for containerd and 0 for buildkit, so extra cannot exceed 0. Missing is the informative
number: import extraction across every constraint re-finds every vendored package except the 19 reached only from
`tool` directives. Part two does not show precision against a provider that is not pruned, module selection,
major version suffixes, `replace`, or the reader's own resolution (the harness, not the reader, maps each import).

| Subject | Truth | Reached | Missing | Extra | Closure files | Complete files | Closure reads complete |
|---|---:|---:|---:|---:|---:|---:|---|
| runc | 54 | 54 | 0 | 0 | 875 | 0 | no |
| containerd | 738 | 738 | 0 | 0 | 5,388 | 0 | no |
| buildkit | 1,055 | 1,036 | 19 | 0 | 6,333 | 0 | no |
| Pooled | 1,847 | 1,828 | 19 | 0 | 12,596 | 0 | none |

The 19 buildkit misses are the three protoc plugins the root `go.mod` names in its `tool` block
(`protoc-gen-go-vtproto`, `protoc-gen-go-grpc`, `protoc-gen-go`) and the 16 vendored packages only they import
(vtprotobuf `features/...` and `generator/...`, protobuf `compiler/protogen`, `types/pluginpb`,
`types/dynamicpb` and four more). Each is reached only from a `tool` directive. No unknown on the path explains
any of them: the reader validates a `tool` directive but emits neither an edge nor an unknown for it. That is a
silent miss, not a disclosed one, and LX-67 must close it (an edge from `go.mod` to the tool package, or an
unknown).

Unknowns on the part two closures, by code (occurrences; files carrying the code):

| Code | runc | containerd | buildkit |
|---|---|---|---|
| `unsupported-construct` | 102,029; 875 | 149,768; 5,388 | 147,924; 6,333 |
| `unbounded-glob` (all on `//go:embed` operands) | 1; 1 | 2; 2 | 5; 5 |
| `unresolved-alias` | 0 | 0 | 4; 3 |

`unsupported-construct` split by what it names (distinct file or site):

| Class | runc | containerd | buildkit |
|---|---:|---:|---:|
| the `vendor/` directory beside `go.mod` (on every closure file) | 1 | 1 | 1 |
| a package file with a build constraint, cgo, a conditional name or another package clause | 584 | 1,930 | 1,893 |
| a `//go:` directive or `+build` line | 4,298 | 17,354 | 20,144 |
| the reading file's own conditional name | 445 | 1,126 | 1,100 |
| a native companion file (`.c`, `.s`, `.h` and the like) | 45 | 94 | 100 |
| `import "C"` | 15 | 16 | 12 |

The four buildkit `unresolved-alias` sites are `github.com/tonistiigi/llb-gobuild` in `examples/gobuild/main.go`
(not vendored: that file builds under the `ignore` constraint) and three `encoding/json/v2` and
`encoding/json/jsontext` imports in vendored Prometheus files under a `go1.27` constraint: the pinned runtime
inventory does not list those two packages.

### C2 this repository's mirrors

Counted at main `9b44007aa951824b5d1629880dd7394c8dae05b7`. At that commit the agentic-kit mirror had **not**
been reduced: it holds all 2,454 files. The app-kit mirror holds 317 files, exactly `third_party/app-kit.keep`.
The harness recomputes the script's four sources: (a) and (b) with `go list` over its five platforms
(`GOPROXY=off`, after a `go mod download` preparation step), (c) with the script's `git grep` pattern, and (d)
with its identity list. For app-kit the union equals the keep file with zero disagreements, so the harness
reproduces the script.

Library reach: `deps` (imports and embeds, the closure above, built-in resolution) and every path reference that
`lang.Reader` emits with strategy `repo-path` from the files the text search finds. The `links` view adds nothing
here: its families are Compose, GitHub Actions, Kubernetes and Kustomize, and no citing file is in one.

| app-kit source | Kept | Reached by `deps` | Reached by path references | Only the script |
|---|---:|---:|---:|---:|
| (a) and (b) `go list` packages and embeds | 242 | 242 | 0 | 0 |
| (c) text search | 137 | 68 | 0 | 69 (61 `.go`, 2 `.cue`, 2 `.md`, 1 `.css`, 2 `*.upstream`, `.vendor-commit`) |
| (d) identity files and `fathom-pack/` | 12 | 0 | 0 | 12 |
| All kept files | 317 | 242 | 0 | 75 |

| agentic-kit source | Kept | Reached by `deps` | Reached by path references | Library reach | Only the script |
|---|---:|---:|---:|---:|---:|
| (a) `go list -deps -test` packages and embeds | 152 | 152 | 0 | 152 | 0 |
| (c) text search | 45 | 13 | 1 | 14 | 31 (14 `.md`, 4 `.sh`, 2 `.go`, 2 `.yml`, 3 `*.upstream`, 6 others) |
| (d) identity files and `fathom-pack/` | 14 | 0 | 0 | 0 | 14 |
| All kept files | 189 | 152 | 1 | 153 | 36 |

The one file reached only by a path reference is `third_party/agentic-kit/docs/plans/2026-07-fathom-asks.md`,
and it is why the library's reach (153, `deps` or a reference) is one higher than `go list`'s 152. The harness
asserts that the `deps` total, the kept files reached only by a reference and the script-only total add up to the
kept total, for both mirrors.

For agentic-kit, "kept" is the script's rule applied to that mirror (there is no keep file): 189 of 2,454 files.
`deps` reaches 30 agentic-kit and 51 app-kit package directories, and no mirror file outside the kept set.
Every file `go list` finds, the reader reaches too. What only the script finds is prose: paths written in Markdown
code spans, shell scripts, JSON and CSS, which no library reader emits as a reference today, plus the identity
rule. The 61 app-kit `.go` files in (c) are Go files named as text outside the deps closure.

The `deps` closures are not complete either: app-kit 99 of 177 closure files complete (`external-unpinned` 106
occurrences on 48 files, `unsupported-construct` 94 on 47), agentic-kit 142 of 152 (`unsupported-construct` 20 on
10).

### C3 sizes for the later rows

- **Embeds.** C1 closures: 1, 3 and 3 resolved embed edges, and 1, 2 and 5 embed operands unknown, all
  `unbounded-glob`. C2: 83 embed targets inside the app-kit mirror with no embed unknown; none in agentic-kit.
- **Files outside the provider that name a provider path**, by file type (files; path mentions):
  app-kit 15 files (`.md` 8, `.sh` 2, `.json` 2, `.css` 1, `.txt` 1, `.yml` 1; 113 mentions);
  agentic-kit 59 files (`.md` 42, `.json` 12, `.cue` 1, `.sh` 1, `.toml` 1, `.txt` 1, `.yml` 1; 118 mentions).
  Of these, `lang.Reader` turns 0 (app-kit) and 1 (agentic-kit) into a `repo-path` reference into the mirror.
- **CUE**: not available. No CUE dependency reader exists on main. Counting CUE imports would need a reader in
  `pkg/lang/deps` that resolves an import path through `cue.mod/module.cue` to a package directory and discloses
  registry imports as external. That belongs to LX-69.

## 2. The gate, fixed before the count

GO only if at least one subject's part two closure reads complete and misses zero truth packages there, and no
subject misses a truth package where its closure reads complete. No closure reads complete (0 of 12,596 closure
files), so the verdict is **CEILING**. Part one did not count.

Part two, like part one, is a ceiling by construction on these subjects: the gate could not have returned GO
whatever the closures reached. The reader's module configuration emits the `vendor/` directory unknown on every
file whatever resolver is passed, and every `_test.go` root carries its own conditional-name unknown. The harness
records both: closure files with no `vendor/` directory unknown, 0 of 875 (runc), 0 of 5,388 (containerd) and 0
of 6,333 (buildkit); root `_test.go` files with no own-name unknown, 0 of 40, 0 of 351 and 0 of 319.

Unknown codes ranked by the closures each stops (of 3), and the closures it stops alone:

| Code | Closures stopped | Stopped alone |
|---|---:|---:|
| `unsupported-construct` | 3 | 0 |
| `unbounded-glob` | 3 | 0 |
| `unresolved-alias` | 1 | 0 |

Within `unsupported-construct`, each of the six classes in C1 stops all three closures. Setting aside the one
`vendor/` unknown per file leaves every closure stopped by build constraints, `//go:` lines and conditional file
names, which the reader marks unknown because it evaluates no constraint.

## 3. What the ceiling says for LX-67

With a vendor mapping, the closure re-finds 1,828 of 1,847 truth packages; extra 0 holds by construction (part
two above), so this measures recall against a pruned provider and nothing about precision. The 19 it misses come
from one silent gap, the `go.mod` `tool` directives. What fails is completeness. N4 reads
imports under every constraint but `ignore`, so a `needs` view needs no constraint evaluation to be complete: it
needs the reader's constraint, directive and conditional-name unknowns to be decided for the union reading (with
`ignore` the one constraint to evaluate), vendored resolution in place of the vendor-directory unknown, a `tool`
directive edge, and a decision on `import "C"` and native companions under the unit rule. Those are reader changes,
outside this lane. This row stays open.
