### Fixed

- #352 paths: a TypeScript `paths` substitution ending in `/` (such as `"@app/*": ["./src/*/"]`) binds the directory it names (its manifest entry or index), never a sibling file of the same name.
