# LP2-8: graph composition moves to pkg/depgraph/compose

Non-standard packages linked, counted with
`go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' PKG`.

| Package | Linked | Budget |
|---|---|---|
| pkg/lang | 81 | 81 |
| pkg/lang/view | 82 | pkg/lang plus itself |
| pkg/depgraph/compose | 91 | none, held to the closure of its allowed imports |
| cmd/fathom-lang | 96 | none |

The door budget does not move. pkg/lang/view does not import compose.
TestComposeClosure in pkg/lang holds the allowed import set.

The closure, cycles, paths, rollup, deps -tree and DOT goldens are unchanged
and the cmd/fathom-lang tests pass against them.
