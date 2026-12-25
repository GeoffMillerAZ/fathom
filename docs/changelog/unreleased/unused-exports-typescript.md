### Changed

- `fathom-lang unused-exports` (provisional) lists the unused exports of TypeScript modules too, including types, interfaces and enums. It no longer names TypeScript files in `unknown`. A package whose manifest names a file that is not in the tree gives every export the reason `package-entry`. A file that an `export *` passes on and that would stop being a module is named in `unknown` with the reason `star-target`.
