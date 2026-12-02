### Fixed

- A1: a relative TypeScript or JavaScript specifier ending in `/` binds the directory (its manifest entry or index), never a sibling file of the same name.
- A2: the relative specifiers `.`, `..` and any ending in `/.` or `/..` bind the directory they name, never a sibling file of the same name.
