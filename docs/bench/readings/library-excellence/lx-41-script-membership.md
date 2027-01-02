# Script membership in root workspaces

LX-41 JavaScript and TypeScript verdict: PARTIAL

A script belongs to a workspace package when Node's closest manifest names
that package and npm lists it at that directory. Matching the name alone
would accept duplicate names and nested fixtures. The workspace root is
outside the member list (LP2-233). A script without an admitted member gets
a separate file unit. Neither case establishes a dependency from an import.

## Native listing

The pool is all six npm pins in [LP2-56e](../../../../calibration/oracles/lang-library/lp2-56e/pins.json).
The earlier C3 sample held seven named nearest manifests. The wider sample
has 333 across both languages, counted once per repository and path.
Each row below counts distinct nearest manifest directories for that language.
The denominator includes unnamed manifests, roots and packages outside the
workspace. The numerator counts member directories only when the entire
script set agrees with the native listing.

| Language | Agree | All directories | Named | Scripts assigned | File units | All scripts |
|---|---:|---:|---:|---:|---:|---:|
| JavaScript | 185 | 273 | 235 | 15945 | 2950 | 18895 |
| TypeScript | 207 | 276 | 265 | 3786 | 2094 | 5880 |

Both named pools exceed 200. Only TypeScript has at least 200 admitted
directories. All 238 workspace package names and directories agreed. All
19,731 member paths and all 5,044 individual files matched, including the
no-workspace subject. The assignment check rejects even a swap that leaves
counts unchanged. At 3dee406e0 the package member lists were empty and
none of the individual script units appeared.

On the same projections with a 25,000 file budget, the assignments were
identical. After removing the new membership and file units, the reports
matched the baseline, including all 1,044 declared edges and dependency
drift. A separate Go embed control checks that an embedded script keeps its
file target for reverse lookup and has just one membership. Its dependents
stay incomplete because package imports can add more dependents.

## Reproduction

Use Node 26.10.0 and npm 11.19.1 with its own `@npmcli/map-workspaces`
5.0.3. Supply local Git repositories named `owner--repo` under `$REPOS`,
an empty scratch directory and an absolute path to the standalone CLI.

```sh
oracle=calibration/oracles/lang-library/lx41
node --test "$oracle/membership.test.cjs"
node "$oracle/membership.cjs" "$REPOS" "$EMPTY" "$(command -v npm)" "$CLI"
```

The oracle projects regular Git blobs for package.json and eight script
suffixes (.js, .jsx, .mjs, .cjs, .ts, .tsx, .mts, .cts). It omits
node_modules, symlinks and all other inputs. It runs no subject code and
installs nothing. Node's `module.findPackageJSON` supplies each boundary.
npm's mapper supplies the independent package name and directory pairs.
The check compares every path, file reason, package and incomplete state
under `-max-files 1`. The read limit controls import inspection. The tree
walk bounds membership.

## Limits

The proof covers npm workspace membership on this projection only. It does
not grade Yarn, pnpm, import resolution, other file types or dependency
drift. Drift still scans the wider member directory and checks declarations
in nested manifests. The default report retains declared edges and
`imports-not-read`. See [script edge counts](lx-41-script-edges.md) for
the separate `-script-edges` comparison. A skipped closer manifest prevents
assignment to an ancestor. Unsupported workspace patterns and a truncated
inventory withhold script assignments. LX-41 stays open.
