### Fixed

- TypeScript `require()` and `require.resolve()` calls no longer resolve relative names using TypeScript's extension substitution. Their bounded file lookup follows Node's file order and reports unsupported cases as unknown.
