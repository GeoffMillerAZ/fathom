# fathom-lang

Provisional. This package carries the fathom-lang binary and types for its JSON output.

The types are generated from the published schemas. The TypeScript file is `fathom_lang.d.ts` in the main npm package. The Python module is `fathom_lang.schema_types`, and importing it needs Python 3.11 or later.

A conditional rule of a schema is not part of its type. A comment above the type names it.

Gap: CI does not compile the types with a TypeScript or Python type checker.
