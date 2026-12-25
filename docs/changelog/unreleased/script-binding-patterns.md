### Changed

- The JavaScript and TypeScript readers list every name a module-level declaration binds through a pattern, at any depth, also when exported or ambient. `extract`, `find` and `delta` see them. A pattern form that was not read makes the file incomplete.
- A module-level `var` in a block or a loop head, a namespace name, and `using` in TypeScript are not listed: such a file now reads incomplete with the reason.
