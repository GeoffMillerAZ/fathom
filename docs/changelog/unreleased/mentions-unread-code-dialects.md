### Fixed

- `fathom-lang mentions` now reads JavaScript files as it reads TypeScript files, so their symbols are candidates.
- `fathom-lang mentions` now answers `unread-code` when a file name shows a programming language it does not read, such as Java, Ruby or shell, and when a TypeScript or JavaScript file has syntax errors. It answered `no-symbol` before, which says that every code file was read.
