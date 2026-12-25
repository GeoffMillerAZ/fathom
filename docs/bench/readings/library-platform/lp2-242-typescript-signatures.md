LP2-242 verdict: PASS

# TypeScript and JavaScript signatures keep their type parameters

## Rule

No `<` cuts a `.ts`, `.mts` or `.cts` signature. In other JavaScript and TypeScript files a `<` cuts where an expression can start. That includes the `)` that closes an `if`, `for`, `while` or `with` head, which is stricter than the row. Quotes and backticks cut everywhere. Scala is unchanged.

## Signature text against the compiler

Oracle: `calibration/oracles/lang-library/lp2-242/signatures.js` with TypeScript 5.9.3 `ts.createSourceFile`. It reads every tracked `.ts`, `.tsx`, `.mts` and `.cts` file, with no sampling. It takes function declarations, methods, method signatures, and variables and properties bound to a function, each with type parameters. It drops decorators, `export`, `default`, `declare`, comments and a method's trailing separator. It collapses white space, caps at 200 runes and masks from the first quote.

| Project | Commit | Files | Generic declarations | Compared | Equal | `<T,>` arrow cut |
|---|---|---|---|---|---|---|
| colinhacks/zod | 43ef1883df72bf73116cd49c5f9e5be057a6ced1 | 522 | 394 | 385 | 385 | 0 |
| TanStack/query | af5dcd523398cc7dafa16a0fb3ca039fe2df41d3 | 2083 | 386 | 360 | 358 | 2 |
| gcanti/fp-ts | c0a6472121c67a2b083e62fcff13e7d022e39d8f | 271 | 2678 | 2649 | 2649 | 0 |
| total | | 2876 | 3458 | 3394 | 3392 | 2 |

- Equal: 3392 of 3392 compared, the two arrows counted apart. No other difference.
- `<` cuts in a `.ts`, `.mts` or `.cts` file: 0.
- Counted apart, 2: `<T,>` arrows after `=` in `.tsx` (`packages/query-devtools/src/Devtools.tsx` lines 2248 and 2293 in TanStack/query).
- Not compared, 64: the reader lists no symbol for them, so there is no signature to compare. 51 are variables bound to a function and 13 are properties of an object literal.

## Declarations without a body

An overload, an interface or abstract method and a declared function in TypeScript printed only their first line. That differed from the compiler in 1315 of the 3394 comparisons. The cause was not the `<`. Their signature now runs to the end of the declaration. Keys do not change. The extractor epoch is raised, so stored signatures are read again. JavaScript has no such declaration.

## Seeded secrets

100 of 100 stay masked: 25 each in JSX text, JSX attributes, default values and templates (`TestTypeScriptSignatureSecretsStayMasked`).

## Seeded parameter changes

The printed signature differs for 40 of 40 changes across `.ts`, `.mts`, `.cts` and `.tsx`. The signature fingerprint differs for the 30 outside `.tsx`. A `.tsx` file has no fingerprint (`no-exact-node`).

`review` and `delta` report **0 of 40** as signature changes (40 `.ts` pairs). `review` answers `dialect-unmeasured` and its `signature_text` property is `unknown`. `delta` answers `no-fingerprint`. Neither compares TypeScript symbols yet. That is row LP2-209. JavaScript files, which both compare, have no type parameters.

## Verbs that compare signatures

No verb missed a change because of the cut. `review`, `delta` and `treedelta` compare fingerprints, which hash the source tokens and not the printed text. Where there is none they answer unknown. `find` has no `-signature` flag. The call misfit list reads Python only.
