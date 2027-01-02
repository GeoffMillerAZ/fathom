# JavaScript and TypeScript dependencies in a unit graph

LX-41 JavaScript and TypeScript verdict: PARTIAL

## Answer

Use `fathom-lang rollup -script-edges -root DIR`, or call
`compose.RollupWithScriptEdges`. The report carries `script_edges: true`.
A package declaration and a source import can connect the same units.
They remain separate edge kinds. The default still gives LP2-233's
declaration-only workspace answer.

A file resolves to its [source unit](lx-41-script-membership.md). A data or
configuration target keeps its file id. An external unit collects distinct
nonempty versions written on the dependency edges. Two packages may supply
different versions. An empty pin list gives no version evidence. Neither
a range nor a package name is a resolved version.

`-dependents` follows both kinds of edge. An incomplete source anywhere
can hide an importer. A file embedded by Go keeps its own endpoint even
when the script belongs to a package. In that case the file answer names
the Go importers and carries `member-of-package`. Query the package for
script importers. If an embedded configuration file has both Go and script
consumers, a read limit in either graph can stop completeness.

## Comparison

Apply LX-41 rules 7, 10 and 12 to the same six [public npm revisions](../../../../calibration/oracles/lang-library/lp2-56e/pins.json)
as the membership reading. Add the tracked root `package-lock.json` where
present. Use only regular Git blobs. No subject code runs. Node v26.10.0
and npm 11.19.1 supply the nearest manifest and workspace directory.
For each source, regroup `deps` rows by the independently listed units.
Require exact equality of all endpoints, kinds, counts, distinct source
counts and pin sets. For every pinned edge where npm's Arborist 9.9.1
can report the version, require the same version at the importing
manifest in the virtual tree. Where the tree has
no answer, check for a matching exact version with npm-package-arg
13.0.2 in the nearest manifest. A match there earns no virtual-tree
credit.
Compare the default JSON with `5f5738eec` and require the same dependency
drift with and without the option.

| Project | Scripts | Declared | Cross | Internal | External | Runtime | Data | Unresolved |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| npm/cli | 742 | 12 | 504 | 407 | 631 | 506 | 211,503 | 0 |
| lerna/lerna | 624 | 0 | 588 | 9 | 738 | 310 | 178,836 | 0 |
| open-telemetry/opentelemetry-js | 1,094 | 224 | 118 | 2,089 | 319 | 525 | 36,966 | 0 |
| nestjs/nest | 2,404 | 24 | 2,119 | 3,009 | 1,165 | 520 | 93,278 | 0 |
| axios/axios | 292 | 0 | 471 | 0 | 224 | 200 | 1,566 | 0 |
| babel/babel | 19,619 | 784 | 282 | 1,397 | 1,711 | 577 | 473,634 | 0 |
| Total | 24,775 | 1,044 | 4,082 | 6,911 | 4,788 | 2,638 | 995,783 | 0 |

| Project | Pinned edges | Virtual tree | Exact manifest | Neither | Distinct pins |
|---|---:|---:|---:|---:|---:|
| npm/cli | 626 | 626 | 0 | 0 | 105 |
| lerna/lerna | 159 | 159 | 0 | 0 | 28 |
| open-telemetry/opentelemetry-js | 236 | 236 | 0 | 0 | 49 |
| nestjs/nest | 1,129 | 719 | 410 | 0 | 111 |
| axios/axios | 211 | 149 | 62 | 0 | 34 |
| babel/babel | 3 | 0 | 3 | 0 | 1 |
| Total | 2,364 | 1,889 | 475 | 0 | 328 |

All six default reports and all six sets of workspace drift records
agreed. Distinct pins count each external unit and version once per
repository. NestJS supplies exact declarations in 43 sample manifests
outside the root tree and Axios in four test manifests. Babel supplies
three exact references to `@actions/github` at 9.1.1 from its root
manifest. The virtual tree describes the lockfile. We did not install packages.

Five files exceeded the reader limit. They were the npm Arborist
snapshot `build-ideal-tree.js.test.cjs` (5,666,568 bytes), Babel's two
Yarn files under `.yarn/` and both files of its `large-file-concise`
fixture. Each unit retained `member-incomplete`. The table counts those
scripts and gives them no read credit.

Cross counts target a different script unit. Data includes configuration
references, including the manifests read to establish that a package is
external. Those are file edges, even where many files read the same
manifest. The edge counts compare grouping. They do not independently
grade the resolver.

## Replay

Set `REPOS` to the directory of local pinned repositories, with the slash
in each project name replaced by two hyphens. Use a new empty directory
for `EMPTY`. Supply absolute paths for the candidate `CLI` and the
`BASELINE` binary built from `5f5738eec`.

```sh
dir=calibration/oracles/lang-library/lx41
node --test "$dir"/*.test.cjs
node "$dir/script_edges.cjs" "$REPOS" "$EMPTY" "$(command -v npm)" "$CLI" "$BASELINE"
```

The controls include reversed, duplicated and missing edges, wrong counts,
wrong or missing pins, false assignment and an incorrect native version.
The NestJS example exposed a dotted scope that resembled URL userinfo.
The CLI regression checks that the same id survives in units, edges
and the reverse query while credential shapes stay masked. As in `deps`,
a bare package name prints even if it is a random string. See the
[seeded output reading](../library-platform/lp2-31-secrets.md).

With Go 1.27.3 on darwin/arm64, CGO disabled, `-trimpath` and
`-ldflags='-s -w'`, the CLI grew from 54,312,130 to 54,328,722 bytes.
The nonstandard dependency counts stayed at 260 for the CLI and 81 for
`pkg/lang`. The script fixture, the mixed Go and script fixture, and
the Axios checkout gave byte-identical reports at GOMAXPROCS 1 and 4.

## Limits

This comparison covers a projection of the npm subjects. No grade changes
for resolution, coverage of installed trees, Yarn or pnpm follow from it.
See the separate [Go comparison](lx-41-unit-rollup.md). LX-41 stays open.
