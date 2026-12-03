# LX-6 docspan, skeleton and window reading

LX-6 verdict: PARTIAL (Phase 1 delivered: Go docspan, outline -skeleton, window; eight dialects and the Phase 2 engine side channel pending)

Go doc spans match go/ast on every symbol of the shapes fixture, `outline
-skeleton` prints them and `window` plans reads from them. This is the Phase 1
bundle (F15-R5). The eight tree-sitter dialects and the Phase 2 engine side
channel are not in it, and those dialects stay unmeasured.

## Binding rules

Binding rules for all nine ring 1 languages (F15-R4). A blank line breaks binding in every language.

| Dialect | Rule | In this bundle |
|---|---|---|
| Go | any own-line comment run, as go/ast gives `Doc` | yes |
| C | any own-line comment run | no, Phase 2 |
| C++ | any own-line comment run | no, Phase 2 |
| C# | native doc form only (`///`, `/** */`) | no, Phase 2 |
| Java | native doc form only (`/** */`) | no, Phase 2 |
| JavaScript | native doc form only (`/** */`) | no, Phase 2 |
| TypeScript | native doc form only (`/** */`) | no, Phase 2 |
| Rust | native doc form only (`///`, `//!`, `/** */`) | no, Phase 2 |
| Python | the docstring | no, Phase 2 |

The window snaps to the largest enclosing extent that fits `size`.

Go detail:

Go: a symbol's doc is go/ast's `Doc`. A func or method takes `FuncDecl.Doc`. A
type or value spec takes its own `Doc`, or the declaration's `Doc` when the
declaration has one spec and no parentheses. A value spec's `Doc` goes to every
name it declares. A struct field takes `Field.Doc`, never its trailing
`Comment`. A directive line (`//go:noinline`) is part of a doc, as go/ast has
it. The package doc binds nothing: the extractor emits no package symbol.

A span that cannot be decided reads 0: an incomplete or skipped read, a file
go/parser refuses, a symbol that more than one declaration or symbol claims
(same kind, name and line), and a file whose `//line` directives move a
declaration or its comment off the physical lines.

## Fixture agreement

Symbols counts the fixture's symbols, matched the symbols whose span equals the
go/ast label (a labelled 0 counts when the library reads 0). Wrong bindings: 0. Truth class: go/ast, a native tool, class A.

| Dialect | Symbols | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| Go | 36 | 36 | 0 | 0 |

Two units are published and they differ. Symbol agreement is the table above:
36 of 36 symbols. File accounting is the table below, the unit the capability
matrix's `record_agreement_files` coverage counts: the one fixture file. A file
counts as matched only when every one of its symbols' spans equals its label (so 35 of 36
symbols makes the file 0/1). The matrix cites 1/1 files because the evidence grammar has no
symbol unit for docspan (`range_agreement` and `range_counts` measure `span`
only); 36/36 symbols is carried in the evidence reason and asserted by
`TestLX6GoDocSpans`.

| Dialect | Files | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| Go files | 1 | 1 | 0 | 0 |

Fixture: `pkg/lang/testdata/lx6/go/shapes.go`, labels
`pkg/lang/testdata/lx6/go/shapes.go.docspan.json`, tests `TestLX6GoDocSpans`,
`TestLX6GoDocSpansCRLF`, `TestLX6InlineDocShapesCRLF` and `TestLX6DocSpansZeroWhenIncomplete` in
`pkg/lang/lx6_docspan_test.go`. go/ast's `End()` undercounts a CRLF block
comment, so the library and the oracle both find a doc's last line in the
source bytes; the CRLF test turns the fixture's `\n` into `\r\n` and finds the
line of each `*/` by scanning bytes.
Shapes the fixture cannot hold because gofmt rewrites them (two declarations on
one line, a comment that ends on the declaration's own line, a trailing comment
on the line above a declaration) are probed inline by `TestLX6InlineDocShapes`.

## Rule differences

go/doc (and pkg.go.dev) gives a parenthesized group's doc to a type spec that has
no doc of its own. The library follows go/ast: such a spec reads 0.

## Native scope receipts

Truth: `native:go/ast@go1.27.4`, from `calibration/oracles/lx-docspan/goast`
(a module of its own, no shared code with `pkg/lang`). Its end line is a byte scan, the same algorithm as the library's, so on source with no `\r` the oracle also compares it with go/ast's `End()` and exits non-zero on a difference: the LF labels stay anchored to go/ast. Oracle source digest:
`sha256:34c518641a110fc35c33371c87c8eec99d29b3aa883b073d7501ba8fe694da24` of
`calibration/oracles/lx-docspan/goast/main.go`. Go toolchain: go1.27.4.

