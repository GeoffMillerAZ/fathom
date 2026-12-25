### Changed

- `fathom-lang deps` reads an import of a Node built-in in JavaScript and TypeScript as a `runtime` arc to `node:NAME`, with no `external-unpinned` stop. A `types` list of package names in `tsconfig.json` or `jsconfig.json` no longer marks the files under it unsupported.
