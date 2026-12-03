**Go archive identities pass one result admission check. Pinned Go
accepted all 105 admitted paths among 211 generated and control paths.**

# GOD-2b · Go archive pins and resolver disclosure

A unique Go requirement and a matching `go.sum` payload checksum support
a candidate version for an import outside the main module. The Go floor
is 1.17 and the module context must permit the import. The edge carries
`go:MODULE+PACKAGE` and the required version. The admission reading
compares that version with native module selection.

The result insertion point admits the identities proposed by the built-in
reader, declarations and supplied resolvers. A paired target must name a
package under its module, a canonical compatible module version and
paths in the conservative dotted-host grammar. Previously supported
single-path attestations use the same package grammar. The fixture sends
the same admitted and refused siblings through all three routes. The
result slice has one growth site. Sorting and deduplication preserve
admission, and a failed bounded Dockerfile scan can truncate its own
additions.

A caller-provided resolver attests to its proposed binding. Its use is
disclosed on the file as `supplied_resolver: true`, including when the
result is incomplete. Accepted resolver edges carry extension provenance.
Go runtime targets remain versionless members of the pinned Go inventory.
CUE and boundary evaluation require the disclosure for both Go classes
when their provenance is extension. An older record without the optional
field can be decoded. Its undisclosed extension archive leaves the boundary
scope unverified. The archived package path grammar is shared by result
admission and boundary evaluation, and its CUE constraints are generated
from the same patterns. Wire controls compare both portable path forms and
paired module-version admission against the Go predicate.

The opt-in grammar control creates synthetic module archives and checks
their admitted paths against pinned Go 1.27.4. It runs against the public
grammar and kept the zero-refusal result. The GOD-3b development reading
grades coverage and bindings on the pinned repositories. Go dependency
admission is tracked by GOD-M1.

```sh
fathom-lang deps -trust-unmeasured go path/to/file.go
```
