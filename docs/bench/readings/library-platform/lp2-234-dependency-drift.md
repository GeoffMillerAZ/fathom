LP2-234 verdict: MISS

Subjects, all pnpm workspaces: changesets/changesets at 808bb6e477f7c5f0da7022d42d6b1a404d6f998a, preactjs/signals at 75a56dac47bf6a3f5d849e1e69f4dbfd0df68f3a and reduxjs/redux-toolkit at 69820b1eeba213891b8b32c113358c8b748801c6. Oracle: Knip 6.58.0 with the JSON reporter, after `pnpm install --ignore-scripts` in the clone (signals needed `--no-frozen-lockfile`). `rollup` read a clean copy of each commit with nothing installed. Every member was measured. A second run printed the same bytes.

| Subject | Members | Undeclared, also unlisted for Knip | Unused with no reason, also unused for Knip | Unplaced | Members with no unused list | All unused entries |
|---|---|---|---|---|---|---|
| changesets | 24 | 0 of 0 | 8 of 8 | 39 | 4 | 9 |
| signals | 15 | 0 of 1 | 12 of 16 | 13 | 1 | 39 |
| redux-toolkit | 9 | 7 of 8 | 1 of 1 | 14 | 4 | 20 |
| total | 48 | 7 of 9 | 21 of 25, 0.84 | 66 | 9 | 68 |

The bar was every undeclared name and 0.90 of unused entries. Both missed.

The two undeclared names Knip does not list:
- `redux` in the redux-toolkit `docs` member, imported by `docs/virtual/redux-logger/index.ts` as a type. Knip reports that file as unused.
- `react-dom` in `@preact/signals-react-runtime`, imported by a test file. The cause on the Knip side was not found. Neither the member nor the root manifest declares it.

The four unused entries Knip counts as used are `@babel/core` twice, `postcss` and `preact-render-to-string` in signals. The likely cause is that an installed package asks for them as peers, which `rollup` cannot see with nothing installed. This was not checked per entry.

One change came from the corpus. `import.meta.resolve("x")` now counts as a use of `x`. Before it, changesets read 8 of 9.

`TestDependencyDrift` finds all of 20 seeded undeclared names and 20 seeded unused entries and flags none of 40 sound ones.

Not measured: an npm or yarn workspace, and recall against Knip.
