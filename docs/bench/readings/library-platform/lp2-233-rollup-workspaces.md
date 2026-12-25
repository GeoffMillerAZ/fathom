LP2-233 verdict: PASS

Subject: changesets/changesets at 808bb6e477f7c5f0da7022d42d6b1a404d6f998a. Oracle: `pnpm ls -r --depth 0 --json` with pnpm 11.29.0, after `pnpm install --ignore-scripts --frozen-lockfile` in a scratch copy. `rollup` read a clean checkout with nothing installed.

| Measure | pnpm | rollup | Missing | Extra |
|---|---|---|---|---|
| member packages | 24 | 24 | 0 | 0 |
| member edges | 68 | 68 | 0 | 0 |
| dependents of `@changesets/errors` | 9 | 9 | 0 | 0 |

pnpm lists 25 projects. The 25th is the root package, which is not a member and not a unit. The root declares 2 dependencies on members, so `rollup -dependents` does not name the root.

The dependents answer read incomplete with `imports-not-read`. Nothing was skipped. A second run printed the same bytes.

Not measured: an npm or yarn workspace against its own tool.
