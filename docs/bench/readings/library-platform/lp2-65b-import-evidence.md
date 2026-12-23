LP2-65b verdict: PASS

# LP2-65b: language packages and their import sites in `sbom`

## Method

`calibration/oracles/lang-library/lp2-65b` runs `fathom-lang sbom` over five
subjects at pinned revisions and compares every package and file pair with the
native tools. Its README gives the commands and the rules. Go 1.27.4, npm
11.19.0, Node 24.21.0 and TypeScript 5.9.3 were used. A file the native side did
not read is not graded. Cargo is not measured because LP2-49b does not admit it.

## Result

The bar is precision 1.000 over at least 50 pairs in each ecosystem.

| Ecosystem | Graded pairs | Agree | Precision | Native pairs | Recall |
|---|---|---|---|---|---|
| go | 1838 | 1838 | 1.000 | 1855 | 99.1% |
| npm | 438 | 438 | 1.000 | 642 | 68.2% |

| Subject | Ecosystem | Agree | Native pairs |
|---|---|---|---|
| caddy | go | 296 | 311 |
| cli | go | 1542 | 1544 |
| axios | npm | 47 | 47 |
| stylelint | npm | 391 | 432 |
| webpack-dev-server | npm | 0 | 163 |

The five subject documents and the import fixture's document passed the pinned
CycloneDX 1.6 validator.

## Recall

- `webpack-dev-server` gives no package component. In `lib/Server.js`, the one
  file traced, the reader reports the bare specifiers as `unresolved-alias`,
  which the document carries as a coverage stop.
- Other missed pairs were not traced one by one.

## One change of method

The first run listed native npm imports with `ts.preProcessFile`. It skips
comments, so it lacked the JSDoc `import('pkg')` types that the reader reports
and TypeScript resolves in JavaScript files. `lists.js` now walks the syntax
tree. The change was made after the first grade was seen.

## Limits

- The reading compares names, versions and files. It does not compare lines.
- The document lists direct written imports and no transitive package.
- The tree read and the dependency read share one 30 second limit. One run of
  `cli` on a loaded machine reached it and gave 614 of its pairs. The document
  then says `dependency-read-incomplete`, and two such runs need not be equal.
  No document of the recorded run carries that stop.
