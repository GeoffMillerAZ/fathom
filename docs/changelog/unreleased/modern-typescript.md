### Fixed

- TypeScript and TSX files that use `in` or `out` on a type parameter, `export type * from`, `using` as a name, `[]` or type arguments after an import type, a typed template tag or `abstract override` no longer read a syntax error. `deps` no longer stops with `parse-error` on them. TypeScript files are extracted again.
