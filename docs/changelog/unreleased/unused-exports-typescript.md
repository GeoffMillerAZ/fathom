### Changed

- `fathom-lang unused-exports` (provisional) lists the unused exports of TypeScript modules too, including types, interfaces and enums. It no longer names TypeScript files in `unknown`. A package whose manifest names a file that is not in the tree gives every export the reason `package-entry`. A file that an `export *` passes on and that would stop being a module is named in `unknown` with the reason `star-target`.
- `unused-exports` candidates carry `used_in_file`, false when the declaration itself is dead. The new reason `last-export` marks a file that would turn into a global script. One file that cannot be read no longer makes the whole answer unknown. It gives `unread-importer` to the exports it may import, and the command still exits 1 for a file it could not read or parse.
- `unused-exports` counts an import through a `tsconfig` `paths` or `baseUrl` alias as a use also when the configuration extends another.
