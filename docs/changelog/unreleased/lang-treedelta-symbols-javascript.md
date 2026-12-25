### Added

- `fathom-lang treedelta -symbols` (provisional) also traces JavaScript declarations that moved between files by equal tokens. A declaration that reads an outside name, or changes CommonJS or ESM setting, reads unknown with a reason. TypeScript is not traced.
- Methods of a JavaScript or TypeScript object literal bound at module scope are symbols, such as `api.get`.