## Window properties

`view.Window(ix, line, size)` against a reference implementation over generated
symbol sets, in `pkg/lang/view/window_test.go`:

- `TestWindowProperties`, seed 20261202, 300 generated results, every line and ten sizes each:
  the plan equals the reference, and the window never exceeds `size`
  (`End-Start+1 <= size`) and always contains the line (`Start <= line <= End`).
  Input order does not change the plan.
- `TestWindowClampProperties`, seed 7, 200 results: a clamp keeps both properties and never passes the file end.
- `FuzzWindow` takes its seed as input and holds the same two properties.
- Cases: `TestWindowDocBlockLine`, `TestWindowLargestFitGrowsOutward`,
  `TestWindowCentersWhenNothingFits`, `TestWindowUnknownSpansAndIncompleteReads`,
  `TestWindowInvalidInput`, `TestWindowNearMaxIntKeepsBounds`.
- Verb: `TestWindowGolden`, `TestWindowInProcessEqualsSupervised`,
  `TestWindowDefaultSizeAndBreadcrumb`, `TestWindowUsageErrors`, `TestWindowPastEOF`,
  `TestWindowCountsLines`, `TestWindowPrintsNoSourceText` in `cmd/fathom-lang/window_test.go`.
- Bounded read: window reads each file once, inside the read deadline and the size limit, and takes
  the line count from those same bytes. A nonregular input, an oversize input and a killed read are
  entries with an error, the run exits 1 and the batch goes on. `PATH:LINE` may come before the flags.
  `TestWindowTimeoutThenHealthyQuery`, `TestWindowCountComesFromTheReadBytes`,
  `TestWindowOversizeIsUnreadableInBothModes`, `TestWindowUnreadableEntryExitsUnreadableInBothModes`,
  `TestWindowStalledNonregularInput`, `TestWindowFlagsAfterThePath`
  in `cmd/fathom-lang/window_bounds_test.go` and `window_fifo_test.go`;
  r3: `TestWindowOneDeadlineAcrossAcquireAndExtract` (one deadline per file), `TestCommentInSignatureStaysOutOfWindowAndSkeleton`
  (a Python comment in a signature), `TestCommentInSignatureOtherDialects` (TypeScript, Rust, Go),
  `TestWindowReaderDeadlineIsTheSameEntry`, `TestWindowFastAcquireSlowExtractIsStable`, `TestWindowStartsNoAcquisitionWhenSaturated`,
  `TestWindowNestedDocLineStatusAndSchemaText`, `TestGoDocEndLineWorkIsLinear` and `TestGoDocEndLineComesFromLineTable`
  (the doc end line is read from the parser's line table).

## Compatibility

New optional `doc_line` and `doc_end_line` on the symbol, the outline node, the
rows and the `at` symbol. The golden diff set is `schema-extract.json`,
`schema-rows.json`, `schema-at.json` and `schema-outline.json` (changed by those
two properties and nothing else) and the api snapshots `pkg/lang/testdata/api/lang.txt`
and `view.txt`. New: the `window` verb and its schema and goldens, and
`outline -skeleton` (text only, the JSON outline always carries the spans).

## Cost

`BenchmarkGoDocSpanBind` in `pkg/lang/lx6_docspan_bench_internal_test.go`, one Go
file of 2,165 lines (`internal/analysis/routes/laravel.go`), `-benchtime 20x`, Apple M2 Pro, darwin/arm64:

| Sub-benchmark | ns/op |
|---|---:|
| read (whole `Reader.Extract`, binder included) | 17,990,894 |
| bind (`bindGoDocs` alone) | 5,964,883 |

The binder is about 33 percent of a Go read on this file (5.96 of 17.99 ms). It
parses the file a second time with go/parser; reusing the parse the Go
extractor already makes would cut it, and is not done here.

## Reproduction

    (cd calibration/oracles/lx-docspan/goast && go run . ../../../../pkg/lang/testdata/lx6/go/shapes.go) > workspace/tmp/goast.json
    go run ./cmd/fathom-lang extract pkg/lang/testdata/lx6/go/shapes.go > workspace/tmp/gox.json
    python3 calibration/oracles/lx-docspan/labels.py workspace/tmp/goast.json workspace/tmp/gox.json \
      calibration/oracles/lx-docspan/goast/shapes-go.shapes.json
    go test -race ./pkg/lang -run 'TestLX6'
    go test -race ./pkg/lang/view ./cmd/fathom-lang -run 'Window|Outline'
    go test -run '^$' -bench 'GoDocSpan' -benchtime 20x ./pkg/lang
    go run ./internal/langcapgen/check check
