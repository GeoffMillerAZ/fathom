### Fixed
- A top-level key of a JSON file has its first and last line, so `fathom-lang at` answers it. `tsconfig*.json`, `jsconfig*.json` and `devcontainer.json` are read with comments and trailing commas instead of as broken files. A repeated key has no last line. A file whose root is no object reads as incomplete instead of as holding nothing.
