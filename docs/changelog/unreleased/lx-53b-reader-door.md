### Changed

- A tree-sitter read whose syntax query fails is now `incomplete`, with the note `incomplete: syntax-query-failed`, keeps the symbols it read and binds no doc span (LX-53b).
- Reading a `.ts`, `.mts` or `.cts` file that is not a declaration file, or a `.js`, `.cjs` or `.mjs` file without a byte-order mark, runs the grammar's error query once per read, shared by the syntax count and the fingerprint guard, not twice, and its fingerprints are unchanged. TSX, JSX, declaration files and files that start with a byte-order mark already ran it once (LX-53b).
