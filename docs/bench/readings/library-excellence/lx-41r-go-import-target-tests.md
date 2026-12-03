LX-41r verdict: PASS

# LX-41r · Go imports and target package tests

The built-in Go reader excludes the imported package's `_test.go` files
for both ordinary and test importers. The exclusion first shipped in
GOD-3a at `ea515cd8ea8954c1902034f3d81394231e5975a2`. This bundle
publishes the output diff and guards the existing reader behavior with a
regression test.

## Dependency output

The fixture has one ordinary importer, one same-package test importer and
one ordinary source in their common target package. The overlay adds five
target test sources: an internal test, an external test, a build-tagged
test, a platform-suffixed test and a source with a malformed declaration.
The importers write the same module-relative package import. Both
revisions used the standalone CLI with explicit trust.

```sh
fathom-lang deps -root FIXTURE -trust-unmeasured go app/app.go app/app_test.go
```

| Importer | Target-test unknowns before GOD-3a | Target-test unknowns after GOD-4 | Edges in either version |
|---|---:|---:|---:|
| `app/app.go` | 5 | 0 | 2 |
| `app/app_test.go` | 5 | 0 | 3 |

The [raw deps output diff](lx-41r-go-import-target-tests.diff) compares
`7ec9ed03ed0d7940b38a86d511f1c22595c50b24` with the reconciled reader
using the same target-test overlay and an ordinary-only importer
package. It removes five `unsupported-construct` records and moves the
result from incomplete to complete. Both versions emit the same two
edges.

The two-importer replay isolates the target-test charge by holding the
importer package fixed. Its pre-GOD-3a output has a separate own-package
stopper in each importer, with or without the target tests. The target
overlay adds exactly the five target-test unknowns shown in the table.

The two modern CLI outputs, with and without target tests, are
byte-identical at the GOD-4 integration commit
`12440b65c1fe41f2c3b3406a833274c0ee175682`. Both files are complete with
explicit trust, and both retain the directory import to `lib`. The
1,716-byte outputs share SHA-256
`0691bbf4963d473435e27490c4aac7a563926fd6f2365f9e37129fffbfdd66b4`.

## Native and SDK controls

Go 1.27.4 on darwin/arm64 ran `go list -deps -json ./app` and
`go list -deps -test -json ./app` with `GOENV=off`, `GOWORK=off`,
`GOPROXY=off` and `-mod=readonly`. The native build fields matched
with and without the overlay in both listings, across 2 ordinary and
132 test-context package records. Go lists the target's test files as
metadata and selects only `lib.go` for the import. The test context
includes the importer's own `app_test.go`.

`TestGoImportIgnoresTargetTestFiles` asserts the directory binding and
compares the complete SDK JSON output in the two fixture arms. It fails
on the historical revision because the target tests change the output.
It passes under race on the post-GOD-4 reader. Go dependency admission
remains unmeasured under GOD-M1.

See the [Go dependency contract](../../../contracts/dependency-edges.md).
