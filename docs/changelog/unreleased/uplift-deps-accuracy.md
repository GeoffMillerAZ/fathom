### Fixed

- `fathom-lang deps` now lists the JavaScript file a value import loads when a
  declaration file, or (from a JavaScript importer) a TypeScript source, won
  type resolution. Before, a file could read complete with only the `.d.ts`
  edge, so a change to the `.js` beside it reached no dependent. Type-only
  imports and declaration-file importers keep the type edge alone.
