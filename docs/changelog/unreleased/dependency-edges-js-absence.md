### Fixed

- JavaScript dependency reads now read a bare import as an external package only when the same repository-view absence proof TypeScript uses holds. An import of a same-tree workspace package by its name no longer reads as external. When the proof does not hold, the read gives what TypeScript's path gives: a typed unknown that withholds completeness, even when a version is pinned. Each `package.json` the proof inventories appears as a config reference of every JavaScript file that reaches it, as for TypeScript.
