### Changed

- The JavaScript and TypeScript readers list every name a module-level declaration binds through a pattern, at any depth, also when exported or ambient. `extract`, `find` and `delta` see them. A pattern form that was not read makes the file incomplete.
- A file with `using` in TypeScript reads incomplete.
