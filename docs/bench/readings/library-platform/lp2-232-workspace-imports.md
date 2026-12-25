# LP2-232 workspace member imports

LP2-232 verdict: PASS

Subjects are three seeded trees: npm `workspaces` array, npm `workspaces` object and a pnpm workspace file. Each has ten members and two importing apps, one with `bundler` and one with `nodenext` resolution. Each tree has 40 imports.

The oracle is `tsc --traceResolution` (TypeScript 5.9.3) after a real install (npm 11.19.0, pnpm 9). The reader ran on a copy made before the install.

| Layout | Imports | Resolved and equal to tsc | Resolved and different | Unknown |
|---|---|---|---|---|
| npm array | 40 | 30 | 0 | 10 |
| npm object | 40 | 30 | 0 | 10 |
| pnpm | 40 | 30 | 0 | 10 |

tsc resolves none of the unknown imports.

The first run had 4 different answers per layout. They were extensionless subpaths under Node's ES module rules, and they now stay unknown.

Not measured: yarn, a public repository and pnpm 10.
