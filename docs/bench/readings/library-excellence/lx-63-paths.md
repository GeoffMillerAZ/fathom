LX-63 verdict: PASS

A tracked path is data, never a pattern. The dependency reader and the path-filter inventory
now admit every tracked path that is valid UTF-8 with no control character (below U+0020 or
U+007F), no empty, `.` or `..` component, within the existing 512-byte limit. Written
operands (import specifiers, include and embed operands, pack targets, path-filter map
entries) keep the grammar they had. All **56 of 56** tracked files that the reader refused
by name on the seven pinned TypeScript and JavaScript subjects are now read. No existing
golden changed.

## Inventory: where the library refused or skipped a path by character class

The written-operand grammar is `^[A-Za-z0-9._@+~ -]+(/[A-Za-z0-9._@+~ -]+)*$`, called
*token* below. "Tree" means a tracked path the walk or the caller supplies. "Operand" means
text spelled inside a source or configuration file.

| File | Function | Class admitted before | Guards | After LX-63 |
|---|---|---|---|---|
| `pkg/lang/deps/result.go` | `validPath` | token, ≤ 512 bytes, `fs.ValidPath` | both, by call site | Kept as the operand grammar; new `validTreePath` beside it |
| `pkg/lang/deps/reader.go` | `validateInput` (`ReadFile`, `ReadFiles`) | token | tree (`Input.Path`) | tree rule |
| `pkg/lang/deps/reader.go` | `WithDeclaredEdges` | token | tree (`Edge.From`) | tree rule |
| `pkg/lang/deps/result.go` | `validEdge` (file and directory targets) | token | tree (resolved `Edge.To`) | tree rule |
| `pkg/lang/deps/result.go` | `safeRaw` | token without space | operand (`Edge.Raw`) | unchanged |
| `pkg/lang/deps/reader_fs.go` | `repositoryFS.Stat` / `Open` | token | tree (every probe) | tree rule; the Dockerfile reader's view keeps token on every probe |
| `pkg/lang/deps/tsjs_locality.go` | `tsjsPackageInventory.load` | token | tree (directory walk for package absence) | tree rule |
| `pkg/lang/deps/tsjs_config.go` | `tsjsRead.probe` | token | tree (joined candidate) | tree rule |
| `pkg/lang/deps/tsjs_config.go` | `tsjsJoin` | token over the joined path | both (tree directory + written operand) | token over the join, or token characters in the operand and the tree rule over the join |
| `pkg/lang/deps/tsjs_resolve.go` | `tsjsWithin` | token | tree | tree rule |
| `pkg/lang/deps/tsjs_resolve.go` | `resolve` (bare specifier) | token | operand | unchanged |
| `pkg/lang/deps/tsjs_resolve.go` | `tsjsPackageName`, `tsjsPackageToken` | token, package-name class | operand | unchanged |
| `pkg/lang/deps/tsjs_package.go` | exports target | token | operand | unchanged |
| `pkg/lang/deps/go.go` | `readGo` import path | token, `module.CheckImportPath` | operand | unchanged |
| `pkg/lang/deps/go.go` | `resolveEmbed` | token, `module.CheckFilePath` | operand | unchanged |
| `pkg/lang/deps/go.go` | `packageSources` sibling files | token | tree (package directory walk) | tree rule |
| `pkg/lang/deps/python_paths.go` | module binding head | token | operand | unchanged |
| `pkg/lang/deps/dockerfile_context.go` | `walkSource` directory member | token | tree | unchanged (ceiling below) |
| `pkg/lang/deps/pack.go` | `addPackTarget` | token (through `Stat`) | operand (pack `repo-path` target) | token, now checked at the site |
| `pkg/lang/deps/boundaries/evidence.go` | `validDependencyPath` | token | tree and operand | out of scope (another lane); fails closed, see below |
| `pkg/lang/deps/boundaries/glob.go` | `pathPart`, `externalPart` | glob class | operand (rule patterns) | out of scope |
| `cmd/fathom-lang/pathfilters_map.go` | `validPathFilterPath` | token, not VCS | operand (`--map` file, map entries) | unchanged |
| `cmd/fathom-lang/pathfilters_graph.go` | `readPathFilterDependencies` inventory filter | token, not VCS | tree | new `validPathFilterTreePath` (tree rule, not VCS) |
| `cmd/fathom-lang/pathfilters_map.go` | `pathFilterWorkflow`, `pathFilterJob` | workflow and job classes | operand | unchanged |
| `pkg/lang/deps/tsjs_config.go`, `tsjs_jsdoc.go`, `dockerfile.go`, `pkg/lang/view/kubernetes_links.go` | other expressions | names, tags, images, labels | operand | unchanged |
| `pkg/lang/view/tree.go` | `listTree` | any name; skips only VCS metadata and non-regular entries | tree | already literal; unchanged |
| `pkg/lang/view/inventory.go`, `links*.go`, `cmd/fathom-lang/links.go` | `fs.ValidPath` only | structural | tree or operand | already literal; unchanged |

