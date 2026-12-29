# TypeScript require file lookup

The LP2-240 second reading remains a MISS. Its 143 wrong calls were not regraded. The subsequent change distinguishes TypeScript `require()` and `require.resolve()` calls from compiler-judged `import x = require()` and applies Node's file lookup to relative calls. Directory and native addon lookup remain incomplete.

For a bare name, the reader retains the repository absence proof of LX-61 before it reports an external npm identity. A TypeScript compiler alias cannot establish the Node target. Installed packages and workspace members stay unknown when the reader cannot establish their Node entry point. `TestJSRepositoryPackageIdentity` and `TestTSRequireNodePackageProof` cover this distinction.

A local synthetic check with Node v26.10.0 `createRequire(...).resolve` returned `MODULE_NOT_FOUND` for `./only` with only `only.ts`, `both.js` for `./both` with both `.ts` and `.js`, and `explicit.ts` for `./explicit.ts`. The corresponding Go regression also checks `require.resolve`, compiler imports and unknowns. This is local fixture evidence, not a rerun of LP2-240 or a language-grade claim.
