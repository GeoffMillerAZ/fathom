# LX-6 docspan, skeleton and window reading

LX-6 verdict: PARTIAL (Phase 2 run 7, reader 4c959cf01, final under Q3: csharp and python PROVEN; c, cpp, java, javascript, typescript and rust PARTIAL, 0 wrong bindings in every dialect; Go PROVEN on its Phase 1 fixture. Run 1, reader 2f14645cc, read c, cpp and csharp FAIL on reader-only defects; run 2, reader db06d911f, run 3, reader c9ac5ba08, run 4, reader 129fb2de9, run 5, reader 37518fb4f, and run 6, reader 28f71337d, read as run 7 on the pool, but their macro rules bound wrong shapes outside it)

Go doc spans match go/ast on every symbol of the shapes fixture, `outline
-skeleton` prints them and `window` plans reads from them. That is the Phase 1
bundle (F15-R5). Phase 2 binds the eight tree-sitter dialects through a
door-only engine side channel and reads them against the frozen pools of
`lx-6-docspan-preregistration.md`. Run 1 (section "Phase 2 run 1") read three
dialects FAIL, each on one reader-only defect. Run 2 (section "Phase 2 run 2")
grades a reader-only correction on the same frozen population and reads no
FAIL. Run 3 (section "Phase 2 run 3 (FIX 1)") grades a second reader-only
correction, the source-order macro rule, and reads every pool symbol as run
2 does. Run 4 (section "Run 4 (FIX 1 round 2)", under run 3) narrows that
rule at includes and attribute redefinitions and reads every pool symbol as
run 3 does. Run 5 (section "Run 5 (FIX 1 round 3)", under run 4) turns the
macro exception off in files with preprocessor forms the reader does not
model and reads every pool symbol as run 4 does. Run 6 (section "Run 6
(FIX 1 final round, F85-R5)", under run 5) lets the exception fire only in
lexically plain files, states the final guarantee, and reads every pool
symbol as run 5 does. Run 7 (section "Run 7 (K581)", under run 6)
recognizes own-line macros whose names hold `$`, non-ASCII bytes or
universal character names, and reads every pool symbol as run 6 does. All
seven runs are reported. The verdicts are run 7's, which equal run 3's
(Foreman Q3).

## Binding rules

Binding rules for all nine ring 1 languages (F15-R4). A blank line breaks binding in every language.

| Dialect | Rule | Bundle |
|---|---|---|
| Go | any own-line comment run, as go/ast gives `Doc` | Phase 1 |
| C | any own-line comment run | Phase 2 |
| C++ | any own-line comment run | Phase 2 |
| C# | native doc form only (`///`, `/** */`) | Phase 2 |
| Java | native doc form only (`/** */`) | Phase 2 |
| JavaScript | native doc form only (`/** */`) | Phase 2 |
| TypeScript | native doc form only (`/** */`) | Phase 2 |
| Rust | native outer doc form only (`///`, `/** */`); an inner doc (`//!`, `/*! */`) binds nothing | Phase 2 |
| Python | the docstring | Phase 2 |

I8 correction: the Phase 1 table listed `//!` among the Rust doc forms.
F52-R5 rules that inner docs bind nothing, and the preregistration (I8) and
the reader follow it; the Rust row above is corrected.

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

# Phase 2 run 1

## Run

This is the first pool run of the Phase 2 reader, preserved with its
revision and results (Foreman Q3). Every count below is from it.

- Reader: `fathom-lang extract` built at `2f14645cc95971aaacd6137cca9cd46a1223f274`
  from a clean tree, one document per subject (`-root <checkout>` and the
  subject's selected paths), 26 documents, each exit 0 with empty stderr.
  About 69 s of wall time for 13,503 files (whole seconds per subject, summed).
- `census.py select`: exit 0. All 26 subjects are at their pins, clean, and
  their selection digests match `pools.json`.
- `census.py grade`: exit 0, empty stderr. It accepted the eight population
  payloads against `population/digests.json` and the `pools.json` subjects.
  Its output is local scratch with SHA-256
  `d2ff478723700dc0c9f9ed5012d04ad3ac0a61d08edeb7a96a1ea0dccc942541`. The
  preregistration names no committed place for the grade or adjudication
  aggregates (the rows name pool paths, F2), so this reading cites their
  counts.
- Nothing frozen moved: the filter, labels, pins, population, draws, bars and
  the 24 oracle digests are the preregistration's. The reader was not changed
  after the run and nothing was regraded.

## Fixtures (PR step 9)

`TestLX6DocSpanFixtures` in `pkg/lang/lx6_docspan_ts_test.go` compares the
reader with every committed fixture label, both directions, no skip. Every
dialect matches exactly, so every dialect was run on its pool.

| Dialect | Symbols | Matched | Bound | Shortfall | Wrong |
|---|---:|---:|---:|---:|---:|
| C | 37 | 37 | 23 | 0 | 0 |
| C++ | 35 | 35 | 19 | 0 | 0 |
| C# | 33 | 33 | 17 | 0 | 0 |
| Java | 33 | 33 | 16 | 0 | 0 |
| JavaScript | 22 | 22 | 11 | 0 | 0 |
| Python | 21 | 21 | 14 | 0 | 0 |
| Rust | 38 | 38 | 20 | 0 | 0 |
| TypeScript | 38 | 38 | 20 | 0 | 0 |

## Verdicts (after adjudication)

By the bars (F52-R3, F52-R6) and the critic's rulings. For c and cpp the
all-file row is the dialect's verdict and the clean row is the control (Q1).
No dialect is UNMEASURED: inconclusive is 0 everywhere, so W less
inconclusive is W, and every pool and clean subset has at least 200
would-bind symbols held by at least 3 subjects.

| Dialect | Files | Verdict | B / W | Share | Shortfalls | Inconclusive | Wrong | Subjects with a positive |
|---|---|---|---|---:|---:|---:|---:|---:|
| c | all | FAIL | 2403 / 3609 | 66.58% | 1206 | 0 | 1 | 3 |
| c | clean | FAIL | 267 / 400 | 66.75% | 133 | 0 | 1 | 3 |
| cpp | all | FAIL | 3780 / 5024 | 75.24% | 1244 | 0 | 1 | 3 |
| cpp | clean | PARTIAL | 2886 / 3890 | 74.19% | 1004 | 0 | 0 | 3 |
| java | all | PARTIAL | 18451 / 18500 | 99.74% | 49 | 0 | 0 | 3 |
| csharp | all | FAIL | 3697 / 3697 | 100.00% | 0 | 0 | 12 | 3 |
| javascript | all | PARTIAL | 12094 / 12258 | 98.66% | 164 | 0 | 0 | 3 |
| typescript | all | PARTIAL | 4660 / 4715 | 98.83% | 55 | 0 | 0 | 4 |
| rust | all | PARTIAL | 7367 / 7368 | 99.99% | 1 | 0 | 0 | 4 |
| python | all | PROVEN | 1360 / 1360 | 100.00% | 0 | 0 | 0 | 3 |

- **c FAIL** does not rest on error files: its one wrong binding is in a clean file.
- **cpp FAIL** rests on error files alone. The clean files read PARTIAL with 0 wrong.
- **csharp FAIL** with every positive bound: 12 wrong bindings on label-0 declarations.
- **typescript** is after one label correction (below). The runner read B/W
  4660/4716 with 56 shortfalls. The critic ruled one label wrong, so W falls by 1.

## Wrong bindings

Every one is a reader symbol with a non-zero span on a declaration labelled
0. The critic confirmed all 14 against the pinned source.

| Dialect | Subject | Path | Line | Key | L | R | Native shape | File |
|---|---|---|---:|---|---|---|---|---|
| c | libuv/libuv | `src/threadpool.c` | 168 | `threadpool.uv__threadpool_cleanup` | 0 | 165-165 | `agree-none` | clean |
| cpp | fmtlib/fmt | `test/gtest/gmock-gtest-all.cc` | 11798 | `gmock-gtest-all.testing.PrintByteSegmentInObjectTo` | 0 | 11793-11793 | `code-between` (L9) | Clang error |
| csharp | JamesNK/Newtonsoft.Json | `Src/Newtonsoft.Json/JsonException.cs` | 41 | `Newtonsoft.Json.JsonException` | 0 | 35-37 | `directive-between` | n/a |
| csharp | JamesNK/Newtonsoft.Json | `Src/Newtonsoft.Json/JsonReaderException.cs` | 39 | `Newtonsoft.Json.JsonReaderException` | 0 | 33-35 | `directive-between` | n/a |
| csharp | JamesNK/Newtonsoft.Json | `Src/Newtonsoft.Json/JsonSerializationException.cs` | 39 | `Newtonsoft.Json.JsonSerializationException` | 0 | 33-35 | `directive-between` | n/a |
| csharp | JamesNK/Newtonsoft.Json | `Src/Newtonsoft.Json/JsonWriterException.cs` | 39 | `Newtonsoft.Json.JsonWriterException` | 0 | 33-35 | `directive-between` | n/a |
| csharp | JamesNK/Newtonsoft.Json | `Src/Newtonsoft.Json/Schema/JsonSchemaException.cs` | 45 | `Newtonsoft.Json.Schema.JsonSchemaException` | 0 | 33-40 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly.Core/CircuitBreaker/BrokenCircuitException.cs` | 13 | `Polly.CircuitBreaker.BrokenCircuitException` | 0 | 7-9 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly.Core/CircuitBreaker/IsolatedCircuitException.cs` | 13 | `Polly.CircuitBreaker.IsolatedCircuitException` | 0 | 7-9 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly.Core/Timeout/TimeoutRejectedException.cs` | 13 | `Polly.Timeout.TimeoutRejectedException` | 0 | 7-9 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly.RateLimiting/RateLimiterRejectedException.cs` | 14 | `Polly.RateLimiting.RateLimiterRejectedException` | 0 | 8-10 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly/Bulkhead/BulkheadRejectedException.cs` | 14 | `Polly.Bulkhead.BulkheadRejectedException` | 0 | 8-10 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly/CircuitBreaker/BrokenCircuitException.TResult.cs` | 16 | `Polly.CircuitBreaker.BrokenCircuitException` | 0 | 9-12 | `directive-between` | n/a |
| csharp | App-vNext/Polly | `src/Polly/RateLimit/RateLimitRejectedException.cs` | 17 | `Polly.RateLimit.RateLimitRejectedException` | 0 | 11-13 | `directive-between` | n/a |

## Reader defects behind the FAILs

Each FAIL comes from one reader-only defect. The reader takes a c, cpp or
csharp lead from the tree-sitter node start, and on these three shapes the
node starts above the lead the native tool reports, across a line that is
code under R2. Fixing them touches the reader alone, so under Foreman Q3 a
corrected reader can be regraded on this frozen population as a second run,
reported beside this one with the affected bindings adjudicated again. That
decision is open. This reading does not regrade.

Run 2, which regrades on the corrected reader, is the section "Phase 2 run 2" below.

- **c.** `src/threadpool.c` 164-168 is `#ifdef __MVS__`, a comment,
  `__attribute__((destructor))`, `#endif`, then the function. Under the frozen
  flags Clang's lead is 168 and line 167 (`#endif`) is code, so nothing binds.
  tree-sitter-c starts the definition on the attribute inside the
  conditional, and the reader binds 165 across the directive. Repro: lines
  163-191 of that file alone as a `.c` file read doc 3-3, the rule gives 0.
- **cpp.** Four own-line `GTEST_ATTRIBUTE_NO_SANITIZE_*` macros, each empty
  under the census flags, sit between the comment and the function.
  tree-sitter-cpp folds them into the definition. Repro, a `.cc` file:
  `// Prints.`, `A_`, `B_`, `void p(int x) {`, `  g();`, `}` reads `p` doc 1-1,
  the rule gives 0 (R2 with I9 and L9).
- **csharp.** A `///` run, then `#if X` / `[Serializable]` / `#endif`, then
  the class. tree-sitter-c-sharp puts the `preproc_if` wrapping the attribute
  list inside `class_declaration`, so the lead starts on the `#if` line.
  Repro, a `.cs` file: `namespace N`, `{`, `    /// <summary>Doc.</summary>`,
  `#if X`, `    [Serializable]`, `#endif`, `    public class A { }`, `}` reads
  `N.A` doc 3-3 with signature `#if X [Serializable] #endif public class A`,
  the rule gives 0. A directive
  wrapping the whole class, and `#if`/`#endif` above the attribute, both read
  0. The fixture's `DirectiveBetween` is the whole-declaration case, which is
  why it passes. Roslyn binds across the directive too: the preregistration
  names this shape (`directive-between`) as a native-versus-rule difference,
  so Roslyn's agreement with the reader does not count against the label.

## Per-subject split

| Dialect | Subject | Files | W | B | Shortfalls | Inconclusive | Wrong | Clean B / W |
|---|---|---:|---:|---:|---:|---:|---:|---|
| c | curl/curl | 1024 | 1959 | 1383 | 576 | 0 | 0 | 82 / 135 |
| c | libevent/libevent | 149 | 1299 | 768 | 531 | 0 | 0 | 35 / 44 |
| c | libuv/libuv | 369 | 351 | 252 | 99 | 0 | 1 | 150 / 221 |
| cpp | fmtlib/fmt | 71 | 2065 | 1453 | 612 | 0 | 1 | 616 / 1001 |
| cpp | gabime/spdlog | 147 | 614 | 482 | 132 | 0 | 0 | 446 / 565 |
| cpp | nlohmann/json | 476 | 2345 | 1845 | 500 | 0 | 0 | 1824 / 2324 |
| java | apache/maven | 1030 | 2292 | 2276 | 16 | 0 | 0 | n/a |
| java | google/guava | 3227 | 15936 | 15926 | 10 | 0 | 0 | n/a |
| java | square/retrofit | 306 | 272 | 249 | 23 | 0 | 0 | n/a |
| csharp | App-vNext/Polly | 801 | 1839 | 1839 | 0 | 0 | 7 | n/a |
| csharp | JamesNK/Newtonsoft.Json | 944 | 1758 | 1758 | 0 | 0 | 5 | n/a |
| csharp | UnityCommunity/UnityLibrary | 145 | 100 | 100 | 0 | 0 | 0 | n/a |
| javascript | eslint/eslint | 389 | 2070 | 2014 | 56 | 0 | 0 | n/a |
| javascript | openlayers/openlayers | 373 | 4017 | 4009 | 8 | 0 | 0 | n/a |
| javascript | webpack/webpack | 746 | 6171 | 6071 | 100 | 0 | 0 | n/a |
| typescript | ReactiveX/rxjs | 586 | 583 | 582 | 1 | 0 | 0 | n/a |
| typescript | gcanti/fp-ts | 204 | 4031 | 3980 | 51 | 0 | 0 | n/a |
| typescript | react-bootstrap/react-bootstrap | 233 | 9 | 9 | 0 | 0 | 0 | n/a |
| typescript | tailwindlabs/headlessui | 201 | 92 | 89 | 3 | 0 | 0 | n/a |
| rust | BurntSushi/ripgrep | 98 | 1622 | 1621 | 1 | 0 | 0 | n/a |
| rust | clap-rs/clap | 329 | 1022 | 1022 | 0 | 0 | 0 | n/a |
| rust | crossbeam-rs/crossbeam | 114 | 918 | 918 | 0 | 0 | 0 | n/a |
| rust | rust-lang/regex | 227 | 3806 | 3806 | 0 | 0 | 0 | n/a |
| python | fastapi/fastapi | 1175 | 122 | 122 | 0 | 0 | 0 | n/a |
| python | pallets/flask | 83 | 293 | 293 | 0 | 0 | 0 | n/a |
| python | python-attrs/attrs | 56 | 945 | 945 | 0 | 0 | 0 | n/a |

One subject carries most of several pools (guava 86% of java W, fp-ts 85% of
typescript, attrs 69% of python, curl 54% of c). In typescript 51 of the 55
shortfalls are fp-ts. react-bootstrap has 9 would-bind symbols.

## Raw and filtered agreement

Over joined symbols (one declaration, one reader symbol), F52-R4 condition 3.
Raw compares R with the native tool's own span (delimiter tolerance for
Clang). Filtered compares R with the label.

| Dialect | Files | Joined symbols | Raw agree | Filtered agree |
|---|---|---:|---:|---:|
| c | all | 17781 | 15768 (88.68%) | 17774 (99.96%) |
| c | clean | 4718 | 4281 (90.74%) | 4713 (99.89%) |
| cpp | all | 15244 | 14357 (94.18%) | 15160 (99.45%) |
| cpp | clean | 11941 | 11089 (92.86%) | 11858 (99.30%) |
| java | all | 91939 | 91925 (99.98%) | 91939 (100.00%) |
| csharp | all | 22852 | 22669 (99.20%) | 22840 (99.95%) |
| javascript | all | 17467 | 16818 (96.28%) | 17467 (100.00%) |
| typescript | all | 11361 | 11315 (99.60%) | 11361 (100.00%) |
| rust | all | 23417 | 23394 (99.90%) | 23417 (100.00%) |
| python | all | 9458 | 9458 (100.00%) | 9458 (100.00%) |

## Reader classes on the difference shapes

For every native-versus-rule difference shape of the census (`agree` and
`agree-none` omitted), the reader's class on its declarations. "No symbol,
label 0" is a declaration the reader emits no symbol for, with nothing to
bind. typescript's `native-none` row is the corrected label.

| Dialect | Difference shape | Correct-bound | Correct-none | No symbol, label 0 | Shortfall | Wrong |
|---|---|---:|---:|---:|---:|---:|
| c | `blank-line-gap` | 0 | 236 | 40 | 0 | 0 |
| c | `block-bound-to-earlier-declaration` | 0 | 13 | 1 | 0 | 0 |
| c | `code-between` | 0 | 54 | 1 | 0 | 0 |
| c | `native-none` | 10 | 0 | 0 | 0 | 0 |
| c | `native-took-trailing-comment` | 25 | 0 | 0 | 0 | 0 |
| c | `native-trailing-comment-of-declaration` | 0 | 1668 | 14 | 0 | 0 |
| c | `run-extent-differs` | 0 | 0 | 0 | 2 | 0 |
| cpp | `blank-line-gap` | 0 | 203 | 45 | 0 | 0 |
| cpp | `code-between` | 0 | 33 | 1 | 0 | 1 |
| cpp | `comment-inside-prefix` | 0 | 6 | 14 | 0 | 0 |
| cpp | `native-none` | 10 | 0 | 0 | 7 | 0 |
| cpp | `native-took-trailing-comment` | 14 | 0 | 0 | 4 | 0 |
| cpp | `native-trailing-comment-of-declaration` | 0 | 538 | 40 | 0 | 0 |
| cpp | `trailing-comment-on-line-above` | 0 | 0 | 1 | 0 | 0 |
| java | `native-took-trailing-comment` | 14 | 0 | 0 | 0 | 0 |
| csharp | `blank-line-gap` | 0 | 171 | 0 | 0 | 0 |
| csharp | `directive-between` | 0 | 12 | 0 | 0 | 12 |
| javascript | `blank-line-gap` | 0 | 590 | 0 | 0 | 0 |
| javascript | `comment-on-lead-line` | 0 | 2 | 0 | 0 | 0 |
| javascript | `non-doc-comment-between` | 0 | 20 | 0 | 0 | 0 |
| javascript | `rule-run-extends-above-native` | 33 | 0 | 0 | 1 | 0 |
| javascript | `trailing-comment-on-line-above` | 0 | 4 | 1 | 0 | 0 |
| typescript | `blank-line-gap` | 0 | 19 | 0 | 0 | 0 |
| typescript | `native-none` | 0 | 0 | 1 | 0 | 0 |
| typescript | `non-doc-comment-between` | 0 | 27 | 0 | 0 | 0 |
| rust | `comment-inside-prefix` | 0 | 6 | 0 | 0 | 0 |
| rust | `native-none` | 2 | 0 | 0 | 0 | 0 |
| rust | `non-doc-comment-between` | 0 | 13 | 0 | 0 | 0 |
| rust | `run-extent-differs` | 2 | 0 | 0 | 0 | 0 |

The difference shapes cost one wrong binding outside csharp (the cpp L9 row).
c `run-extent-differs` (2) and cpp `native-none` (7) and
`native-took-trailing-comment` (4) are shortfalls where the reader reads 0 or
has no symbol. On `native-trailing-comment-of-declaration`, the shape both
hand-check draws sample, the reader reads 0 or has no symbol on every one of
the 2,260 declarations.

## Shortfalls

All shortfalls are misses: `missing-symbol` (the reader emits no symbol the
join admits) or `unbound` (the joined symbol reads 0). None is
`ambiguous-unbound`, `missing-file`, `read-error` or `misrouted`, and none
carries `incomplete-read`. Causes the critic found, by dialect:

- **c.** 444 positives sit under libevent's own-line `EVENT2_EXPORT_SYMBOL`
  (I9), and the reader emits no function symbol for them. Others: enumerators
  emitted as `CField`, struct members under a field macro (`UV_REQ_FIELDS`),
  and 7 rows where Clang's error recovery records a calling-convention macro
  (`WSAAPI`, `CALLBACK`, `WINAPI`, `NTAPI`, `CURL`) instead of the declared
  entity. In 4 of those 7 the reader carries L on the real declaration; the
  frozen join cannot credit it.
- **cpp.** Methods, functions, constructors, fields and conversions inside
  classes. Of 774 drawn rows, 158 are join misses where the reader carries the
  right span: Clang names template constructors with their arguments, the
  reader spells `operator <<` with a space and puts the return type in gmock
  function names, and static members are `variable` to Clang but `CppField` to
  the reader. 71 of the 76 drawn `unbound` rows have a lead above the name (a
  `template <...>` line or a lead macro). 13 rows in error files are Clang
  recording a macro (`TEST`, `TEST_CASE`, `GTEST_API_`) for the entity.
- **java.** Interface constants and annotation type elements: the reader
  emits no symbol for them (49 of 49).
- **javascript.** Object-literal method shorthand and getters: no symbol (164
  of 164). Repro: `const o = { /** m */ m() {}, /** g */ get g() { return 1 } }`
  emits only `JSConst o`.
- **typescript.** 50 of the 55 are in four fp-ts files (`Witherable.ts`,
  `Traversable.ts`, `TraversableWithIndex.ts`, `function.ts`). After an
  interface of generic call signatures with arrow-typed parameters the reader
  loses every later declaration and emits stray `JSMethod` symbols, while the
  file reads complete (`incomplete: false`, no notes). That is a silent
  misread: it costs shortfalls here, but it breaks the contract that an
  incomplete read is flagged. The rest: an ambient `declare const`, a
  same-name instance member dropped beside a static one, and members of an
  anonymous type literal.
- **rust.** `r#async` in ripgrep: the reader carries the right span (279-279),
  but keeps `r#` in the name while the native tool and the join drop it.

Every shape with its count (`join.shortfall_shape`), after the critic's
rulings:

c (1206):

| Shape | Count |
|---|---:|
| `missing-symbol:function:lead-above-name:multi-line-run:/**:nested` | 381 |
| `missing-symbol:function:multi-line-run:/*:nested` | 242 |
| `missing-symbol:function:/*:nested` | 214 |
| `missing-symbol:function:multi-line-run:/**:nested` | 189 |
| `missing-symbol:function:lead-above-name:/**:nested` | 39 |
| `missing-symbol:function:/**:nested` | 16 |
| `missing-symbol:variable:multi-line-run:/*:nested` | 14 |
| `missing-symbol:struct:/*:nested` | 13 |
| `missing-symbol:struct:multi-line-run:/**:nested` | 12 |
| `missing-symbol:function:lead-above-name:multi-line-run:/*:nested` | 11 |
| `missing-symbol:typedef:multi-line-run:/*:nested` | 10 |
| `missing-symbol:function:lead-above-name:/*:nested` | 8 |
| `missing-symbol:function:lead-above-name:multi-line-run:/**` | 8 |
| `missing-symbol:typedef:/*:nested` | 7 |
| `missing-symbol:field:/*:nested` | 6 |
| `missing-symbol:enumerator:multi-line-run:/*:nested` | 5 |
| `missing-symbol:variable:/*:nested` | 5 |
| `missing-symbol:function:lead-above-name:multi-line-run:/*` | 4 |
| `unbound:field:/*:nested` | 4 |
| `missing-symbol:enumerator:/*:nested` | 3 |
| `missing-symbol:field:multi-line-run:/*:nested` | 3 |
| `missing-symbol:struct:multi-line-run:/*:nested` | 3 |
| `missing-symbol:typedef:multi-line-run:/**:nested` | 3 |
| `missing-symbol:function://:nested` | 1 |
| `missing-symbol:function:lead-above-name:/*` | 1 |
| `missing-symbol:typedef:lead-above-name:/*:nested` | 1 |
| `missing-symbol:variable:multi-line-run:/**:nested` | 1 |
| `unbound:variable:lead-above-name:/*:nested` | 1 |
| `unbound:variable:lead-above-name:multi-line-run:/*:nested` | 1 |

c, clean files (133):

| Shape | Count |
|---|---:|
| `missing-symbol:function:multi-line-run:/*:nested` | 51 |
| `missing-symbol:function:/*:nested` | 36 |
| `missing-symbol:field:/*:nested` | 6 |
| `missing-symbol:struct:/*:nested` | 6 |
| `missing-symbol:enumerator:multi-line-run:/*:nested` | 5 |
| `missing-symbol:function:/**:nested` | 5 |
| `missing-symbol:function:multi-line-run:/**:nested` | 4 |
| `unbound:field:/*:nested` | 4 |
| `missing-symbol:enumerator:/*:nested` | 3 |
| `missing-symbol:function:lead-above-name:multi-line-run:/*` | 3 |
| `missing-symbol:struct:multi-line-run:/*:nested` | 3 |
| `missing-symbol:typedef:multi-line-run:/*:nested` | 3 |
| `missing-symbol:field:multi-line-run:/*:nested` | 2 |
| `missing-symbol:function://:nested` | 1 |
| `missing-symbol:typedef:lead-above-name:/*:nested` | 1 |

cpp (1244):

| Shape | Count |
|---|---:|
| `missing-symbol:method:multi-line-run://:nested` | 169 |
| `missing-symbol:method://:nested` | 158 |
| `missing-symbol:function:multi-line-run://:nested` | 80 |
| `missing-symbol:function://:nested` | 74 |
| `missing-symbol:constructor://:nested` | 62 |
| `missing-symbol:field:///:nested` | 57 |
| `missing-symbol:method:multi-line-run:/*!:nested` | 54 |
| `missing-symbol:constructor:///:nested` | 41 |
| `missing-symbol:field://:nested` | 38 |
| `unbound:function:lead-above-name:multi-line-run:///:nested` | 37 |
| `missing-symbol:constructor:multi-line-run://:nested` | 28 |
| `missing-symbol:field:multi-line-run://:nested` | 28 |
| `missing-symbol:class:multi-line-run://:nested` | 27 |
| `missing-symbol:constructor:multi-line-run:///:nested` | 26 |
| `missing-symbol:method:///:nested` | 25 |
| `missing-symbol:constructor:multi-line-run:/*!:nested` | 21 |
| `missing-symbol:variable://:nested` | 21 |
| `missing-symbol:method:lead-above-name:multi-line-run:/*!:nested` | 18 |
| `missing-symbol:variable:multi-line-run://:nested` | 17 |
| `missing-symbol:function:lead-above-name:multi-line-run:///:nested` | 16 |
| `missing-symbol:function:multi-line-run:///:nested` | 14 |
| `missing-symbol:destructor://:nested` | 12 |
| `unbound:method:lead-above-name:multi-line-run:///:nested` | 12 |
| `missing-symbol:method:multi-line-run:///:nested` | 11 |
| `missing-symbol:constructor:lead-above-name:multi-line-run:///:nested` | 10 |
| `missing-symbol:class:lead-above-name:multi-line-run:///:nested` | 9 |
| `missing-symbol:constructor:lead-above-name://:nested` | 9 |
| `missing-symbol:conversion:lead-above-name:multi-line-run://:nested` | 9 |
| `unbound:function:lead-above-name:multi-line-run:/*!:nested` | 9 |
| `missing-symbol:variable://` | 8 |
| `unbound:method:lead-above-name:///:nested` | 8 |
| `missing-symbol:class://:nested` | 6 |
| `missing-symbol:function:lead-above-name://:nested` | 6 |
| `missing-symbol:function:multi-line-run:/**:nested` | 6 |
| `missing-symbol:alias://:nested` | 5 |
| `missing-symbol:constructor:lead-above-name:multi-line-run://:nested` | 5 |
| `missing-symbol:function:multi-line-run://:nested:routed-c` | 5 |
| `missing-symbol:struct:lead-above-name:multi-line-run:/*!:nested` | 5 |
| `missing-symbol:conversion:multi-line-run:///:nested` | 4 |
| `missing-symbol:struct:lead-above-name:multi-line-run:///:nested` | 4 |
| `missing-symbol:alias:multi-line-run:///:nested` | 3 |
| `missing-symbol:class:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:constructor:lead-above-name:///:nested` | 3 |
| `missing-symbol:conversion:///:nested` | 3 |
| `missing-symbol:conversion://:nested` | 3 |
| `missing-symbol:conversion:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:destructor:multi-line-run:///:nested` | 3 |
| `missing-symbol:method:lead-above-name:multi-line-run:///:nested` | 3 |
| `missing-symbol:method:lead-above-name:multi-line-run://:nested` | 3 |
| `missing-symbol:struct:multi-line-run://:nested` | 3 |
| `unbound:method:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `unbound:method:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:class:///:nested` | 2 |
| `missing-symbol:class:multi-line-run:/*!:nested` | 2 |
| `missing-symbol:class:multi-line-run:/**:nested` | 2 |
| `missing-symbol:class:multi-line-run:///:nested` | 2 |
| `missing-symbol:conversion:lead-above-name:multi-line-run:///:nested` | 2 |
| `missing-symbol:destructor:multi-line-run://:nested` | 2 |
| `missing-symbol:enumerator:multi-line-run://:nested` | 2 |
| `missing-symbol:function://` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run:/*!:nested` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run:/**:nested` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run://:nested` | 2 |
| `missing-symbol:namespace:multi-line-run://:nested` | 2 |
| `missing-symbol:struct://:nested` | 2 |
| `missing-symbol:typedef:multi-line-run://:nested` | 2 |
| `missing-symbol:variable:lead-above-name://:nested` | 2 |
| `unbound:alias:lead-above-name://:nested` | 2 |
| `unbound:function:lead-above-name://:nested` | 2 |
| `unbound:function:lead-above-name:multi-line-run://:nested` | 2 |
| `unbound:method:///:nested` | 2 |
| `missing-symbol:alias:lead-above-name://:nested` | 1 |
| `missing-symbol:class:/*:nested` | 1 |
| `missing-symbol:class:lead-above-name://:nested` | 1 |
| `missing-symbol:class:lead-above-name:multi-line-run://:nested` | 1 |
| `missing-symbol:conversion:/*:nested` | 1 |
| `missing-symbol:conversion:multi-line-run://:nested` | 1 |
| `missing-symbol:field:lead-above-name://:nested` | 1 |
| `missing-symbol:function:multi-line-run://` | 1 |
| `missing-symbol:method:lead-above-name://:nested` | 1 |
| `missing-symbol:namespace:lead-above-name://:nested` | 1 |
| `missing-symbol:namespace:multi-line-run:/*!:nested` | 1 |
| `missing-symbol:struct:lead-above-name:///:nested` | 1 |
| `missing-symbol:typedef://:nested` | 1 |
| `unbound:function:lead-above-name:multi-line-run://` | 1 |
| `unbound:method:lead-above-name://:nested` | 1 |
| `unbound:struct:lead-above-name:///:nested` | 1 |

cpp, clean files (1004):

| Shape | Count |
|---|---:|
| `missing-symbol:method://:nested` | 116 |
| `missing-symbol:method:multi-line-run://:nested` | 105 |
| `missing-symbol:function://:nested` | 64 |
| `missing-symbol:function:multi-line-run://:nested` | 61 |
| `missing-symbol:constructor://:nested` | 57 |
| `missing-symbol:field:///:nested` | 57 |
| `missing-symbol:method:multi-line-run:/*!:nested` | 54 |
| `missing-symbol:constructor:///:nested` | 41 |
| `unbound:function:lead-above-name:multi-line-run:///:nested` | 37 |
| `missing-symbol:field://:nested` | 27 |
| `missing-symbol:constructor:multi-line-run:///:nested` | 26 |
| `missing-symbol:method:///:nested` | 25 |
| `missing-symbol:class:multi-line-run://:nested` | 23 |
| `missing-symbol:constructor:multi-line-run:/*!:nested` | 21 |
| `missing-symbol:constructor:multi-line-run://:nested` | 18 |
| `missing-symbol:method:lead-above-name:multi-line-run:/*!:nested` | 18 |
| `missing-symbol:function:lead-above-name:multi-line-run:///:nested` | 16 |
| `missing-symbol:field:multi-line-run://:nested` | 14 |
| `missing-symbol:function:multi-line-run:///:nested` | 14 |
| `missing-symbol:variable://:nested` | 13 |
| `unbound:method:lead-above-name:multi-line-run:///:nested` | 12 |
| `missing-symbol:constructor:lead-above-name:multi-line-run:///:nested` | 10 |
| `missing-symbol:method:multi-line-run:///:nested` | 10 |
| `missing-symbol:class:lead-above-name:multi-line-run:///:nested` | 9 |
| `missing-symbol:destructor://:nested` | 9 |
| `unbound:function:lead-above-name:multi-line-run:/*!:nested` | 9 |
| `unbound:method:lead-above-name:///:nested` | 8 |
| `missing-symbol:constructor:lead-above-name://:nested` | 7 |
| `missing-symbol:class://:nested` | 6 |
| `missing-symbol:function:multi-line-run:/**:nested` | 6 |
| `missing-symbol:variable:multi-line-run://:nested` | 6 |
| `missing-symbol:alias://:nested` | 5 |
| `missing-symbol:function:multi-line-run://:nested:routed-c` | 5 |
| `missing-symbol:struct:lead-above-name:multi-line-run:/*!:nested` | 5 |
| `missing-symbol:conversion:multi-line-run:///:nested` | 4 |
| `missing-symbol:function:lead-above-name://:nested` | 4 |
| `missing-symbol:struct:lead-above-name:multi-line-run:///:nested` | 4 |
| `missing-symbol:alias:multi-line-run:///:nested` | 3 |
| `missing-symbol:class:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:constructor:lead-above-name:///:nested` | 3 |
| `missing-symbol:conversion:///:nested` | 3 |
| `missing-symbol:conversion:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:destructor:multi-line-run:///:nested` | 3 |
| `missing-symbol:method:lead-above-name:multi-line-run:///:nested` | 3 |
| `unbound:method:lead-above-name:multi-line-run:/*!:nested` | 3 |
| `unbound:method:multi-line-run:/*!:nested` | 3 |
| `missing-symbol:class:///:nested` | 2 |
| `missing-symbol:class:multi-line-run:/*!:nested` | 2 |
| `missing-symbol:class:multi-line-run:/**:nested` | 2 |
| `missing-symbol:class:multi-line-run:///:nested` | 2 |
| `missing-symbol:constructor:lead-above-name:multi-line-run://:nested` | 2 |
| `missing-symbol:conversion://:nested` | 2 |
| `missing-symbol:conversion:lead-above-name:multi-line-run:///:nested` | 2 |
| `missing-symbol:destructor:multi-line-run://:nested` | 2 |
| `missing-symbol:enumerator:multi-line-run://:nested` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run:/*!:nested` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run:/**:nested` | 2 |
| `missing-symbol:function:lead-above-name:multi-line-run://:nested` | 2 |
| `missing-symbol:method:lead-above-name:multi-line-run://:nested` | 2 |
| `missing-symbol:namespace:multi-line-run://:nested` | 2 |
| `missing-symbol:struct:multi-line-run://:nested` | 2 |
| `unbound:alias:lead-above-name://:nested` | 2 |
| `unbound:function:lead-above-name://:nested` | 2 |
| `unbound:function:lead-above-name:multi-line-run://:nested` | 2 |
| `unbound:method:///:nested` | 2 |
| `missing-symbol:class:/*:nested` | 1 |
| `missing-symbol:class:lead-above-name://:nested` | 1 |
| `missing-symbol:conversion:/*:nested` | 1 |
| `missing-symbol:method:lead-above-name://:nested` | 1 |
| `missing-symbol:namespace:lead-above-name://:nested` | 1 |
| `missing-symbol:namespace:multi-line-run:/*!:nested` | 1 |
| `missing-symbol:struct://:nested` | 1 |
| `missing-symbol:struct:lead-above-name:///:nested` | 1 |
| `missing-symbol:typedef://:nested` | 1 |
| `missing-symbol:typedef:multi-line-run://:nested` | 1 |
| `unbound:function:lead-above-name:multi-line-run://` | 1 |
| `unbound:method:lead-above-name://:nested` | 1 |
| `unbound:struct:lead-above-name:///:nested` | 1 |

java (49):

| Shape | Count |
|---|---:|
| `missing-symbol:annotationMember:multi-line-run:/**:nested` | 19 |
| `missing-symbol:annotationMember:/**:nested` | 14 |
| `missing-symbol:field:multi-line-run:/**:nested` | 14 |
| `missing-symbol:field:/**:nested` | 2 |

javascript (164):

| Shape | Count |
|---|---:|
| `missing-symbol:MethodDeclaration:multi-line-run:/**:nested` | 148 |
| `missing-symbol:GetAccessor:multi-line-run:/**:nested` | 7 |
| `missing-symbol:MethodDeclaration:/**:nested` | 7 |
| `missing-symbol:GetAccessor:/**:nested` | 2 |

typescript (55):

| Shape | Count |
|---|---:|
| `missing-symbol:InterfaceDeclaration:multi-line-run:/**:nested` | 41 |
| `missing-symbol:FunctionDeclaration:multi-line-run:/**:nested` | 6 |
| `missing-symbol:FunctionDeclaration:/**:nested` | 2 |
| `missing-symbol:PropertySignature:multi-line-run:/**:nested` | 2 |
| `missing-symbol:VariableDeclaration:/**:nested` | 2 |
| `missing-symbol:PropertyDeclaration:multi-line-run:/**:nested` | 1 |
| `missing-symbol:PropertySignature:/**:nested` | 1 |

rust (1):

| Shape | Count |
|---|---:|
| `missing-symbol:function:///:nested` | 1 |

## Inconclusive and file accounting

- Inconclusive: 0 in every dialect. java skipped 2 files and rust 1 as
  `generated`; none holds a positive.
- Missing files, read errors, misrouted files: 0.
- Routed `.h` headers (Q5): c read 2 as cpp (1 positive, bound); cpp read 15
  as c (5 positives, all `routed-c` shortfalls).
- Incomplete reads: 1, the cpp nlohmann/json `tests/src/unit-iterators2.cpp`
  (the grammar's 64 MiB memory limit). It holds no positive.
- Outside the native scope, reader symbols with a non-zero span (counted,
  never scored): c 1,836, cpp 890, javascript 1,052, typescript 176, rust 1.
  Never-bind kinds joined, all at 0: c 2, cpp 678, javascript 1,508,
  typescript 1,224, python 5,172.

File unit, the unit the matrix's `record_agreement_files` counts. A file
matches when it is read and every in-scope declaration in it reads its label
(no shortfall and no wrong binding). No native tool rejected a file (Clang
error files are recovered and graded). Outside dispatch is a file the reader
skipped with a typed reason.

| Dialect | Files | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| C pool files | 1542 | 1365 | 0 | 0 |
| C++ pool files | 694 | 607 | 0 | 0 |
| Java pool files | 4563 | 4526 | 0 | 2 |
| C# pool files | 1890 | 1878 | 0 | 0 |
| JavaScript pool files | 1508 | 1481 | 0 | 0 |
| TypeScript pool files | 1224 | 1216 | 0 | 0 |
| Rust pool files | 768 | 766 | 0 | 1 |
| Python pool files | 1314 | 1314 | 0 | 0 |

## Adjudication

A cold critic, neither program, read 1,305 rows against the pinned source
(every subject checked at its pin and clean): every wrong binding, 30 per
shortfall shape or all, both hand-check draws, the cpp L9 and I14 rows.

| Dialect | Rows | Wrong confirmed | Shortfalls confirmed | Native-record errors | Labels upheld | Labels ruled wrong |
|---|---:|---:|---:|---:|---:|---:|
| c | 322 | 1 | 284 | 7 | 30 (hand-check) | 0 |
| cpp | 830 | 1 | 761 | 13 | 55 (30 hand-check, 5 L9, 20 I14) | 0 |
| java | 49 | 0 | 49 | 0 | 0 | 0 |
| csharp | 12 | 12 | 0 | 0 | 0 | 0 |
| javascript | 46 | 0 | 46 | 0 | 0 | 0 |
| typescript | 45 | 0 | 44 | 0 | 0 | 1 |
| rust | 1 | 0 | 1 | 0 | 0 | 0 |
| python | 0 | 0 | 0 | 0 | 0 | 0 |

- **Hand-check draws.** c `native-trailing-comment-of-declaration`, 30 of
  1682: the rows equal digest `b934c92c...`, 30/30 labels of 0 upheld (R4),
  reader 0 on all 30. cpp, 30 of 578: digest `3e036e97...`, 30/30 upheld,
  reader 0 on 29 and no symbol on 1.
- **L9 (cpp, 5).** All 5 labels of 0 upheld: R2 takes the lead as the native
  tool reports it, and no census flag makes these macros non-empty. The
  reader reads 0 on 3, has no symbol on 1, and binds the gmock row (the cpp
  wrong binding). Disclosed sensitivity: a reading that puts any macro
  expanding only to an attribute or `export` into the lead would bind
  `FMT_EXPORT`, `ATTRIBUTE_TARGET_POPCNT` and the gtest attributes, turning
  the gmock row correct and cpp all-files PARTIAL. That is a rule change and
  needs a new preregistration (Q3).
- **I14 / comment-inside-prefix (cpp, 20).** All 20 labels of 0 upheld (R5).
  The reader reads 0 on 6 and has no symbol on 14.
- **Native-record errors.** All 20 are in Clang error files. Clang records a
  macro instead of the declared entity; the label span is right for the line.
  They stay graded shortfalls and change no verdict.
- **Label correction (typescript, 1).** rxjs
  `src/internal/operators/bufferTime.ts:96:29`, PropertySignature `buffer`,
  filter L 90-95. The JSDoc sits above `const emit = (record: { buffer: ...`.
  R6 gives the block to the first declaration by lead: `const emit` (column
  5) before `buffer` (column 29), so `buffer` reads 0, as the TypeScript
  compiler reports. The filter chose `buffer` because the local `const` is
  outside the native scope. Corrected record: L 0,0, a correct-none (the
  reader has no symbol). W 4716 to 4715, shape
  `missing-symbol:PropertySignature:multi-line-run:/**:nested` 3 to 2. The
  filter is not edited.
- **python.** No row to adjudicate. The critic read 8 random bound positives
  at the pinned source; each label spans the docstring under its head.

## Window and skeleton (Q7)

Ruling Q7: window and skeleton may use the bound comment on the eight
dialects. They do, as Go has since Phase 1. A parent-versus-head diff of
the reader commit over 136 testdata files and every one of their 4,332 lines
classifies each change:

- `window -size 5`: 280 plans move, every one by the doc widening alone
  (centered to symbol 129, symbol to symbol 127, symbol to centered 20, a
  symbol window with a new start 4). `window` at the default size 100: 331
  move (centered to symbol 90, symbol to symbol 241). Every move disappears
  in a build with the widening disabled.
- `outline -skeleton`: 145 lines change, each from `doc=-` to a span.
- `extract`, `extract -rows`, `outline -format json`, `at` and `find` gain
  the two doc fields and nothing else. Plain `outline` text and `facts` are
  byte-identical.
- Pinned by `cmd/fathom-lang/testdata/golden/window-docspan-c.json` and
  `outline-skeleton-c.txt`. The window size and containment properties are
  dialect-neutral and hold (`TestWindowProperties`, `TestWindowClampProperties`,
  `FuzzWindow`).

On c, cpp and csharp, window and skeleton consume spans this run reads FAIL.
The known wrong shapes (a directive or an empty macro between the comment
and the lead) widen a window over a comment that does not document the
symbol. The matrix keeps those cells unmeasured.

## Phase 2 cost

`BenchmarkDocSpanDoor` in `internal/extractor/docspans_bench_test.go`, each
dialect's LX-6 fixture through the standalone door, median of 5
(`-count 5`), no `-race`, Apple M2 Pro, darwin/arm64. The product path asks
for no doc span and runs zero added queries (`TestProductPathRunsNoDocSpanQuery`).

| Dialect | No want, ns/op | Doc spans, ns/op | Time | Memory, KiB/op added |
|---|---:|---:|---:|---:|
| C | 668,881 | 682,978 | +2% | 18.4 |
| C++ | 825,543 | 973,510 | +18% | 24.6 |
| C# | 849,325 | 992,502 | +17% | 22.3 |
| Java | 507,949 | 533,902 | +5% | 18.1 |
| JavaScript | 662,539 | 770,706 | +16% | 14.3 |
| Python | 476,493 | 613,603 | +29% | 33.2 |
| Rust | 869,362 | 1,082,802 | +25% | 20.9 |
| TypeScript | 1,097,739 | 1,322,667 | +20% | 30.5 |

On the pools the reader read 13,503 files in about 69 s of wall time, one process per
subject.

## Matrix and debt

Per Foreman Q4, from this run:

- **python docspan: proven.** 1314/1314 pool files, 1360/1360 symbols. The LX-6 debt row is closed.
- **java, javascript, typescript, rust docspan: partial**, with the share in
  files and the symbol counts and shortfalls in the reason. Their LX-6 debt
  rows are closed. A partial cell uses the spans that bind; the shortfalls
  are misses, never wrong spans.
- **c, cpp, csharp docspan: unmeasured**, with an explicit disposition naming
  the wrong bindings. Their LX-6 debt rows stay. Each FAIL stays visible here
  until a second run under Q3 or a new preregistration reads it again.

## Plan box

LX-6 stays open. The fixture contract holds (zero wrong bindings on all nine
fixtures) and the window properties hold, but three dialects read FAIL on
the pools, the regrade decision under Q3 is open, and the typescript
silent misread breaks the reading contract that an incomplete read is
flagged. Per Foreman Q4 the box flips only when the final fixture, window,
output and reading contracts are verified on the candidate.

# Phase 2 run 2

## Run

Run 1 is kept above, unchanged, with its revision and results. Under
Foreman Q3 a reader-only correction is graded again on the same frozen
development population, with both runs reported and the affected bindings
adjudicated again by a cold critic. The verdicts below are run 2's and are
LX-6's Phase 2 verdicts. Every count in this section is from run 2.

- Reader: `fathom-lang extract` built at `db06d911f24979a31cc61b3b1911e4463dbf45e9`
  from a clean tree. That commit is the correction alone, on top of the run 1
  reader `2f14645cc`. Both graded commits sit on the main of their day,
  `eb995808b`. For integration the stack was then rebased, unchanged, onto a
  later main, and one csharp control test case was folded into the
  correction. Two facts tie the delivered commits to the graded ones:
  - The reader patch of each delivered commit has the same `git patch-id` as
    its graded commit, leaving out
    `internal/extractor/docspans_directive_test.go`.
  - A build of the delivered tip extracts all 26 subjects byte-identically to
    run 2's documents.

  Run 2 used the same select, extract and grade steps as
  run 1: 26 documents, each exit 0 with empty stderr, 13,503 files, about
  70 s of wall time.
- `census.py select`: exit 0. Its output is byte-identical to run 1's, and so
  are all 26 selection lists.
- `census.py grade`: exit 0, empty stderr. The output is local scratch with
  SHA-256 `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
- Nothing frozen moved: the filter, labels, pins, population, draws, bars and
  the 24 oracle digests are the preregistration's, as in run 1. Run 1's
  grade, adjudication rows and rulings were not overwritten.

## The correction

All three run 1 FAILs had one cause: the reader took the c, cpp or csharp
lead from the tree-sitter node start, which can hold text the native
preprocessor drops. The reader cannot run the preprocessor, so the
correction is conservative. Where the native lead may sit lower, the doc
reads 0 instead of binding across. It applies to c, cpp and csharp only
(`preprocessorBreak` in `internal/extractor/tsextract_docspans.go`, which
states the rule in its comment). The other five dialects read exactly as in
run 1.

1. **Directive lines.** A preprocessor directive line (`#if`, `#ifdef`,
   `#else`, `#endif`, `#define`, `#pragma` and the like) anywhere from the
   lead line down to the line above the declaration's name makes the doc read
   0. The scan runs to the name, not only to the first token. This catches
   the libuv case, where tree-sitter-c folds the `#endif` into the
   `function_definition` as an ERROR. A directive counts only outside any
   `(...)` or `{...}` (I12), so a directive in a body, or in a typedef'd enum
   body before the name, does not count. Without that limit, curl
   `lib/http.c:2909` `http_hd_t`, a correct binding with `#ifndef` lines
   inside its enum body, became a shortfall. A directive that wraps the whole
   declaration starts above the lead and ends the run, as before.
2. **Folded macro lines (c, cpp; owner decision O1).** An own-line
   macro-like line, meaning an identifier or a call-like macro alone on its
   line, that tree-sitter folds into the declaration start makes the doc read
   0. The exception is a macro where every `#define` of that name in the same
   file expands to an attribute form only (`__attribute__`, `__declspec` or
   `[[...]]`). Under I9 an own-line macro joins the lead only when Clang sees
   it expand to an attribute, and the frozen fixture
   (`pkg/lang/testdata/lx6/c/shapes.c:80-84`, `shapes.exported` 82-82,
   `export-macro-own-line-in-lead`) shows that tree shape alone cannot tell
   such a macro from an empty one. So a macro with an empty or
   non-attribute `#define` (for example under `#else`), or with no `#define`
   in the file, reads 0. An export macro defined in a header (`UV_EXTERN`,
   `CURL_EXTERN`) is therefore a shortfall, never a wrong binding. These
   still bind (run 2's claim; "Run 6 (FIX 1 final round, F85-R5)" states what holds now):
   - a type alone on the line above the name (`size_t`, `CURLcode`, a
     return type), when the remaining code up to the name is only `*`, `&`,
     `(`, cv-qualifiers or `X::` qualifiers (a constructor or destructor has
     no type, so a line above one never counts as its type);
   - a specifier keyword;
   - an own-line `[[nodiscard]]`.

`TestDocSpansPreprocessorBreak` in
`internal/extractor/docspans_directive_test.go` was red first on the run 1
reader and is green now. It holds the three run 1 repros and these controls:

- a directive wrapping the whole declaration, which binds as before;
- csharp `#if`/`#endif` above the attribute, which reads 0 as before;
- an own-line `[[nodiscard]]`, which binds;
- an export macro `#define`d to `__attribute__` in the same file, which binds;
- the same macro also `#define`d empty under `#else`, which reads 0;
- a macro defined only in a header, which reads 0;
- `size_t` or `CURLcode` alone on the line above the name, which binds.

Out of scope and unchanged: the Rust raw identifier (`r#async` misses the
join) stays a disclosed PARTIAL.

## Fixtures (run 2)

`TestLX6DocSpanFixtures` matches every committed fixture label exactly on all
eight dialects (zero wrong bindings, zero shortfalls), as in run 1, so every
dialect was run on its pool.

## Verdicts (final)

Superseded by run 3, which reads these same numbers on the FIX 1 reader: see "Phase 2 run 3 (FIX 1)".

By the bars (F52-R3, F52-R6), run 2's rulings and run 1's rulings on every
row run 2 did not change. For c and cpp the all-file row is the dialect's
verdict and the clean row is the control (Q1). Inconclusive is 0 everywhere,
and every pool and clean subset clears the 200 would-bind and 3 subject bar,
so no dialect is UNMEASURED.

| Dialect | Files | Verdict | B / W | Share | Shortfalls | Inconclusive | Wrong | Subjects with a positive | Run 1 |
|---|---|---|---|---:|---:|---:|---:|---:|---|
| c | all | PARTIAL | 2403 / 3609 | 66.58% | 1206 | 0 | 0 | 3 | FAIL, 2403 / 3609, 1 wrong |
| c | clean | PARTIAL | 267 / 400 | 66.75% | 133 | 0 | 0 | 3 | FAIL, 267 / 400, 1 wrong |
| cpp | all | PARTIAL | 3696 / 5024 | 73.57% | 1328 | 0 | 0 | 3 | FAIL, 3780 / 5024, 1 wrong |
| cpp | clean | PARTIAL | 2804 / 3890 | 72.08% | 1086 | 0 | 0 | 3 | PARTIAL, 2886 / 3890 |
| java | all | PARTIAL | 18451 / 18500 | 99.74% | 49 | 0 | 0 | 3 | the same |
| csharp | all | PROVEN | 3697 / 3697 | 100.00% | 0 | 0 | 0 | 3 | FAIL, 3697 / 3697, 12 wrong |
| javascript | all | PARTIAL | 12094 / 12258 | 98.66% | 164 | 0 | 0 | 3 | the same |
| typescript | all | PARTIAL | 4660 / 4715 | 98.83% | 55 | 0 | 0 | 4 | the same |
| rust | all | PARTIAL | 7367 / 7368 | 99.99% | 1 | 0 | 0 | 4 | the same |
| python | all | PROVEN | 1360 / 1360 | 100.00% | 0 | 0 | 0 | 3 | the same |

- **No dialect reads FAIL.** The grader reports 0 wrong bindings in every
  dialect and in both the all-file and clean views.
- **typescript** keeps run 1's label correction. The grader reads 4660/4716
  with 56 shortfalls, as in run 1, and the critic's ruling brings W to 4715.
- **cpp** gives up 84 correct bindings to the folded-macro rule (below). Its
  share falls from 75.24% to 73.57%.
- **c** and **csharp** lose no binding: B is the same as in run 1.

## Changed bindings

Between the two runs, 101 reader symbols changed span, all in c, cpp and
csharp. Every run 2 span among them is 0. The correction only adds a
`continue` that drops a binding, so it cannot create or move a span.

| Dialect | Change | Count | Where |
|---|---|---:|---|
| csharp | wrong to correct-none | 12 | Polly 7, Newtonsoft.Json 5: the 12 run 1 wrong bindings |
| c | wrong to correct-none | 1 | libuv `src/threadpool.c:168` |
| cpp | wrong to correct-none | 1 | fmt `test/gtest/gmock-gtest-all.cc:11798` |
| cpp | bound to shortfall | 84 | nlohmann/json 82, fmt 2 |
| c, cpp | outside the native scope, span to 0 | 3 | libevent `evthread-internal.struct` (under `EVENT2_EXPORT_SYMBOL`), fmt `StackLowerThanAddress` and `StackGrowsDown` |

The three outside-scope symbols are counted, never scored, and change no
metric.

## Shortfalls the correction adds

All 84 are cpp `unbound` rows whose run 1 span equalled the label. In each,
an own-line macro sits in the lead, and no `#define` in the same file
expands only to an attribute. The native shape of every one is `agree`.

| Subject | Macro on its own line | Count |
|---|---|---:|
| nlohmann/json | `JSON_HEDLEY_WARN_UNUSED_RESULT` | 58 |
| nlohmann/json | `JSON_HEDLEY_NON_NULL(...)` | 14 |
| nlohmann/json | `JSON_HEDLEY_RETURNS_NON_NULL` | 5 |
| nlohmann/json | `NLOHMANN_BASIC_JSON_TPL_DECLARATION` (expands to `template<...>`, not an attribute) | 3 |
| nlohmann/json | `JSON_HEDLEY_PURE` | 2 |
| fmtlib/fmt | `GTEST_ATTRIBUTE_NO_SANITIZE_MEMORY_` | 2 |

- **Header-defined macros: 26.** These are 24 rows in
  `include/nlohmann/json.hpp`, whose macros are defined in other headers,
  and the 2 fmt rows, whose macros are defined only in `gtest.h`.
- **Defined in the file with a non-attribute alternative: 58.** These rows
  are in the amalgamated `single_include/nlohmann/json.hpp` (29) and
  `tests/abi/include/nlohmann/json_v3_10_5.hpp` (29). Each file does
  `#define` the macro, but also as empty or as a non-attribute form
  (`_Check_return_`, `_Pragma`).
- The 82 nlohmann rows are in clean files. The 2 fmt rows are in a Clang
  error file.
- c and csharp gain no shortfall. The c macro shapes the rule covers (for
  example libevent's `EVENT2_EXPORT_SYMBOL`) were already `missing-symbol`
  rows in run 1.

cpp shortfall shapes that changed. Every other shape count in every dialect
is run 1's.

| Shape | All files, run 1 | All files, run 2 | Clean, run 1 | Clean, run 2 |
|---|---:|---:|---:|---:|
| `unbound:method:lead-above-name:multi-line-run:///:nested` | 12 | 81 | 12 | 81 |
| `unbound:method:lead-above-name:///:nested` | 8 | 12 | 8 | 12 |
| `unbound:method:lead-above-name:multi-line-run:/*!:nested` | 3 | 7 | 3 | 7 |
| `unbound:function:lead-above-name:multi-line-run:///:nested` | 37 | 40 | 37 | 40 |
| `unbound:function:lead-above-name:multi-line-run:/*!:nested` | 9 | 11 | 9 | 11 |
| `unbound:function:lead-above-name:multi-line-run://:nested` | 2 | 4 | 2 | 2 |

## Per-subject split (run 2)

Only these rows changed. Every other subject row is run 1's.

| Dialect | Subject | Files | W | B | Shortfalls | Inconclusive | Wrong | Clean B / W |
|---|---|---:|---:|---:|---:|---:|---:|---|
| c | libuv/libuv | 369 | 351 | 252 | 99 | 0 | 0 | 150 / 221 |
| cpp | fmtlib/fmt | 71 | 2065 | 1451 | 614 | 0 | 0 | 616 / 1001 |
| cpp | nlohmann/json | 476 | 2345 | 1763 | 582 | 0 | 0 | 1742 / 2324 |
| csharp | App-vNext/Polly | 801 | 1839 | 1839 | 0 | 0 | 0 | n/a |
| csharp | JamesNK/Newtonsoft.Json | 944 | 1758 | 1758 | 0 | 0 | 0 | n/a |

## Raw and filtered agreement (run 2)

Only these rows changed. Raw falls on csharp because Roslyn binds across the
directive, as the preregistration's `directive-between` shape records.

| Dialect | Files | Joined symbols | Raw agree | Filtered agree |
|---|---|---:|---:|---:|
| c | all | 17781 | 15769 (88.68%) | 17775 (99.97%) |
| c | clean | 4718 | 4282 (90.76%) | 4714 (99.92%) |
| cpp | all | 15244 | 14272 (93.62%) | 15077 (98.90%) |
| cpp | clean | 11941 | 11007 (92.18%) | 11776 (98.62%) |
| csharp | all | 22852 | 22657 (99.15%) | 22852 (100.00%) |

On the difference shapes, cpp `code-between` reads 34 correct-none and 0
wrong (run 1: 33 and 1), and csharp `directive-between` reads 24
correct-none and 0 wrong (run 1: 12 and 12). The c wrong binding was an
`agree-none` row and is now correct-none. Every other cell of the run 1
class table holds.

## File accounting (run 2)

Inconclusive, missing files, read errors, misrouted files, routed headers
and the one incomplete read are as in run 1. Outside the native scope,
reader symbols with a non-zero span: c 1,835 and cpp 888 (run 1: 1,836 and
890). The other dialects are unchanged.

File unit, as in run 1. This table is the one the matrix reads.

| Dialect | Files | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| C pool files, run 2 | 1542 | 1366 | 0 | 0 |
| C++ pool files, run 2 | 694 | 607 | 0 | 0 |
| Java pool files, run 2 | 4563 | 4526 | 0 | 2 |
| C# pool files, run 2 | 1890 | 1890 | 0 | 0 |
| JavaScript pool files, run 2 | 1508 | 1481 | 0 | 0 |
| TypeScript pool files, run 2 | 1224 | 1216 | 0 | 0 |
| Rust pool files, run 2 | 768 | 766 | 0 | 1 |
| Python pool files, run 2 | 1314 | 1314 | 0 | 0 |

c gains the libuv file, and csharp gains its 12 files. The 84 new cpp
shortfalls are all in files that already held a shortfall, so cpp's matched
count stays 607. typescript includes run 1's label correction.

## Adjudication (run 2)

A cold critic, neither program, read the pinned source for every one of the
101 changed rows and for the run 2 wrong list, which is empty.

- **14 wrong to correct-none: all CORRECT.** Every label is 0, and each row
  has a directive between the end of the doc and the name (R2): 12 csharp
  `#if` / `[Serializable]` / `#endif`, libuv's `#ifdef __MVS__` /
  `#endif` around an `__attribute__`, and the fmt gmock row, whose four
  `GTEST_ATTRIBUTE_NO_SANITIZE_*_` macros are defined only in `gtest.h`
  (I9).
- **84 cpp bound to shortfall: all honest shortfalls.** Every label is
  non-zero, the run 1 span equalled it, and the run 2 rule reads 0 because
  the lead holds an own-line macro without an attribute-only `#define` in the
  file.
- **3 outside-scope rows:** all follow the rule and affect no metric.
- **No new wrong binding.** All 101 run 2 spans are 0, and the correction is
  gated to c, cpp and csharp.
- The critic corrected the fix writer's macro and header counts. The table
  above uses the corrected figures.

The critic read every changed row, which covers every instance the
correction added to a shortfall shape. The unchanged rows keep their run 1
rulings, including the typescript label correction and the hand-check draws.

## Window and skeleton (run 2)

The Q7 ruling stands. On c, cpp and csharp, window and skeleton now consume
spans that read no FAIL. The correction only drops spans to 0, which window
and skeleton read as no doc (`doc=-`), as on any unbound symbol. The pinned goldens
(`window-docspan-c.json`, `outline-skeleton-c.txt`) and the window property
tests are unchanged and green.

## Cost (run 2)

`BenchmarkDocSpanDoor` at the correction, measured as in run 1 (median of 5,
no `-race`, the same machine). Only the three corrected dialects are shown.
The other five are within run-to-run noise of run 1. The product path still
asks for no doc span and runs no added query.

| Dialect | No want, ns/op | Doc spans, ns/op | Time | Memory, KiB/op added | Run 1 time, memory |
|---|---:|---:|---:|---:|---|
| C | 665,651 | 675,016 | +1% | 21.5 | +2%, 18.4 |
| C++ | 820,895 | 983,218 | +20% | 25.9 | +18%, 24.6 |
| C# | 833,824 | 1,016,078 | +22% | 35.3 | +17%, 22.3 |

The prefix scan and the same-file `#define` table cost C# most: about 13
KiB more per fixture read than run 1. On the pools the reader read 13,503
files in about 70 s of wall time (run 1: 69 s).

## Matrix and debt (final)

The matrix now cites run 3: see "Phase 2 run 3 (FIX 1)".

Per Foreman Q4, from run 2:

- **csharp docspan: proven.** 1890/1890 pool files, 3697/3697 symbols. Its
  LX-6 debt row is closed.
- **c and cpp docspan: partial**, with the file share and with the symbol
  counts, the shortfall causes and the conservative preprocessor rule in the
  reason. Their LX-6 debt rows are closed. A partial cell uses the spans that
  bind. The shortfalls are misses, never wrong spans.
- **python proven; java, javascript, typescript and rust partial**, as in
  run 1. Their reasons now cite run 2, which reads them the same.
- No dialect reads FAIL or UNMEASURED, so no docspan cell of these eight
  dialects stays unmeasured and none keeps LX-6 debt.

## Plan box (run 2)

LX-6 stays open. Run 2 meets every bar the row names: zero wrong bindings
on all nine fixtures, the window size and containment properties, skeleton
output and the window verb exercised, and this published proof. No pool
dialect reads FAIL. Two things keep the box open:

1. Foreman Q2 and Q4 put the claim in the solo landing, which gates the
   accepted reader and this reading together and verifies the claim on the
   candidate with all-plan strict. This branch has not been through that
   gate.
2. Run 1's typescript silent misread is still open. In four fp-ts files the
   reader loses declarations while the file reads complete, which breaks F1
   (a read the engine could not finish is flagged). It costs shortfalls
   only, never a wrong span, and it is not one of the row's bars. The
   landing decides whether it blocks the box or moves to its own row.

# Phase 2 run 3 (FIX 1)

## Run

Runs 1 and 2 are kept above as records, their data unchanged, with pointer
lines to this section added. Under Foreman Q3 a
reader-only correction is graded again on the same frozen development
population, with every run reported and the changed bindings adjudicated by
a cold critic. Run 3 grades FIX 1, a correction of run 2's folded-macro
rule. Run 4 (section "Run 4 (FIX 1 round 2)" below), run 5 (section
"Run 5 (FIX 1 round 3)"), run 6 (section "Run 6 (FIX 1 final round,
F85-R5)") and run 7 (section "Run 7 (K581)") read the same verdicts on the
round 2, round 3, final round and round 5 readers, and they are LX-6's
final Phase 2 verdicts. Every
count in this section is from run 3.

- Reader: `fathom-lang extract` built at `c9ac5ba08f1684903e8f7cfa2fd0fa7d9a5d95b5`
  from a clean tree (`vcs.modified` false). That commit is FIX 1 alone, on
  top of `4ce33b7b4`, the delivered form of the run 2 reader.
- Graded is delivered: run 3 grades the delivered commit itself, so no
  rebase or `git patch-id` note is needed. The reading commit above it
  changes no reader code, only this reading, the evidence file, the change
  notes and the generated `pkg/lang/capabilities.json`.

  For integration the stack was later rebased onto public main `6304a2131`.
  Four facts tie it to run 7. First, 6 of its 8 commits keep their
  `git patch-id`, and the other 2 differ only in context lines. Second, a
  build of the new tip produces selection lists and grade output
  byte-identical to run 7's. Third, each of the 26 reader documents is
  either byte-identical to run 7's (16) or equal to it once the five
  fingerprint fields are removed (10). Main's door now emits those fields
  for python, typescript and javascript. Fourth, every doc span is
  unchanged.
- `census.py select`: exit 0, every subject reports ok, and all 26 selection
  lists equal run 2's.
- Extract: run 2's script with only the binary and output directories
  changed. 26 documents, each exit 0 with empty stderr, about 111 s of wall
  time (run 2: 70 s). Every subject slowed, google/guava (Java) from 11 s to
  19 s, so the rise is machine load, not the c and cpp scan (see Cost).
- `census.py grade`: exit 0, empty stderr. Its output is byte-identical to
  run 2's, SHA-256 `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
  Control: the same command on run 2's reader documents reproduces run 2's
  output byte for byte.
- All 26 reader documents are byte-identical to run 2's.
- Nothing frozen moved: the filter, labels, pins, population, draws, bars and
  the 24 oracle digests are the preregistration's. Runs 1 and 2's grades,
  adjudication rows and rulings were not overwritten.

## The finding

The W2 review (F1) found that run 2's exception was computed once per file
and keyed by macro name alone, so a later attribute-only `#define` licensed
an earlier use. Its repro compiles without error under Clang, with
`flags.h` holding `#define W2_API`:

    #include "flags.h"

    /// Doc before a macro whose current expansion is empty.
    W2_API
    int dropped(void) { return 0; }

    #undef W2_API
    #define W2_API __attribute__((used))

    /// Doc before the same macro when it expands to an attribute.
    W2_API
    int kept(void) { return 0; }

Clang through the frozen filter reads `dropped` 0-0 and `kept` 10-10. The
run 2 door read `dropped` 3-3, a wrong binding, and `kept` 10-10. The run 3
door reads `dropped` 0-0 and `kept` 10-10. The frozen pool holds no instance
of the shape (see Adjudication), which is why run 2's verdicts did not show
it.

## The source-order rule (owner decision)

This replaces run 2's exception (rule 2 of "The correction") in c and cpp.
For an own-line macro line that the parse folds into the declaration start,
the reader walks the file's directive lines in source order up to the use
line and tracks that macro name's state (`macroEvents` and `stateAt` in
`internal/extractor/tsextract_docspans.go`, which replace the per-file
`attributeMacros` table and state the rule in their comment):

- It starts **unknown**, because a header may define it.
- An unconditional `#define` whose expansion is only `__attribute__`,
  `__declspec` or `[[...]]` makes it **attribute**.
- Any other unconditional `#define` makes it **non-attribute**.
- `#undef` makes it **undefined**.
- A `#define` or `#undef` of that name inside a conditional block (`#if`,
  `#ifdef`, `#ifndef`, `#elif` or `#else`, up to the matching `#endif`) makes
  it **ambiguous** until a later unconditional `#define` or `#undef`. A
  strict file-wide include guard is not a conditional: the outermost
  `#ifndef X` followed by `#define X`, whose matching `#endif` is the file's
  last line of code.
- The doc is kept only when the state at the use is attribute. Every other
  state reads 0, a shortfall.

As run 3 shipped it, this rule could still bind wrong outside the pool: its
cold critic found three error-free C shapes it bound where Clang reads 0
(K521 to K523). Run 4 corrects them, and "Run 4 (FIX 1 round 2)" below
states what the rule then guarantees and what it cannot see. The
guarantee that holds now is in "Run 6 (FIX 1 final round, F85-R5)".

The directive rule, the other dialects and K491 are unchanged. Against run
2, the rule narrows in three ways: a `#define` after the use, one undone by
`#undef`, and one under a conditional are no longer evidence. A macro
defined only in a header was already 0. It widens in one: a conditional
`#define` followed by an unconditional `#undef` and attribute `#define` now
binds, as Clang does.

`TestDocSpansFoldedMacroSourceOrder` in
`internal/extractor/docspans_directive_test.go` was red first on the run 2
reader, with 7 cases: the review repro, a `#define` after the use, an
`#undef` before it, an attribute `#define` under `#ifdef`/`#else`, the
settled case that now binds, an `#ifndef`/`#define` pair that is not a
file-wide guard, and the cpp order case. It is green now, with these
controls, which read the same on both readers:

- a prior unconditional attribute `#define` (the I9 frozen fixture shape,
  `pkg/lang/testdata/lx6/c/shapes.c:80-84`), which binds;
- a redefinition that is not attributes only, which reads 0;
- a strict include guard around an attribute `#define`, which binds;
- the C# modifier alone on its line (K511), which binds, because the rule
  is c and cpp only.

`TestDocSpansPreprocessorBreak` and its run 2 controls stay green.

## Fixtures (run 3)

`TestLX6DocSpanFixtures` matches every committed fixture label exactly on all
eight dialects (zero wrong bindings, zero shortfalls), as in runs 1 and 2.

## Verdicts (final)

By the bars (F52-R3, F52-R6), run 3's rulings and the run 2 and run 1
rulings on every row run 3 did not change, which is every row. For c and
cpp the all-file row is the dialect's verdict and the clean row is the
control (Q1). Inconclusive is 0 everywhere, and every pool and clean subset
clears the 200 would-bind and 3 subject bar, so no dialect is UNMEASURED.

| Dialect | Files | Verdict | B / W | Share | Shortfalls | Inconclusive | Wrong | Subjects with a positive | Run 2 |
|---|---|---|---|---:|---:|---:|---:|---:|---|
| c | all | PARTIAL | 2403 / 3609 | 66.58% | 1206 | 0 | 0 | 3 | the same |
| c | clean | PARTIAL | 267 / 400 | 66.75% | 133 | 0 | 0 | 3 | the same |
| cpp | all | PARTIAL | 3696 / 5024 | 73.57% | 1328 | 0 | 0 | 3 | the same |
| cpp | clean | PARTIAL | 2804 / 3890 | 72.08% | 1086 | 0 | 0 | 3 | the same |
| java | all | PARTIAL | 18451 / 18500 | 99.74% | 49 | 0 | 0 | 3 | the same |
| csharp | all | PROVEN | 3697 / 3697 | 100.00% | 0 | 0 | 0 | 3 | the same |
| javascript | all | PARTIAL | 12094 / 12258 | 98.66% | 164 | 0 | 0 | 3 | the same |
| typescript | all | PARTIAL | 4660 / 4715 | 98.83% | 55 | 0 | 0 | 4 | the same |
| rust | all | PARTIAL | 7367 / 7368 | 99.99% | 1 | 0 | 0 | 4 | the same |
| python | all | PROVEN | 1360 / 1360 | 100.00% | 0 | 0 | 0 | 3 | the same |

- **No dialect reads FAIL**, and the grader reports 0 wrong bindings in
  every dialect and view.
- **typescript** keeps run 1's label correction: the grader reads 4660/4716
  with 56 shortfalls, and the critic's ruling brings W to 4715. The fp-ts
  completeness defect stays open (Plan box).

## Changed bindings and the shortfalls the rule adds

0 reader symbols changed span between runs 2 and 3, in any dialect, inside or
outside the native scope. So the rule adds no shortfall on the pool, and
there is no macro to name. Every shape count, per-subject row, raw and
filtered agreement figure and the file accounting are run 2's, and run 2's
tables above stand for run 3.

The rule can add shortfalls outside the pool, by construction: an own-line
attribute macro whose only same-file `#define` sits under a conditional, or
after the use, now reads 0 where Clang may bind. The pool shows how common
the first is (Adjudication).

## File accounting (run 3)

As in run 2. This table is the one the matrix reads.

| Dialect | Files | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| C pool files, run 3 | 1542 | 1366 | 0 | 0 |
| C++ pool files, run 3 | 694 | 607 | 0 | 0 |
| Java pool files, run 3 | 4563 | 4526 | 0 | 2 |
| C# pool files, run 3 | 1890 | 1890 | 0 | 0 |
| JavaScript pool files, run 3 | 1508 | 1481 | 0 | 0 |
| TypeScript pool files, run 3 | 1224 | 1216 | 0 | 0 |
| Rust pool files, run 3 | 768 | 766 | 0 | 1 |
| Python pool files, run 3 | 1314 | 1314 | 0 | 0 |

## Adjudication (run 3)

A cold critic, neither program, checked the receipt and ruled PASS. The
changed-binding list and the run 3 wrong list are both empty, recomputed
independently, so there is no row to rule on, and run 2's rulings stand.

The critic also hunted the FIX 1 class with its own parser over every c and
cpp file in the population, tracking `#define` and `#undef` in source order,
conditional depth and strict include guards:

- The pool holds 226 attribute-only `#define`s. Every one that names a macro
  used on its own line sits inside a conditional that is not an include
  guard.
- Of 893 own-line uses of macros defined in the same file, 719 are
  ambiguous at the use, 153 non-attribute or undefined, 21 unknown and 0
  attribute. The exception never fires on the pool, under run 3's rule or,
  since the documents are byte-identical, under run 2's.
- All 45 bound c and cpp symbols with a macro-like line between the doc and
  the name bind for another reason: 12 curl enum typedefs (the line is the
  last enumerator), 8 libevent type lines above the name, 8 nlohmann
  template or hedley lines the parse does not fold into the definition (the
  label equals the span on each), and 17 misparsed symbols outside the
  population, which are not graded.
- Probes with the run 3 binary: a header-only macro reads 0, a prior
  attribute `#define` binds, a conditional `#define` reads 0, and a
  `#define` after the use reads 0.

Two observations predate FIX 1 and read the same in run 2: in cpp, a
`LOCAL_ATTR` macro `#define`d to `__attribute__((used))` above an own-line
use reads 0 where a two-letter name binds (a shortfall only), and libevent
files with Clang errors mint misparsed `struct` symbols that carry a doc
(outside the population, not graded).

## Window and skeleton (run 3)

As in run 2. The rule only decides whether a span binds or reads 0, the pool
spans are run 2's, and the pinned goldens and window property tests are
unchanged and green.

## Cost (run 3)

The scan changed in c and cpp, so `BenchmarkDocSpanDoor` was run again for
them, as a paired run: the run 2 reader (`4ce33b7b4`, built through a Go
overlay) and the run 3 reader alternated 5 times in the same window, median
of 5, no `-race`, the same machine. The machine was loaded (load average
15 to 20), so absolute times sit above run 2's, and the pairs, not the
absolutes, measure the change.

| Dialect | Reader | No want, ns/op | Doc spans, ns/op | Time | Memory, KiB/op added |
|---|---|---:|---:|---:|---:|
| C | run 2 | 706,581 | 750,921 | +6% | 21.5 |
| C | run 3 | 710,298 | 755,201 | +6% | 43.7 |
| C++ | run 2 | 875,422 | 1,046,558 | +20% | 26.0 |
| C++ | run 3 | 875,281 | 1,074,737 | +23% | 26.0 |

- **C**: no time change (+0.6% on the doc-span read). The source-order
  event table adds about 22 KiB per read of the C fixture.
- **C++**: +2.7% on the doc-span read, inside the run 2 reader's own
  spread in this window (1,030,684 to 1,126,399 ns/op). Memory is unchanged.
- The other six dialects run no changed code. The product path still asks
  for no doc span and runs no added query.

## Matrix and debt (final)

Per Foreman Q4, from run 3. The cells and their counts are run 2's, and their
reasons now cite run 3 and its source-order macro rule:

- **csharp and python docspan: proven.** csharp 1890/1890 pool files,
  3697/3697 symbols; python 1314/1314 files, 1360/1360 symbols.
- **c and cpp docspan: partial**, with the file share, the symbol counts,
  the shortfall causes and the conservative preprocessor rule in the
  reason. A partial cell uses the spans that bind. The shortfalls are misses,
  never wrong spans.
- **java, javascript, typescript and rust: partial.**
- No dialect reads FAIL or UNMEASURED, so no docspan cell of these eight
  dialects stays unmeasured, and every LX-6 docspan debt row stays closed.

## Plan box (run 3)

LX-6 stays open, for run 2's two reasons: the claim is verified at the solo
landing (Foreman Q2 and Q4), which this branch has not been through, and
run 1's typescript silent misread in four fp-ts files (a completeness
defect, shortfalls only, outside FIX 1) is still open.

## Run 4 (FIX 1 round 2)

Run 3's cold critic found three shapes where the run 3 door bound a doc
and Clang, through the frozen filter, reads 0. Each file compiles without
error:

- **K521**: `#pragma push_macro` and `pop_macro` restore an earlier empty
  definition after the attribute `#define` (`popmacro.c`, door 7-7).
- **K522**: an `#include` between the attribute `#define` and the use
  redefines the macro (`inc-after.c`, `inc-nexts.c`).
- **K523**: the file `#define`s the attribute keyword itself,
  `#define __declspec(x)` or `#define __attribute__(x)` (`declspec.c`,
  `attrempty.c`).

The owner ruled for c and cpp, keeping the correction reader-only and
narrowing. Both rulings are in `macroEvents.stateAt` at `129fb2de9`:

- **R-a (K521, K522).** An `#include`, `#include_next` or `#import`, or a
  `#pragma` that names `push_macro` or `pop_macro`, after the macro's latest
  `#define` or `#undef` and before the use, makes the state unknown. The doc
  reads 0.
- **R-b (K523, generalized).** An attribute-only expansion is evidence only
  when no identifier in it is the subject of a `#define` or `#undef`
  anywhere in the file before the use. That covers the keyword
  (`__attribute__`, `__attribute` or `__declspec`), every attribute name and
  argument token (`used`, `dllexport`), the identifiers inside `[[...]]`,
  and the arguments at a function-like use. Otherwise the state is
  ambiguous, and the doc reads 0.

What this guarantees: no wrong binding follows from any in-file evidence
the rule models, which is the file's directives in source order, outside
comments and string literals, and none occurs in the frozen pool. What a
header does is invisible to the reader. A header read after the attribute
`#define` is caught only through the `#include` line that reads it (R-a).
A header read before the use that defines the attribute keyword or an
attribute token, or a file the build forces in, is not seen, so a kept doc
can still be wrong there. This replaces the unqualified "never a wrong
binding" of run 3's rule. Run 5 narrows it again (section "Run 5 (FIX 1
round 3)"), and run 6 replaces it with the final guarantee (section "Run 6
(FIX 1 final round, F85-R5)").

### Cases

- `TestDocSpansFoldedMacroResets` in
  `internal/extractor/docspans_directive_test.go` was red first on
  `c9ac5ba08` with 11 cases: the five critic shapes, `#include_next`,
  `#import`, an attribute argument `#define`d after the attribute `#define`,
  one `#undef`d before it, a `#define`d argument at a function-like use, and
  a `#define`d identifier inside `[[...]]`. It is green now, with two
  controls that bind on both readers: an `#include` and `push_macro` before
  the attribute `#define` with a `pop_macro` after the use, and a
  `[[gnu::visibility("default")]]` macro after an `#include`.
- Every earlier control is green: the I9 fixture shape, the foreman repro
  (`dropped` 0-0, `kept` 10-10), the strict include guard, `settle.c` and
  the C# modifier (K511), with `TestDocSpansFoldedMacroSourceOrder` and
  `TestDocSpansPreprocessorBreak`.
- Through `clangdoc.py` and `filter.py`, as the foreman ran them: the
  critic's 26 declarations and the 8 new shape files bind no doc where the
  oracle reads 0 (run 3 bound 8). The rulings add 3 shortfalls on those
  files, where an argument token is `#define`d or `#undef`d and Clang still
  binds.
- The K491 native-versus-reader probe over 100 files reads 1 wrong
  binding, the disclosed same-line `ctl3` shape, as before. 8 wrong
  bindings are gone and none is new.

### Receipts

- Reader: `fathom-lang extract` built at `129fb2de9212dd38edabab0419056b7b5b6fb7c9` from a clean tree
  (`vcs.modified` false). It is the round 2 fix alone on top of `c9ac5ba08`.
- `census.py select`: exit 0, every subject ok, and its output and all 26
  selection lists equal run 3's.
- Extract: run 3's script with only `run3` replaced by `run4`. 26 documents,
  each exit 0 with empty stderr, about 70 s of wall time. All 26 are
  byte-identical to run 3's.
- `census.py grade` through `runcensus.py`: exit 0, empty stderr, output
  byte-identical to run 3's, SHA-256
  `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
- Changed bindings against run 3: 0, inside or outside the native scope.
  The run 4 wrong list is empty. There is no row to adjudicate, and run 3's
  rulings, verdicts, tables and matrix counts stand for run 4.
- Door replay against `1783fceec`: 19 of 19 subjects, 247 comparisons,
  0 diffs. `TestLX6DocSpanFixtures` is exact on all eight dialects, and the
  focused `go test -race` is green.
- Nothing frozen moved. Runs 1 to 3 keep their data, and their files were
  not overwritten.

### Matrix (run 4)

The cells and counts are run 3's. The c and cpp reasons now cite run 4 and
state the guarantee as above, in place of "never a wrong binding", and
their evidence adds `TestDocSpansFoldedMacroResets`.

### Plan box (run 4)

LX-6 stays open, for the two reasons of "Plan box (run 3)".

## Run 5 (FIX 1 round 3)

Run 4's cold critic found more spellings that the round 2 door bound and
Clang, through the frozen filter, reads 0. Each file compiles without error:

- **K551**: digraph (`%:`) and backslash-newline spliced spellings of
  `#define`, `#include` and `#pragma` (`def-digraph.c`, `def-splice.c`,
  `def-splice2.c`, `inc-splice.c`, `prag-digraph.c`, `prag-splice.c`,
  `prag-splice2.c`).
- **K552**: the `_Pragma("pop_macro(...)")` operator, on its own line,
  inline and inside a macro (`op1.c` to `op3.c`).
- **K553**: a test gap. Dropping the "before the use" check survived.
- **K554**: a shortfall only. A cpp `[[nodiscard]]` macro defined cleanly
  reads 0 where Clang binds (`br-ok.cpp`, and `br-after.cpp` with a
  `#define nodiscard` after the use). It is disclosed and not fixed.
- **K555**: run 2's section still said "never a wrong binding" without
  qualification. It now carries a pointer to this section.

The owner ruled to stop chasing spellings one at a time. In c and cpp the
folded-macro attribute exception is now off for the whole file, so every
folded own-line macro reads 0, when the file holds any of these
(`docText.unmodelledPreprocessor` at `37518fb4f`):

- (a) a line whose first non-blank characters are `%:`, a digraph
  directive;
- (b) the trigraph `??=`;
- (c) a backslash at the end of a line, white space after it allowed, on a
  line that is or continues a directive (any line of a spliced run that
  starts with `#` or `%:`, including a line that a `//` comment swallows),
  or a line splice inside an identifier;
- (d) the text `_Pragma` or `__pragma` anywhere in the file;
- (e) the text `push_macro` or `pop_macro` anywhere in the file.

The checks read the raw lines, comments and string literals included. R-a,
R-b and the source-order rule are unchanged. R-a's reset at a `push_macro`
or `pop_macro` pragma is now subsumed by (e).

What this guarantees: the exception fires only in files free of (a) to
(e), and there it binds only on modelled in-file evidence, which is the
file's directives above the use, in source order, outside comments and
string literals. What a header does stays invisible to the reader, as in
run 4. A header read before the use that defines the attribute keyword or
an attribute token, or a file the build forces in, can still make a kept
doc wrong. Run 5's critic showed this wording claims too much: a splice,
a lone CR or a BOM can move a comment, string or line boundary, so "outside
comments and string literals" did not hold (K571 to K575). Run 6 replaces
it with the final guarantee (section "Run 6 (FIX 1 final round, F85-R5)").

On the pool, (c) is what fires: 337 of the 2,236 c and cpp pool files hold
a multi-line directive (82 libuv, 146 curl, 59 libevent, 21 fmt, 19
nlohmann/json, 10 spdlog), and 8 of them also name `_Pragma` or
`__pragma`. None loses a binding, because the exception fires on no pool
use (run 3's class hunt).

### Cases

- `TestDocSpansFoldedMacroUnmodelledFile` in
  `internal/extractor/docspans_directive_test.go` was red first on
  `129fb2de9` with 15 cases: the 7 K551 files, the 3 K552 files, `??=`, a
  splice inside the `_Pragma` and `push_macro`/`pop_macro` identifiers, a
  `//` comment ending in a backslash that swallows the attribute
  `#define`, a cpp digraph `#define`, and a `push_macro` before and a
  `pop_macro` after the use. That last one is round 2's control. Clang
  binds it, so it is a shortfall by the ruling, and the round 2 control
  keeps its `#include` without the pragmas.
- The K553 control: the attribute keyword is `#undef`'d, and a header that
  redefines the macro is read, both after the use. It still binds. Both
  mutants go red on it, the one that drops the "before the use" check of
  R-b and the one that drops it from R-a.
- Every earlier control is green: the I9 fixture shape, the foreman repro
  (`dropped` 0-0, `kept` 10-10), the strict include guard, `settle.c`,
  the C# modifier (K511), and the round 2 cases.
- Through `clangdoc.py` and `filter.py`: run 3's and run 4's critic case
  files and the new shapes bind no doc where the oracle reads 0 (the round
  2 reader bound 12). The rule adds no shortfall on those files.
- The K491 native-versus-reader probe reads 1 wrong binding, the disclosed
  same-line `ctl3` shape, as before. 12 wrong bindings are gone and none
  is new. The one new shortfall is the push and pop control above.

### Receipts

- Reader: `fathom-lang extract` built at
  `37518fb4f98eb33433a7a7c3c1e7070b82a07266` from a clean tree
  (`vcs.modified` false, `-race`). It is the round 3 fix alone on top of
  `129fb2de9`.
- `census.py select`: exit 0, every subject ok, and its output and all 26
  selection lists equal run 4's.
- Extract: run 4's script with only `run4` replaced by `run5`. 26
  documents, each exit 0 with empty stderr, about 240 s of wall time under
  `-race`. All 26 are byte-identical to run 4's.
- `census.py grade` through `runcensus.py`: exit 0, empty stderr, output
  byte-identical to run 4's, SHA-256
  `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
- Changed bindings against run 4: 0, inside or outside the native scope.
  The run 5 wrong list is empty. There is no row to adjudicate, and run 3's
  rulings, verdicts, tables and matrix counts stand for run 5.
- Door replay against `1783fceec`: 19 of 19 subjects, 247 comparisons,
  0 diffs. `TestLX6DocSpanFixtures` is exact on all eight dialects, and the
  focused `go test -race` is green.
- Nothing frozen moved. Runs 1 to 4 keep their data, and their files were
  not overwritten.

### Matrix (run 5)

The cells and counts are run 3's. The c and cpp reasons now cite run 5 and
state the guarantee as above. Their evidence adds
`TestDocSpansFoldedMacroUnmodelledFile`.

### Plan box (run 5)

LX-6 stays open, for the two reasons of "Plan box (run 3)".

## Run 6 (FIX 1 final round, F85-R5)

Run 5's cold critic found error-free C files that trip none of (a) to (e),
where the door bound a doc and Clang, through the frozen filter, reads 0:

- **K571**: a backslash-newline splice that closes or opens a comment or a
  string literal, so the `#undef` and `#define` below it are live code to
  Clang and dead text to the reader (`s2-close.c`, `s3-lc-swallow-open.c`,
  `s4-str-splice-open.c`, `m5-guard.c`).
- **K572**: `_Pragma("push_macro(...)")` and `pop_macro` built by `##`
  token pasting (`tp3-semi.c`, `tp4-body.c`).
- **K573**: a lone CR line break (`l1-cr.c`, `l3-cr-if.c`) and a UTF-8 BOM
  (`l2-bom.c`).
- **K574**: a test gap. No test made `_Pragma`, `__pragma`, `push_macro` or
  `pop_macro` the only trigger, so a mutant dropping any one survived.
- **K575**: the docs claimed more than the reader models. (d) said "text"
  where the owner said "tokens", and "outside comments and string
  literals" is false under K571 to K573.

Foreman ruling F85-R5 ends the spelling chase with this round. The owner
replaced the denylist with an allowlist. In c and cpp the folded-macro
attribute exception, with R-a, R-b and the source-order rule, may fire
only in a lexically plain file. In any other file every folded own-line
macro reads 0, a shortfall. `docLexicallyPlain` in
`internal/extractor/tsextract_docspans.go` is the one gate and holds the
one list. It reads the raw bytes, comments and string literals included. A
file is plain only if all of these hold:

1. no UTF-8 BOM;
2. every CR byte is immediately followed by LF (CRLF line ends are plain,
   a lone CR is not);
3. no line ends in a backslash, before LF, CRLF, a lone CR or the end of
   the file, blanks between the backslash and the line end included (Clang
   and GCC splice those too);
4. no `##`;
5. no `%:`;
6. no `??` (every trigraph);
7. none of `_Pragma`, `__pragma`, `push_macro`, `pop_macro`;
8. no NUL byte.

Round 3's (a) to (e) are implied by the list and are removed.

The guarantee, which replaces the earlier rounds' wording: **the exception
fires only in lexically plain files, as listed, and there binds only on
in-file `#define`/`#undef`/`#include`/`#pragma` evidence read in source
order. Header contents, forced includes and command-line macros are
invisible. Constructs outside this model may still bind wrongly; none
occurs in the frozen pool, where the exception fires on no use.**

Two shortfalls stay disclosed and are not chased. K554: a cpp own-line
macro `#define`d cleanly as `[[nodiscard]]` reads 0 where Clang binds.
Round 3's push and pop control (`push-before.c`, round 2's `before.c`):
Clang binds across a `push_macro` and `pop_macro` that leave the attribute
in place, and the door reads 0.

On the pool, 358 of the 2,236 c and cpp pool files are not plain (85
libuv, 151 curl, 63 libevent, 22 fmt, 24 nlohmann/json, 13 spdlog). By
clause, where a file may trip several: a line ending in a backslash 346,
`##` 55, `??` 26, `_Pragma` 8 and `__pragma` 6. No pool file holds a BOM, a
lone CR, `%:`, `push_macro`, `pop_macro` or a NUL byte. The backslash is
the only reason in 276 files, `##` in 2 and `??` in 10. None loses a
binding, because the exception fires on no pool use (run 3's class hunt).

### Cases

- `TestDocSpansFoldedMacroLexicallyPlain` in
  `internal/extractor/docspans_directive_test.go` was red first on
  `37518fb4f`, 22 of its 30 cases: the 9 K571 to K573 files and every
  clause case except the 4 round 3 already caught (`_Pragma`, `__pragma`,
  `push_macro`, `pop_macro`, each alone, which close K574). Each clause
  case breaks exactly one clause in a file that otherwise binds: a BOM, a
  lone CR, a trailing backslash (before LF, before CRLF, with a blank after
  it, in a comment, in a string, at the end of the file), `##` (c and
  cpp), `%:`, `??`, each of the four words alone, and a NUL. The 4
  controls (a plain file and a CRLF file, in c and cpp) bind on both
  readers.
- Mutation: 14 overlay mutants, each dropping or narrowing one clause (the
  backslash clause also without CR, without blanks and without the end of
  file), each turn at least one test red.
- Every earlier control is green: the I9 fixture shape, the foreman repro
  (`dropped` 0-0, `kept` 10-10), the strict include guard, `settle.c`,
  the C# modifier (K511) and K553. Round 3's `cont-ok.c` control, a
  continuation outside any directive, now reads 0 (Clang binds it) and is
  a clause case.
- Through `clangdoc.py` and `filter.py`: the critic case files of runs 3
  to 5 (`cases`, `k55`, `k56`, `k57`) bind no doc where the oracle reads
  0. The new shortfalls there are `cont-ok.c` and the 10 K57 controls,
  each a file that is not plain where Clang binds.
- The K491 native-versus-reader probe reads 1 wrong binding, the disclosed
  same-line `ctl3` shape, as before. 9 wrong bindings are gone (the K571
  to K573 files) and none is new.

### Receipts

- Reader: `fathom-lang extract` built at
  `28f71337d1bee4042fb06071a2f9141d1d6e71ad` from a clean tree
  (`vcs.modified` false, `-race`). It is the final-round fix alone on top
  of `37518fb4f`.
- `census.py select`: exit 0, every subject ok, and its output and all 26
  selection lists equal run 5's.
- Extract: run 5's script with only `run5` replaced by `run6`. 26
  documents, each exit 0 with empty stderr, about 250 s of wall time under
  `-race`. All 26 are byte-identical to run 5's.
- `census.py grade` through `runcensus.py`: exit 0, empty stderr, output
  byte-identical to run 5's, SHA-256
  `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
- Changed bindings against run 5: 0, inside or outside the native scope.
  The run 6 wrong list is empty. There is no row to adjudicate, and run 3's
  rulings, verdicts, tables and matrix counts stand for run 6.
- Door replay against `1783fceec`: 19 of 19 subjects, 247 comparisons,
  0 diffs. `TestLX6DocSpanFixtures` is exact on all eight dialects, the
  focused `go test -race` is green, and `go vet` and `gofmt` are clean.
- Nothing frozen moved. Runs 1 to 5 keep their data, and their files were
  not overwritten.

### Matrix (run 6)

The cells and counts are run 3's. The c and cpp reasons now cite run 6 and
state the guarantee above. Their evidence adds
`TestDocSpansFoldedMacroLexicallyPlain`.

### Plan box (run 6)

LX-6 stays open, for the two reasons of "Plan box (run 3)".

## Run 7 (K581)

The final critic found own-line macros the reader did not recognize as
macro lines (K581). `identLen` read ASCII identifiers only, so a name
holding `$`, a byte of 0x80 or above, or a universal character name failed
`macroLine`, and the doc bound where Clang, through the frozen filter,
reads 0. The critic's cases: `a05` (`APIé`), `a06` (`API$`) and `a07`
(`K5_APIé` defined as an attribute, then `#undef K5_API\u00e9` and an empty
`#define`) in plain files; `a23` and `a24`, the same names in files that
are not plain, which broke run 6's "every folded own-line macro reads 0";
and `a25`, `API$` in cpp. No pool file holds such a name.

The owner fixed it in the withholding direction only. `macroLine` reads
its name with `macroIdentLen`, which accepts identifier characters as Clang
does: ASCII letters, digits (not first) and `_`, plus `$`, any byte of 0x80
or above, and `\u` or `\U` followed by hex digits. `\u{...}` and
`\N{...}`, which Clang also reads in identifiers, are included, because
`API\u{e9}` bound wrongly the same way (`x4`). `identLen` keeps its other
callers unchanged (`typeLineBefore`, `expansionIdents`, `attributesOnly`,
`includeGuard`, and the directive keyword and `#define`/`#undef` names in
`macroEvents`). Widened, the `#define` names would be keyed by spelling, so
a07's UTF-8 `#define` and UCN `#undef` of one name would no longer meet and
an extended name could gain attribute evidence. Left ASCII, no `#define`
name matches a name with an extended character, so every newly recognized
macro line reads 0. Run 6's guarantee stands unchanged, and its sentence
"in any other file every folded own-line macro reads 0" now holds as
implemented for every identifier Clang reads.

### Cases

- `TestDocSpansFoldedMacroExtendedIdentifier` in
  `internal/extractor/docspans_directive_test.go` was red first on
  `28f71337d`, 10 of its 13 cases: `a05`, `a06`, `a07`, `a23`, `a24`,
  `a25`, `x4` (`\u{e9}`), `x6` (`\u00e9`), `x7` (a leading UCN) and `x8`
  (a leading `$`). Its 3 controls bind on both readers: a typedef name
  with `é` and one with `$` alone on the line above the name, and a plain
  file that holds such characters elsewhere.
- Mutation: 5 overlay mutants (revert the widening; drop `$`, the high
  bytes, the `\u`/`\U` hex form, the delimited forms) each turn the test
  red.
- Every earlier control is green, the I9 fixture shape, the foreman repro
  (`dropped` 0-0, `kept` 10-10), the CRLF plain controls and the C#
  modifier (K511) among them.
- Through `clangdoc.py` and `filter.py`, the critic case files `k55` to
  `k58` and the round 5 shapes bind no doc where the oracle reads 0. Run
  3's own `cases` corpus and the K491 probe harness were lost to a scratch
  cleanup before this round. The native-versus-reader comparison was rerun
  through the same oracle on the surviving c and cpp corpora (240 rows):
  10 wrong bindings are gone and none is new.

### Receipts

- Reader: `fathom-lang extract` built at
  `4c959cf016c902396f1d1af5f6642304c5e3e1de` from a clean tree
  (`vcs.modified` false, `-race`). It is the round 5 fix alone on top of
  `28f71337d`.
- `census.py select`, extract and `census.py grade` (through
  `runcensus.py`) ran as in run 6, with `run6` replaced by `run7`: every
  step exit 0 with empty stderr, about 244 s of extract wall time under
  `-race`. All 26 selection lists and reader documents and the grade output
  are byte-identical to run 6's, SHA-256
  `c90dba0e66cb0756339c9617dbed59c49d97d1efbd8c282864290bf8c3d010df`.
- Changed bindings against run 6: 0. The run 7 wrong list is empty, so run
  3's rulings, verdicts, tables and matrix counts stand for run 7.
- Door replay against `1783fceec`: 19 of 19 subjects, 247 comparisons,
  0 diffs. `TestLX6DocSpanFixtures` is exact on all eight dialects, the
  focused `go test -race` is green, and `go vet` and `gofmt` are clean.
- Nothing frozen moved. Runs 1 to 6 keep their data, and their files were
  not overwritten.

### Matrix and plan box (run 7)

The cells and counts are run 3's. The c and cpp reasons now cite run 7.
Their evidence adds `TestDocSpansFoldedMacroExtendedIdentifier`. LX-6
stays open, for the two reasons of "Plan box (run 3)".

# Phase 2 reproduction

This block replaces run 1's. That block ran `census.py` under `python3 -I`,
which drops the script directory from `sys.path`, so `import filter` failed
(K501). The preregistration's plain `python3 $OR/census.py` runs as
written. The workspace directory is the one all seven runs used.

    OR=calibration/oracles/lx-docspan
    A=workspace/lx6p2e/w2        # gitignored: population payloads, roots.json, pool lists, run 1
    B=$A/run7                    # run 7; B=$A/run6 for run 6, B=$A/run5 for run 5, B=$A/run4 for run 4, B=$A/run3 for run 3, B=$A/run2 for run 2, B=$A for run 1
    mkdir -p $A/pool $B/bin $B/reader
    python3 $OR/census.py select $OR/pools.json $A/roots.json $A/pool
    go build -o $B/bin/fathom-lang ./cmd/fathom-lang     # run 7 at 4c959cf01 (built -race), run 6 at 28f71337d (built -race), run 5 at 37518fb4f (built -race), run 4 at 129fb2de9, run 3 at c9ac5ba08, run 2 at db06d911f, run 1 at 2f14645cc
    # one document per subject: its checkout and its selected paths
    mapfile -t paths < $A/pool/<owner>__<repo>.files
    $B/bin/fathom-lang extract -root <checkout> "${paths[@]}" > $B/reader/<owner>__<repo>.extract.json
    python3 $OR/census.py grade $OR/pools.json $OR/population/digests.json $A/population $B/reader $A/roots.json
    go test -race ./pkg/lang -run 'TestLX6'
    go test -race ./internal/extractor -run 'TestDocSpansPreprocessorBreak|TestDocSpansFoldedMacroSourceOrder|TestDocSpansFoldedMacroResets|TestDocSpansFoldedMacroUnmodelledFile|TestDocSpansFoldedMacroLexicallyPlain|TestDocSpansFoldedMacroExtendedIdentifier'
    go test -race ./pkg/lang/view ./cmd/fathom-lang -run 'Window|Outline'
    go test -run '^$' -bench 'DocSpanDoor' -count 5 ./internal/extractor
    go run ./internal/langcapgen/check check

## TypeScript follow-up after LP2-143 (2027-01-01)

The four fp-ts files that lost declarations in run 1 now read through their
last declaration. This follow-up isolates the effect of the call-signature
separator on the current reader. The run 7 verdict and matrix stand.
A formal Q3 regrade still needs independent adjudication and the integrated
candidate still needs strict verification.

The two builds used Go 1.27.3 and clean source at
`c78d5a1c700564c3071768547831b4d78de80d6e`. For the control alone, a Go
build overlay made `tsSeparateCallSignatures` return nil immediately. This
does not reconstruct the historical reader. The original run 7 revision
was unavailable in the checkout.

The TypeScript slice of the Phase 2 procedure above used all four pinned
repositories. `census.py` selected the paths and ran `tsdoc.cjs` with the
pinned TypeScript 6.0.3 compiler. The Node v26.12.0 executable on darwin/arm64
had SHA-256 `12ccc7c7d8b9b33ac0740fc7c2590d2aba14ccfa0a40f3d3f7a6c4c60c87f07c`,
different from the preregistration. The native population matched the frozen
digest `3de5bba66aad5d76aa5e4d89368c43aa9c9c282182553a2c071f0f282b5bde4f`
and aggregates exactly before either build was graded. Both read all 1,224
files without an incomplete flag. Counts below use the unchanged filter,
before the run 1 label correction.

| Build | Bound / positive | Shortfalls | Wrong | Inconclusive | fp-ts bound / positive |
|---|---:|---:|---:|---:|---:|
| Separator disabled | 4,661 / 4,716 | 55 | 0 | 0 | 3,981 / 4,031 |
| Current | 4,711 / 4,716 | 5 | 0 | 0 | 4,031 / 4,031 |

Symbol arrays differed in 39 files. The 50 recovered positives break down
as 20 in `Traversable.ts`, 5 in `TraversableWithIndex.ts`, 23 in
`Witherable.ts` and 2 in `function.ts`. Across those four files each of
174 native declarations joined exactly one distinct symbol by line, kind
and name under `join.admits`. All 174 filtered intervals agreed, including
the 71 with no doc. The 16 stray method symbols in the control disappeared.
Across the whole pool, 1,199 native declarations with no expected doc
still had no matching symbol. The binding count cannot establish general
declaration coverage.

The five unmatched positives are RxJS `Scheduler.ts:40` (a field with
a static namesake), `bufferTime.ts:96` (the run 1 label correction above)
and Headless UI `combobox.tsx:266`, `floating.tsx:52,65` (properties of
nested object types). The frozen labels and the native join were untouched.

`TestLX6DocSpansAfterGenericCalls` exercises the public reader on both
`.ts` and `.tsx`. With the same overlay it still reports a complete read
but ends the interface on line 2 and drops the following function and
constant. With the normal reader the interface ends on line 8 and both
later declarations retain their exact doc intervals. The nine LX-6
fixtures had zero shortfalls and zero wrong bindings under race. The
window properties and the skeleton and window CLI goldens passed. The
separate optional outline corpus was absent. The capability parity check
reported 50 unmeasured pairs.

### Static and instance fields (2027-01-01)

The member pass used the same slot for a class field and an instance
field. It now uses the grammar's static modifier on fields and methods to
distinguish the two. Qualified names stay unchanged. The existing symbol
addresses distinguish the two declarations.

The same procedure compared the clean reader at `c78d5a1c7` with the
reader built from `dd02d1491` plus the extractor changes in this commit.
JavaScript used all three pinned subjects. Its native population matched
SHA-256 `cbfbf0b8bcdc91dcf5ebb928b728ba7627c41f6c0286d800940731bbecf45d9c`.
Both builds used the same frozen inputs and uncorrected labels.

| Dialect | Files read | Before | After | Wrong | Incomplete files |
|---|---:|---:|---:|---:|---:|
| TypeScript | 1,224 | 4,711 / 4,716 | 4,712 / 4,716 | 0 | 0 |
| JavaScript | 1,508 | 12,201 / 12,258 | 12,201 / 12,258 | 0 | 0 |

Only one file result changed. RxJS `src/internal/Scheduler.ts` gained the
instance field `Scheduler.now` at line 40, with the compiler's doc interval
32–39. All 20,517 prior TypeScript symbols and all 23,376 JavaScript
symbols were unchanged, including call lists. Four raw TypeScript
shortfalls remain, including the historical label correction. Both raw
verdicts are PARTIAL.

`TestLX6DocSpansStaticAndInstance` and `TestMemberStaticAndInstance`
failed before the change in JS, TS and TSX. They now verify both source
orders, names, distinct addresses, doc spans, initializer calls and method
collisions. `TestMemberStaticAndInstanceScope` covers overloads and
constructor parameter properties. The JS, TS and Python dialect goldens,
the legacy scope and symbol tests, LX-6 fixtures and the reachability
fixture passed under race. The capability parity check still records 50
unmeasured pairs. This diagnostic leaves the formal matrix unchanged.