## Counts on the seven pins

Pins from `calibration/oracles/deps-tsjs/pins.json`. Each count comes from
`git ls-tree -r -z` on a scratch clone at the pinned commit, regular blobs (100644, 100755)
only. Symlinks (3) and git links (4) keep today's handling. The before and after columns run
`fathom-lang deps -root <clone> -- <path>` on each such file, from the parent commit and
from this change.

| Subject | Tracked regular files | Out-of-token files | Out-of-token directories | Refused before | Read after | Causes (files per character) |
|---|---:|---:|---:|---:|---:|---|
| fp-ts `669cd3ed` | 431 | 0 | 0 | 0 | 0 | none |
| rxjs `72bc9219` | 1,308 | 0 | 0 | 0 | 0 | none |
| react-bootstrap `8b1cb721` | 629 | 0 | 0 | 0 | 0 | none |
| eslint `a438ec39` | 2,362 | 9 | 5 | 9 | 9 | `{}` 5, `[]` 2, `,` 2 |
| openlayers `88fc4456` | 2,330 | 0 | 0 | 0 | 0 | none |
| webpack `5a106753` | 19,668 | 45 | 14 | 45 | 45 | `#` 15, `()` 14, `'` 6, `[]` 3, `{}` 2, `&` 2, `,` 1, non-ASCII 2 |
| headlessui `d13526d0` | 478 | 2 | 1 | 2 | 2 | `[]` 2 (`[...slug]`) |
| Total | 27,206 | **56** | **20** | 56 | **56** | |

The brief counted four affected subjects. This census finds three. The other four have no
out-of-token tracked path at their pins.

### Package-absence proof

A directory with an out-of-token name used to stop the TypeScript package inventory with
`unsupported-construct`. That blocked every absence proof in the tree. Unknown-code totals
over every tracked TypeScript and JavaScript file with an in-token path:

| Subject | Files | Complete before → after | `unsupported-construct` | `external-unpinned` | `unresolved-alias` | `parse-error` |
|---|---:|---|---|---|---|---|
| headlessui | 383 | 8 → 8 | 475 → 368 | 11 → 67 | 277 → 327 | 42 → 42 |
| eslint | 1,485 | 1,197 → 1,197 | 154 → 145 | 534 → 534 | 45 → 45 | 8 → 17 |
| webpack | 15,070 | 82 → 82 | 21,850 → 21,850 | 57 → 57 | 5,891 → 5,891 | 398 → 398 |

On eslint, the inventory now reaches deliberately malformed fixture manifests and reports
`parse-error` instead of `unsupported-construct`. On webpack, another stopper ends the
inventory first, so nothing changes.

## Bars

- Every path that rule 2 counted as skipped by name is read after the change: **56 of 56**. MET.
- No existing golden changed: `go test -race` passes on `./pkg/lang/deps/...`,
  `./cmd/fathom-lang` and `./pkg/lang/view`. MET.
- Round-trip fixtures and the property test pass. `TestTreePathReadsLiteralNames`,
  `TestTreePathPropertyGeneratedNames` (64 rounds of generated names, fixed seed) and
  `TestTreePathKeepsAbsenceProof` cover the deps JSON. `TestTreePathDepsJSONRoundTrip` covers
  deps JSON and the `-export` rows. `TestTreePathRowsRoundTrip` covers extract `-rows`. The
  fixtures include `[...slug]`, `(group)`, `{a,b}`, `#hash`, `日本語`, a space, an apostrophe, a
  double quote, a comma and a backslash. MET. There is no DOT output on main.

## Changed test fixtures

The COV instrument tests used `bad[name].js` and `bad[case].ts` as their sample of an input
the reader refuses. Under this ruling, both names are read. The fixtures now use a DEL
character (`bad\x7fname.js`, `bad\x7fcase.ts`), which the tree rule still refuses. The tests'
intent is unchanged. Live COV re-runs on eslint, webpack and headlessui will count fewer
`RejectedInputs` than their committed readings.

## Ceilings

- **Dockerfile context.** The context walk and its literal `COPY` operands share one probe
  route, and that route cannot tell an operand component from a matched tree entry. Its view
  keeps the token grammar on every probe, so its output is unchanged. The reader is
  detect-only.
- **Boundaries** (`pkg/lang/deps/boundaries`, owned by another lane). `validDependencyPath`
  keeps the token grammar. A governed file whose import now resolves to a literal-named target
  loses that edge and reads unverified. Before, the same import gave an unknown, which also
  reads unverified, so the verdict does not change. Out-of-token files remain ungoverned.
