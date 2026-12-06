# F101 · Explicit Go package discovery

**Development check passed.** Explicit Go package listings gave native truth
to all 10 reader-complete files in wildcard-omitted directories in both cgo
contexts. The existing scorer found zero missing or wrong bindings. The
independent F96 admission verdict remains FAIL.

## Development result

The discovery pass covered all 8,078 selected files on nine registered pins.
The GOD-8 development census supplied seven pins and the completed
F96 run supplied two now used for development. Each row below reports the files
in directories whose owning module's wildcard listing omitted them in that
context. No module was excluded. The grading population was the union of paths
in explicitly attempted directories, and the context columns count only paths
attempted in the corresponding context.

| Cohort | Selected | CGO_ENABLED | Files named via their package | Gained native truth | Reader-complete and graded | Missing | Wrong |
|---|---:|---:|---:|---:|---:|---:|---:|
| GOD-8 seven pins | 6,785 | 0 | 96 | 9 | 7 | 0 | 0 |
| GOD-8 seven pins | 6,785 | 1 | 88 | 9 | 7 | 0 | 0 |
| Spent F96 two pins | 1,293 | 0 | 6 | 3 | 3 | 0 | 0 |
| Spent F96 two pins | 1,293 | 1 | 6 | 3 | 3 | 0 | 0 |
| Pooled | 8,078 | 0 | 102 | 12 | 10 | 0 | 0 |
| Pooled | 8,078 | 1 | 94 | 12 | 10 | 0 | 0 |

The union is 102 explicitly attempted files. The same 12 files gained native
truth in both contexts, including the same 10 reader-complete files.
The separate recursive-`testdata` diagnosis covered 14 files and found 10
reader-complete files. This reading grades the broader scope of all omitted
package directories.

## Method and controls

On both Darwin arm64 cgo contexts, the oracle used pinned Go 1.27.4 and the
same `go list -deps -test -json` flags, owning module, isolated module cache and
offline grading environment as the wildcard attempt. For each selected directory
absent from its owning module's wildcard output, the oracle named that package
explicitly. An accepted listing adds native file membership for the named
package and supplies its import-resolution data. A refusal supplies no truth
for that directory. A complete file there still fails B1 and B2. Whole-module
exclusion rules and the scorer are unchanged.

GOD-8 counted stops from reader output alone. It included seven complete files
in the `testdata` class but asked no native membership or binding question.
The [GOD-M1 development run](god-m1.md) included no file in that class and
observed no complete file without truth. F96 reached three such complete files
and recorded the admission failure.

Five controls cover a `testdata` package that gains truth, a refused explicit
package that still fails B1 and B2, a nested module under `testdata`, an
underscore directory, and unresolved imports in a `testdata/src` tree. Each
also grades an independent healthy sibling package. The product reader is
byte-identical to the base.
