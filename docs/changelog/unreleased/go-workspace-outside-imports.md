### Fixed

- With a usable `go.work`, standard library imports and imports of required modules outside the workspace now resolve. The version is the highest one a used module requires. A replaced, excluded or unpinned module stays unknown. Imports within one module now resolve as they do without the workspace.
