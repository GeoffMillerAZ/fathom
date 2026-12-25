# LP2-175: tsconfig and package.json path links

Oracles: TypeScript 5.9.3 (`tsc --showConfig`, and `extendedSourceFiles` of its API for `extends`) and npm 11.19.0 (`npm query .workspace`).
Script: `calibration/oracles/lang-library/lp2-175/grade.py`. Read on 2026-12-25. No project script was run.

## Projects

Every tracked `tsconfig*.json` of these commits, with no sampling.

| Project | Commit |
|---|---|
| babel/babel | 47844bcdf682e78c2723cd3afa199577c97c4471 |
| facebook/docusaurus | a6c9d9316f02af063c25d68faa5e2ef0789d12ba |
| jestjs/jest | 22325f2a99dea2d33989673983841973ebb07004 |
| open-telemetry/opentelemetry-js | a1964c49a33c94bad4b89a8639a805c1a8849e7f |

## Result

| Measure | Count |
|---|---|
| Configs the compiler read | 272 |
| Configs the compiler refused | 133 |
| Native `extends` paths, linked equal | 424 of 424 |
| Native `references` paths, linked equal | 928 of 929 |
| Native workspaces, linked equal | 279 of 279 |
| Linked rows that the native tool contradicts, or whose target is no file | 0 |
| False missing | 0 |
| Seeded renames that read missing | 50 of 50 |

The bar is met. The one reference not linked has a `**` in its path. The compiler
takes it as text, and the link reads unknown `bad-pattern`.

The three missing rows of the checkouts were each checked on disk. None has a file
at its target with any suffix that Node or the compiler tries.

The renames are a fixed sample (seed 175) of 436 linked targets. A target that
only a wildcard line or the target itself names is not a case. They ran on a
smaller copy of each checkout, whose missing rows equal those of the full one.
npm ran on a copy that holds only the `package.json` files without their
dependencies, because it lists no workspace of an uninstalled yarn project.

## Limits

- No project wrote a `files` entry that was linked, so `files` is proven by tests only.
- No native tool graded `main`, `module`, `types`, `bin` or `exports`. Their linked targets exist, and they are cases of the renames.
- Refused configs, mostly in jest, extend a package that is not installed. Their rows are not graded.
- The counts were taken before a `types` target ending in `.js`, `.mjs` or `.cjs` also tried the declaration names that replace it. Only `types` rows can differ.
- `include` and `exclude` globs are not links.
- `typings` and `imports` in `package.json` are not read.
- A repeated key makes the whole file unknown `ambiguous`.
