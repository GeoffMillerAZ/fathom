### Changed

- The JavaScript and TypeScript readers list every name a module-level declaration binds through a pattern, at any depth, also when exported or ambient. `extract`, `find` and `delta` see them. A pattern form that was not read makes the file incomplete.
- A module-level `var` in a block or a loop head and a namespace name are not listed: `notes` says `names-not-listed` with the reason and the file stays complete. A file with `using` in TypeScript reads incomplete.
