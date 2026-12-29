# TypeScript require file lookup

The LP2-240 second reading remains a MISS. Its 143 wrong calls were not regraded. The subsequent change distinguishes TypeScript `require()` and `require.resolve()` calls from compiler-judged `import x = require()` and applies Node's file lookup to relative calls. Directory, native addon and non-builtin package calls are incomplete until their Node resolution is proven.

A local synthetic check with Node v26.10.0 `createRequire(...).resolve` returned `MODULE_NOT_FOUND` for `./only` with only `only.ts`, `both.js` for `./both` with both `.ts` and `.js`, and `explicit.ts` for `./explicit.ts`. The corresponding Go regression also checks `require.resolve`, compiler imports and unknowns. This is local fixture evidence, not a rerun of LP2-240 or a language-grade claim.
