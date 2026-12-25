LP2-234 verdict: MISS

## Second reading, 2026-12-25

Every undeclared name had to be unlisted for Knip: 44 of 71 were. Unused entries with no reason reached 20 of 21, 0.95, where Knip has an answer.

Subjects: TanStack/query at af5dcd523398cc7dafa16a0fb3ca039fe2df41d3 (pnpm), jestjs/jest at 27b5fe6ddeb6a94bcad0f06a028beefc45eab3ef (Yarn Berry) and open-telemetry/opentelemetry-js at a1964c49a33c94bad4b89a8639a805c1a8849e7f (npm). Oracle: Knip 6.58.0 with the JSON reporter and each project's own configuration, after an install without scripts. Jest also needed `yarn build:js`, or Knip could not load its Jest configuration. `rollup -max-files 100000` read a clean clone with nothing installed. A second run printed the same bytes. The grader is `calibration/oracles/lang-library/lp2-234/grade.py`.

| Subject | Undeclared, also unlisted for Knip | Undeclared, no Knip answer | Unused with no reason, also unused for Knip | Unused with no reason, no Knip answer |
|---|---|---|---|---|
| query | 0 of 5 | 0 | 0 of 0 | 43 |
| jest | 44 of 54 | 0 | 2 of 2 | 0 |
| opentelemetry-js | 0 of 12 | 9 | 18 of 19 | 5 |
| total | 44 of 71 | 9 | 20 of 21 | 48 |

"No Knip answer" here means a member that the project's Knip configuration leaves out (`ignoreWorkspaces`). No name was imported only by files that Knip reports as unused. The ruling names only unused files as apart. If the ignored members count as disagreements instead, unused entries read 20 of 69, 0.29.

Causes of the 27 undeclared disagreements:

| Count | Names | rollup side | Knip side |
|---|---|---|---|
| 5 | query, files under `__testfixtures__` | Reads codemod input and output fixtures as source. | The configuration ignores those files. |
| 4 | jest `website`, `@site/...` | A bundler alias. `tsconfig.json` extends a config of another package, which is not read, so the alias is not seen. | Does not list these. The cause was not checked. |
| 5 | jest `website`, `@docusaurus/...` and `@theme/Layout` | Virtual modules that the site builder provides. No file in the tree says so. | Does not list these. Its Docusaurus support is the likely cause, not checked. |
| 1 | jest `bare-pkg` | A defect. The name is inside a `data:` URL string, and the reader of the operand line takes the nested literal. | Right not to list it. |
| 3 | opentelemetry-js test fixture modules | Committed under a test `node_modules` folder, which `rollup` does not read. | Does not list them. The cause was not checked. |
| 9 | opentelemetry-js `sdk-metrics` (8) and `sdk-logs` (1) | Neither the member nor the root manifest declares them. | `--trace-dependency` shows that Knip reads the import. Why it does not list it was not found. |

The one unused disagreement is `@bufbuild/buf`: a script runs its binary `buf`, and the `script` reason matches only the package name.

One change came from this corpus before Knip ran: a dependency written `npm:other@range` is held in the lockfile under `other`. Without it every unused entry in query read `peers-unread`. The table and the causes show the code as measured. Three changes came after it and were not measured again: a literal inside a string is no longer read, a name that the lockfile does not hold reads `unknown-alias` under a config that extends another package's, and `type_only` needs the name itself to sit in a comment. The first two bear on the `bare-pkg` row and the alias rows.

Not measured: recall against Knip, and whether each `peer-of` and `type_only` is right. Members with no unused list: query 88, jest 19, opentelemetry-js 23.

## First reading

First result: MISS.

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
