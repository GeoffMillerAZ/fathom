# LX-6 doc spans, Phase 2 bundle 2: truth preregistration

Frozen before the reader runs on any pool file (F52-R4). This file, the
fixtures and labels under `pkg/lang/testdata/lx6/<dialect>/`, and the oracle
programs and the frozen population's digests under
`calibration/oracles/lx-docspan/` are committed together, in one commit that holds no reader or engine code. The
reading that follows (`lx-6-docspan-window.md`) uses them unchanged. A
change to the filter, a native program, a pin, the population or a bar after
any reader run on a pool needs a new preregistration commit, and the reading
names both.

The eight dialects are c, cpp, java, csharp, javascript, typescript, rust and
python. Go is Phase 1 and is not re-read here.

## Amendment 1 (foreman fix 1, before any reader run)

The reader has still run on fixtures only. This amendment replaces the first
version of this file and of the oracle programs in the same commit.

- **F1** R5 read an indented comment as having code before it, so an
  indented own-line comment inside a prefix did not count and the block above
  the lead bound. Indentation (spaces, tabs) is no longer code. The census
  changes in cpp only: would-bind 5039 to 5024 (clean files 3905 to 3890),
  `comment-inside-prefix` 3 to 20. No committed fixture label changed. The
  fixtures gain indented R5 controls (cpp with spaces and with a tab; java,
  csharp, typescript members under a doc-bound annotation). The cpp draw is
  redrawn with the same seed.
- **F2** `census.py native` now fails on a child's nonzero exit, a write
  failure, or a partial, missing, duplicate or unselected record. It keeps
  no output for that subject. `report` and `freeze` refuse unless the
  selection list carries the pinned digest and the native output holds
  exactly one record per selected path. The native step was re-run for all
  eight dialects under these checks. Every subject passed, and every output
  is byte-identical to the first run.
- **F3** The grading denominator is now a frozen population taken from the
  native truth alone. It is committed with digests (see "Frozen in-scope
  population"). A missing reader file or symbol is a shortfall against it,
  and a typed skip is inconclusive coverage. Neither can remove a positive.
  Native kinds outside the symbol scope are listed separately.
- **Q1** Both verdicts are published under the preregistered bars, the
  all-file verdict and the clean-file verdict. The clean-file verdict is a
  supplementary control and does not replace the all-file verdict (Bars).
- **Q2, Q3** The L9 adjudication and the seeded hand-checks stay with the
  reading. The draws below are refreshed for F1.
- **Q4** The pinned JavaParser and Roslyn are the syntax oracle for the
  stated scope, with their versions and limits given in "Truth sources and
  tools".

A cold critic then reviewed the amendment, still before any reader run.
Its fixes change grading code and tests only. The filter, the census, the
population and the draws are unchanged.

- `census.py grade` reads each dialect's subjects only. Before, it refused
  every pool of more than one dialect.
- A `.h` file the reader routes to another dialect joins with that
  dialect's kinds and is disclosed (step 3 below).
- **I14** records how R5 treats a template parameter list.
- Every positive is now accounted for before a verdict. An ambiguous
  positive left without its label is a shortfall.
- A native record without a `decls` list, or a reader document that does
  not parse, refuses with a message instead of a traceback.

## Amendment 3 (foreman fix 3, before any reader run)

The reader has still run on fixtures only, and has no pool-run clearance on
this revision. This amendment changes the route rule and nothing else.

- **F1 (route correction)** A record whose declared dialect is a route the
  Q5 exception does not admit is rejected. Before, the grader disclosed it as
  misrouted and then joined it with the pool dialect's kinds, so a `.c`
  record declared JavaScript whose symbols carried exact c kinds and spans
  was credited in full (the foreman's control: 210/210, PROVEN). Now the file
  is not joined: every positive in it is a named `misrouted` shortfall with
  `misrouted-<dialect>`, W is unchanged, and a symbol in it is never
  adjudicated. The admitted c/cpp `.h` routes and the objective-c control are
  unchanged. Test: `test_misroute_never_credits_with_the_pool_kinds` (a
  non-header c record with exact c-kind spans declared javascript: 0 bound,
  14 shortfalls, not PROVEN; the same record declared c binds 14), red before
  the change; the routes-outside-the-exception test now expects the
  `misrouted` cause.
- **F1 (no route)** A read result that names no dialect (empty or absent,
  with no skip and no error) names no route, and the grader used to read it
  as the pool dialect and credit it in full. The reader leaves the dialect
  empty only when nothing answered, so such a record breaks the reader
  contract and is refused (Malformed) before anything is graded. A skipped
  or errored record may still leave it empty. Test:
  `test_read_result_without_a_dialect_is_refused`, red before the change.
  The synthetic reader records now name the dialect their suffix reads as.

## Amendment 2 (foreman fix 2, before any reader run)

The reader has still run on fixtures only, and has no pool-run clearance on
this revision. This amendment replaces Amendment 1's grading code, tests and
population layout in the same commit. The filter, the native programs, the
pins, the census, the bars, W and the draws are unchanged.

- **F1** The grader checked each positive alone against the same candidate
  symbols, so one reader symbol could bind two native declarations that
  share line, name, kind and label and differ in column. The foreman's
  synthetic pool read 211/211 PROVEN with one symbol missing. Each reader
  symbol now credits at most one positive. In a component, positives are
  paired with symbols carrying their label by a maximum matching, and only
  paired positives are bound. An ambiguous positive left without its own
  symbol is a shortfall (`ambiguous-unbound`) unless a wrong binding
  explains it. W is unchanged. The ambiguity census keeps every ambiguous
  component with its rows, its symbols and the pairs, plus counts of
  ambiguous positives and of those bound, for the adjudication. Tests: the
  foreman's control (W 211, bound 210, one shortfall, PARTIAL), equal labels
  with two distinct occurrences (both bound), a pairing that must reassign a
  shared symbol, and the different-label test kept.
- **F2** The payloads `population/<dialect>.jsonl.gz` held every selected
  path and every declaration name and location of the pools. They leave the
  tree and stay in ignored scratch (`workspace/lx6p2/population/`).
  The committed `population/digests.json` keeps, per dialect, the SHA-256 of
  the uncompressed payload and its aggregates: files, in-scope decls, W, W on
  clean files, the subjects with their pins, the tools, and the native kinds
  outside scope. `census.py freeze` writes payloads only when every
  regenerated entry equals the committed one, and otherwise refuses and
  writes nothing. `--new` writes a digests file and never overwrites one.
  `census.py grade` refuses a payload that is missing, unreadable, or not
  the committed bytes and aggregates. A tracked synthetic fixture
  (`testdata/population/`) is the test pool frozen, and the tests run the
  contract on it. The payloads were regenerated from the pool native output
  under the new code. Every gzip file is byte-identical to Amendment 1's,
  so all eight population digests carry unchanged.
- **F3** A reader record's comparison fields are checked before anything
  is graded. `line` is an int of at least 1. `doc_line` and `doc_end_line`
  are both absent (the result contract prints them with `omitempty`, so
  absence is 0) or both ints, either 0, 0 or 1 <= first <= last. An int is
  never a float or a bool. `key`, `name` and `kind` are strings, `result`
  is a record unless `error` is set, and `dialect`, `skipped` and
  `incomplete` have their types. Population rows are checked the same way.
  A malformed record refuses the grade. The foreman's control, with every
  line and doc line an integer-valued float, read 210/210 PROVEN before and
  now refuses.
- **Q5 (ruling)** The routed-kind join is limited to a c or cpp pool's
  `.h` header that the reader reads as c, cpp or objective-c. Such a header
  joins with the routed dialect's kinds when the pairing is sound. W stays
  native, and routed positives, bound positives and shortfalls are reported
  per route. Objective-c has no admitted pairing, so its positives are
  `missing-symbol` shortfalls. Any other route (a `.c` or `.hpp` file, another
  dialect, another pool) is rejected (Amendment 3): the file is disclosed as
  misrouted and every positive in it is a `misrouted` shortfall carrying
  `misrouted-<dialect>`.
- **Q6 (ruling)** The template parameter list stays in the R5 prefix as I14
  writes it. The exemptions for a nested `(...)` and `{...}` stay, I14's
  zero label stays, and so does the refreshed seeded draw.

A cold critic then reviewed this amendment, still before any reader run.
Its fixes change the grading code, the census report, the tests and this
file. The filter, the native programs, the pins, the census counts, the
population and its digests, W and the draws are unchanged.

- **K411** This file listed both hand-check draws row by row (subject,
  path, line, name) and named pool declarations and files in the census
  narrative and in I14, which F2 keeps local. Each draw is now published as
  its rng key, its size and the SHA-256 of its rows in canonical JSON,
  which `census.py report` prints (`draw_digests`). The rows are unchanged:
  the report reproduces them from the seed, and they equal the earlier
  tables row for row. The census narrative and I14 give counts by shape and
  subject.
- **K412** One native label could clear two reader spans. Two declarations
  sharing line, name and kind, one labelled L and one 0, with both reader
  symbols at L, read PROVEN, because a span was wrong only when it was no
  label of any row it joins. Each label now clears at most one span: every
  row, a 0 label too, is matched to a symbol carrying its label or 0, and
  the matching is then extended over every join. A row that only a symbol
  carrying another row's non-zero label can take makes that symbol a wrong
  binding (FAIL), which explains that row's positive. A duplicate symbol
  carrying its own row's label is not wrong. The outcome does not depend
  on symbol order. An ambiguous positive left without its label stays a
  shortfall when no other symbol is there for it (R8). When a second
  symbol carries the other row's label, it is now a wrong binding.
- **K413** `census.py grade` refuses a payload whose subjects (name,
  commit, selection digest) are not `pools.json`'s for its dialect.
- **K414** A population row's raw span must be a doc span too, and its
  column at least 1. Every frozen payload already meets both.

## Binding rule (F15-R4)

| Dialect | Doc form that binds | Lead start includes |
|---|---|---|
| c | any own-line comment run | `static`, `extern`, `__attribute__((...))` |
| cpp | any own-line comment run | `template<...>`, `[[attr]]`, `static` |
| java | `/** */` (not `/**/`) | annotations, modifiers |
| csharp | `///` (not `////`), `/** */` (not `/***`, not `/**/`) | `[Attr]` lists, modifiers |
| javascript | `/** */` JSDoc (not `/**/`) | `export`, `default`, decorators, the `const`/`let`/`var` keyword |
| typescript | `/** */` JSDoc (not `/**/`) | `export`, `default`, decorators, the `const`/`let`/`var` keyword |
| rust | outer `///` (not `////`), `/** */` (not `/***`, not `/**/`) | `#[...]` attributes, `#[doc = ...]` |
| python | the docstring | (not used) |

The clauses, as `filter.py` implements them:

- **R1** A doc block is a run of own-line comments. An own-line comment has no
  code before it on its first line. A comment before it on that line is not
  code. A blank line inside the run ends it.
- **R2** The run's last line is the line directly above the declaration's lead
  line. The lead is the earliest start of the declaration and its wrappers
  (the table above), as the native tool reports it. A blank line between the
  run and the lead breaks binding.
- **R3** Doc forms are per the table. A comment of another form ends the run.
  When that comment is the one directly above the lead, nothing binds. Rust
  inner docs (`//!`, `/*! */`) bind nothing (F52-R5).
- **R4** A trailing same-line comment never binds. A comment with code before
  it on its first line ends the run. When it is directly above the lead,
  nothing binds. A comment on the lead line before the lead start
  (`/** c */ int f();`) makes the declaration read 0.
- **R5** A doc-form comment inside the declaration prefix makes the
  declaration read 0. The prefix runs after the lead line, up to the name.
  The comment must be own-line: no code before it on its line. Indentation
  (spaces, tabs) is not code (F1).
  The native tool may also report the comment as `prefix_doc_line` (rustc,
  Roslyn). Examples are a `///` between Rust attributes, a Javadoc under an
  annotation, and a comment between `template<>` and a C++ function. The
  rule gives no partial range.
- **R6** One block binds one declaration. When several declarations share one
  block, the first by start binds it and the others read 0. Start is ordered
  by lead line, lead column, name line, then name column.
- **python** The docstring is the string constant that CPython's `ast` reads
  as the first statement of a module, class or def body. Its lines are the
  span, so `doc_line >= line`.

Interpretations the rule text leaves open, fixed now for the cold critic
(F52-R4):

- **I1** Two adjacent doc-form blocks form one run (D1 says "run"). The
  TypeScript compiler and JavaParser take the last block only. The difference
  is shape `rule-run-extends-above-native`.
- **I2** R5 counts only doc-form comments. A plain `// note` inside a
  decorator's argument object does not stop binding. In c and cpp every
  comment is a doc form.
- **I3** A one-line `def f(): """d"""` binds its docstring, as `ast` does.
  Design A case 9 ("a body that is not a block") does not arise in CPython's
  `ast`.
- **I4** Module symbols the engine mints read 0. These are `<module>` in
  javascript, typescript and cpp (design A case 7).
- **I5** A shared declaration binds its first declarator only (R6):
  `/** d */ int a, b;` in Java, C# fields and C++ `int x, y;`. The native
  tools copy the comment to every declarator.
- **I6** For java, javascript and typescript `/***` is a doc form: it starts
  with `/**`, as javac, JavaParser and `isJSDocLikeText` agree. For csharp and
  rust it is not: Roslyn and rustc agree.
- **I7** C and C++ macros bind like any declaration, by the run above the
  `#define`. Clang's AST has no macro definitions, so macros are
  hand-labelled on the fixtures and are outside the native scope on the pools
  (see "Limits").
- **I8** The Phase 1 reading's rule table lists `//!` among the Rust doc
  forms. F52-R5 rules otherwise: inner docs bind nothing. The bundle-2
  reading corrects that row.

- **I9** In c and cpp, an export macro alone on the line above a declaration
  (`EVENT2_EXPORT_SYMBOL`, `CURL_EXTERN`, `UV_EXTERN`) is an `export`
  wrapper, so it is inside the lead (F15-R4). Clang sees it as part of the
  declaration only when it expands to an attribute (`__attribute__((visibility("default")))`), so the census
  parses each subject with flags that make its export macro expand so:
  libevent `-Devent_shared_EXPORTS`, curl `-DCURL_HIDDEN_SYMBOLS` (with
  `-DBUILDING_LIBCURL`), libuv none (`UV_EXTERN` already does under GNU C).
  The flags fix the expansion, so the label does not vary with how the
  subject is built. An own-line macro that still expands to nothing under
  these flags is code to Clang: raw binds across it, the filter reads it as
  code, and the shape is `code-between` (L9).
  The fixture defines its own export macro as an attribute.
- **I10** A C++ template's instantiations are not declarations. Only the
  pattern is reported.
- **I11** `typedef struct bar {...} bar_t;` gives the block to the typedef,
  not to `struct bar`. Both start on the same line, the typedef first (R6:
  first by start). So `bar` reads 0. The same holds for an anonymous body
  (`typedef struct {...} t;`), where only the typedef is a symbol.
- **I12** R5 scans the prefix outside any `(...)` or `{...}`. A typedef'd
  struct or enum body (its name follows it), a decorator's or annotation's
  argument list and an argument object are not the prefix, so a comment
  inside them never makes the declaration read 0. Any other doc-form
  comment between the lead line and the name still does.
- **I13** An elaborated tag (`struct X *p;` in a field, return or typedef
  type) is not a declaration. Clang makes a declaration for it, so
  `clangdoc.py` drops a tag declaration that has no definition and whose
  range lies inside another declaration. A stand-alone `struct X;` stays.
  The census counts the drops (`elaborated_tag_skipped`).
- **I14** A C++ template parameter list (`template <...>`) is part of the
  prefix. It lies between the lead line and the name, and I12 exempts only
  `(...)` and `{...}`, so a comment inside it makes the declaration read 0
  (R5). A comment inside a parenthesised default argument in the list still
  does not count. On the pools this affects two declarations in
  fmtlib/fmt. In both, the comments inside the list constrain template
  parameters, and Clang binds them as the doc, so the declaration has two
  candidate blocks. One of them also has a run directly above its lead. The cold critic reads both at the
  adjudication.

## Bars (F52-R3, F52-R6, fixed now)

Per dialect, over its pool. Would-bind (W) is the frozen population's count
of in-scope native declarations whose label is non-zero (F3). The reader's
output never changes W.

- **Wrong binding**: a reader symbol whose span is non-zero and differs from
  its label. One wrong binding fails the dialect, whatever its share.
- **Shortfall**: a label the reader does not give, and no wrong binding
  explains. That is a joined symbol the reader leaves at 0, an expected
  symbol the reader output lacks (`missing-symbol`), a positive in an
  ambiguous join that no symbol of its own carries its label to, because
  its candidates carry other labels or credit other positives
  (`ambiguous-unbound`), or the positives of a selected file with no reader
  record (`missing-file`) or a reader error (`read-error`). A shortfall is a
  miss, never a wrong binding.
- **Inconclusive**: the positives of a file the reader skips with a typed
  reason (`Result.Skipped`: binary, oversize, generated, ambiguous,
  unclassified, not-linked, busy). They stay in W, they are not bound, and
  they are counted by reason apart from shortfalls.
- **PROVEN**: zero wrong bindings, zero shortfalls and zero inconclusive.
- **PARTIAL**: zero wrong bindings and at least one shortfall or
  inconclusive positive. The reading prints the share as bound over W, with
  both counts. It names and counts every shortfall shape and every
  inconclusive reason. The share has no floor.
- **FAIL**: one or more wrong bindings.
- **UNMEASURED**: W under 200, or fewer than 3 subjects with a positive. The
  census fixes both now. Also UNMEASURED: W less the inconclusive positives
  under 200, or held by fewer than 3 subjects.

For c and cpp the reading also gives every count, the share and the
verdict for the files Clang parsed without error. A wrong binding in an
error file is a wrong binding. Both verdicts are published (Q1). The
all-file verdict is the dialect's verdict. The clean-file verdict is a
supplementary control beside it and never replaces it: a clean PROVEN
does not lift an all-file PARTIAL. A dialect reads PROVEN only when the
clean files read PROVEN as well, and the reading says when a result rests
on error files alone. The clean subset meets the same pool bar in the frozen
population (200 would-bind, 3 subjects with a would-bind symbol: c 400,
cpp 3890). If inconclusive coverage takes it under the bar, the reading
says the clean subset is unmeasured.

On the fixtures every label must match exactly. That means zero wrong
bindings and zero shortfalls.

## Truth sources and tools

| Dialect | Native tool | Version | SHA-256 | How it reports positions |
|---|---|---|---|---|
| c, cpp | Clang JSON AST, `-fparse-all-comments` (`clangdoc.py`) | 21.0.0 (clang-2100.3.34.2) | `1590ac950a3d627817d09ade5cb60b2115f17a72182a3141e010b4bcc482a0c9` (clang executable) | FullComment text range per declaration; decl, template and attribute begins |
| java | JavaParser (`JavaDocDump.java`) on Temurin 21.0.12.1+1 | javaparser-core 3.28.2 | jar `b5499a3b1c40b16c0671fabe478c9aafeab38160c6fde74a6c13f42d86716ecd` (the pin in `calibration/oracles/javaparser/README.md`); java `9be1d0a740ff6502df1a762145e62860f5de4b7e17658d9cb9498da3acf9d16c` | attributed JavadocComment range; declaration begin |
| csharp | Roslyn syntax (`roslyn/DocDump.cs`) on .NET SDK 10.0.401 | Microsoft.CodeAnalysis.CSharp 5.9.0 | nupkg `7602c3dbaa122268f3b26c6cc0dd02eb9224dea9442ed27af5c3fe56d643993f` | documentation trivia of the first token; node span start; doc trivia inside the prefix |
| javascript, typescript | TypeScript compiler (`tsdoc.cjs`) on node v26.12.0 | typescript 6.0.3 | `lib/typescript.js` `569177652966bd528c319171c7dd22860dbf72bde116cbc4f644f1d02bb12e39` (the pin in `calibration/oracles/deps-tsjs/pins.json`); node `4d9aea129d56f18e6b3b48792aa5ba13f17dfc8c84d3a37841d14f54d59e1d1a` | last `jsDoc` entry of the host; host `getStart` |
| rust | rustc pre-expansion AST, `-Zunpretty=ast-tree` (`rustast.py`) | rustc 1.98.1 (48a229cea 2026-09-01) | `766eda9d8f53afd6fc7f27b3cd2e444dd22afacb5afa710a5625fc8e45b8c941` | DocComment attributes (Outer) with spans; item span; attribute spans |
| python | CPython `ast` (`pyast.py`) | 3.13.17 | `b73265418f62106dd4fef6e2f8385ee4856c4d9d52e2489ff1c9fc94beb819d3` | docstring Constant `lineno`..`end_lineno` |

- **Q4: JavaParser and Roslyn are the syntax oracle for the stated scope.**
  Both are parsers, not compilers: neither resolves types, imports or
  symbols. They supply what this truth needs, and only that: each
  declaration's kind, name, name position and lead position, and the native
  tool's own comment attribution (raw, used only for the shape tables).
  The label is the filter's, from those positions and the source bytes.
  JavaParser is javaparser-core 3.28.2 on Temurin 21.0.12.1+1, at language
  level `BLEEDING_EDGE`. It reports enum constants as `enumConstant`, which
  is outside the symbol scope (see "Frozen in-scope population"), and it
  attributes a trailing `//` comment where a Javadoc sits above (L3).
  Roslyn is Microsoft.CodeAnalysis.CSharp 5.9.0 on .NET SDK 10.0.401, syntax
  trees only, `LanguageVersion.Preview`, `DocumentationMode.Parse`. Each
  file is parsed twice for `#if` branches (L5). Neither tool sees code that
  a build generates.
- Clang's results depend on the SDK it parses system headers from. The
  census ran with the default sysroot of the Command Line Tools, no
  `SDKROOT`: macOS SDK 27.0 (build 26A425). `SDKSettings.json` SHA-256
  `7b93ad7e534cc4b31c6a4e39d19b5e0288acf2168c2649479a796d1cb51939fb`.
  The tree digest of `usr/include` is SHA-256 over the lines
  `<file sha256> <path>` for every regular file under it, sorted by path
  (3107 files): `c408ad31529a1ce2cd7f720203009da852680bff68be439ed81fe8f45455110b`.
- Every dialect has a native tool that reports positions, so no dialect's
  truth is hand-labelled as a whole. The javaparser jar is the only new
  download, and it matches the sha256 already pinned in the repository. The
  other tools are lane copies already in use by LX-10 and DEP-M1, plus the
  system clang.
- On a stable compiler, `-Zunpretty=ast-tree` needs `RUSTC_BOOTSTRAP=1`.
  `rustast.py` sets it for the child process only. rustc's Debug output
  prints no ident span, so a Rust `line` is the item's own span start (the
  visibility or keyword). That is the name line in every fixture shape.
- Roslyn parses each file twice: with no preprocessor symbol, and with every
  symbol its `#if`/`#elif` directives name. The two parses are unioned by
  (kind, name, line), so members under either branch are seen.
- Clang parses each file alone as the main file, with the subject's include
  flags (`pools.json`). It reports only declarations whose name the main
  file writes. A declaration a macro expansion writes is counted in
  `macro_expanded_skipped` and not reported.
- The native outputs have one schema:
  `{tool, version, path, error, decls: [{kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text?, prefix_doc_line?}]}`.
  `doc_line` and `doc_end_line` are the native tool's own binding (raw).

## The filter and its tests

`calibration/oracles/lx-docspan/filter.py` implements R1 to R6 and the
python rule. It reads only native output and source bytes, imports nothing
from `pkg/lang` or any reader code, and shares no code with the reader. It
adds `rule_doc_line`, `rule_doc_end_line` and `shape` to every declaration.

The tests are in `test_filter.py`: 31 cases, one or more per clause. They
cover R1 (runs, a comment after a comment, a blank line inside, mixed
forms, a block then a line comment on one line, a `/*` inside a line
comment above a block), R2 (gap, lead above name, directive, code, top of
file), R3 (23 form cases over all dialects, non-doc directly above, non-doc
ending a run, Rust inner doc), R4 (trailing comment above in two forms,
multi-line trailing block, comment on lead line, native trailing comment),
R5 (doc inside the prefix by bytes and by `prefix_doc_line`; the same
comment unindented, indented with spaces, with a tab and with both, in cpp
and java (F1); a comment inside a template parameter list, which counts,
and inside a default argument's `(...)` in that list, which does not (I14);
an indented comment after code on its line still does not count; a plain comment inside a decorator argument does not count; a comment
in a typedef'd body or a decorator's argument object does not count; a
comment between the body and the name does) and R6 (shared declaration; two definitions on one
line). They also cover python, the block-opener lexer, the stop reasons and
every difference shape. Run them with `python3 -m unittest test_filter`
from the oracle directory: all pass.

`test_census.py` (59 cases, synthetic children and synthetic reader output,
no tool or reader run) covers F2 and F3. For F2 it covers a complete run, a
child that exits 7 after one of two records (the foreman's control), a
nonzero exit after complete output, a prefix written and then cut (exit 7
and exit 0), an output file that cannot be written, a stale output removed
when a re-run fails, a silent missing record, a duplicate, an unselected
record, a record without a `decls` list, and a selection list off its pin.
For F3 it covers a perfect
reader (PROVEN); a selected binding that disappears from the reader output
(W stays 210, bound 209, PARTIAL, where a join from the reader would read
209/209 PROVEN); a binding left at 0; a missing file; a missing subject; a
read error; a typed skip (inconclusive); inconclusive coverage under the
bar (UNMEASURED); a wrong binding on a positive and on a 0 label (FAIL); a
never-binding kind; a reader kind outside scope; an ambiguous component;
an ambiguous positive left without its label (a shortfall) and one explained
by a wrong binding; one symbol crediting one of two equal-label positives
(the foreman's F1 control); equal labels with distinct occurrences; a
pairing that reassigns a shared symbol; one label clearing two spans (a
0 row and a positive sharing line, name and kind, both symbols at the
positive's span: FAIL, K412) with its controls, a duplicate symbol carrying
its row's label (not wrong), a second symbol carrying another row's label
(wrong), and the same outcome in either symbol order; integer-valued floats (the foreman's
F3 control), bools and other malformed reader records and population rows,
refused, a raw span that is no doc span and a column 0 among them (K414);
absent and zero doc pairs where the contract permits them; that
every positive is accounted for; a c header routed to cpp, a cpp header
routed to c, one routed outside the kind table, routed positives and
shortfalls, and routes outside the `.h` exception (misrouted, never credited
with the pool kinds: Amendment 3); the c clean
split; the shortfall shape features; a freeze that reproduces the tracked
synthetic payload and digests (`testdata/population/`) and lists kinds
outside scope; freeze refusing a regenerated payload that differs and
partial native output, and `--new` never overwriting a digest; grade
reading a transferred payload, and refusing one that differs, is missing
or is not gzip, an altered digest or count, pools whose commit, selection
digest or subjects differ from the payload's (K413), a duplicate reader
record, or a float reader record; each draw's digest entry (K411); a missing reader document graded against the
population; and one grade call
over a pool of two dialects, which also refuses a record outside its
subject's selection and a reader document that does not parse. Run them
with `python3 -m unittest test_census`: all pass. The fixture computes the
selection digest itself. Against the first version of `census.py`, the
complete run passes, the unselected record errors (the first version
crashes on it), and the other 9 native-step cases fail.

### Difference shapes (native versus rule)

| Shape | Meaning |
|---|---|
| `agree`, `agree-none` | the same block, or nothing in both (Clang's text range agrees when the extra rule lines are delimiter-only: `/*`, `*/`, `*`, `//`) |
| `blank-line-gap` | raw binds a block a blank line above the lead |
| `directive-between` | raw binds across a preprocessor or `#region` line |
| `code-between` | raw binds across a line of code (Clang over an enumerator sibling, or over an own-line macro that expands to nothing) |
| `non-doc-comment-between` | raw binds across a comment of a non-doc form |
| `not-doc-form` | raw binds a comment of a non-doc form |
| `trailing-comment-on-line-above` | raw binds a comment that has code before it |
| `comment-on-lead-line` | raw binds a comment on the lead line, before the lead |
| `native-trailing-comment-of-declaration` | raw binds a comment on or after the lead line, and the rule binds nothing |
| `native-took-trailing-comment` | the rule binds a block above, but the native tool takes the declaration's trailing comment |
| `comment-inside-prefix` | R5 |
| `block-bound-to-earlier-declaration` | R6 |
| `native-none` | the rule binds a block the native tool binds to nothing |
| `native-position-unknown` | the native tool binds a comment it gives no lines for (Clang) |
| `rule-run-extends-above-native` | both bind, and the rule's run reaches above the native block (I1) |
| `run-extent-differs` | both bind, over other different lines |

## Fixtures and labels

There is one fixture per dialect: `pkg/lang/testdata/lx6/<dialect>/shapes.<ext>`
(`Shapes.java`, `Shapes.cs`). The labels sit beside it in
`<file>.docspan.json`, with one record per library symbol:
`{key, line, doc_line, doc_end_line, shape, truth}`.

- `key` and `line` come from `fathom-lang extract` on the fixture, which was
  run on fixtures only.
- The doc span is the filter's rule span on the native output, joined by
  `join.py` (labels.py generalised). The join matches the same line, the last
  name segment, and a native kind the symbol's kind admits.
- `shape` is the hand-written fixture shape, from `shapes/<dialect>.json`.
- `truth` is `native:<tool>@<version>`. It is `hand-labelled` only where the
  native tool reports no such declaration. Each such record carries its
  reason in `shapes/<dialect>.json`.

| Dialect | Symbols | Bound | Native | Hand-labelled (why) |
|---|---|---|---|---|
| c | 37 | 23 | 34 clang | 3 (macros) |
| cpp | 35 | 19 | 32 clang | 3 (2 macros, `<module>`) |
| java | 33 | 16 | 32 javaparser | 1 (import) |
| csharp | 33 | 17 | 33 roslyn | 0 |
| javascript | 22 | 11 | 21 typescript | 1 (`<module>`) |
| typescript | 38 | 20 | 37 typescript | 1 (`<module>`) |
| rust | 38 | 20 | 38 rustc | 0 |
| python | 21 | 14 | 20 cpython-ast | 1 (class variable) |

Each fixture has every shape design D requires. Those are: a plain block
above; a blank-line gap; a license header with and without a gap; an
attribute, decorator or annotation between doc and declaration; a trailing
comment on the line above and on the declaration line; a multi-line block; a
nested member's doc; two declarations on one line; a comment ending on the
declaration line; a directive line between (c, cpp, csharp); and doc next to
non-doc forms (`/*` and `//` against `/**`, `////`, `/***`).

The extra shapes per dialect are these:

- **python**: module, class and function docstrings; decorated; `async def`;
  one-line def; a comment before the docstring; a `#` block above; a string
  that is not the first statement; f-string and bytes (not docstrings); raw
  and single-quoted docstrings; nested defs.
- **typescript** also has two adjacent JSDoc blocks (I1), a statement with
  two declarators (I5), and a JSDoc-form license header with a gap below it.
- **javascript, typescript**: `export`, `export default`, a `const` arrow
  function, a class decorator and a member decorator (ts), a doc inside a
  decorated prefix (ts), overload signatures (ts), an interface member, an
  enum and a namespace member.
- **c**: an export macro alone on the line above (defined in the fixture as
  an attribute, I9), a typedef of an anonymous struct and of a named one
  with a body and a documented member inside it (I11, I12), and a field
  whose type is an elaborated struct (I13).
- **cpp**: `template<>`, `[[nodiscard]]`, a comment between `template<>` and
  the function, class members, a nested enum, `using` and `typedef`, a
  namespace.
- **F1 controls** (Amendment 1, appended so no earlier line moves): cpp has
  the comment between `template<>` and the function indented with spaces and
  with a tab, under a comment above the lead. java, csharp and typescript
  have an indented member whose doc sits between its annotation, attribute
  or decorator and the name, under a doc directly above the lead. Every one
  reads 0. The first filter labelled the cpp, java and typescript cases
  with the block above the lead. Roslyn reports the csharp case as
  `prefix_doc_line`, so it read 0 before as well.

On every fixture, every in-scope native declaration joins exactly one
library symbol, so a fixture has no `missing-symbol` case. The kinds
outside scope are java's 2 `enumConstant` and typescript's 1
`ModuleDeclaration`.
- **rust** also has an outer-doc header with a gap below it.
- **rust**: interleaved attributes (reads 0), `#[doc = ...]` alone (reads 0),
  `//!` (reads 0), `////`, `/***`, `#[derive]` between, trait, impl,
  associated items, `macro_rules!`.

## Pools and pins

The pins and selection rules are in `calibration/oracles/lx-docspan/pools.json`.
Each subject is a public commit taken from a repository manifest. Its
selection is the tracked regular files with the dialect's suffixes, under
the listed prefixes. The digest is SHA-256 over the byte-sorted paths, each
followed by NUL.

- The TS/JS selections are the DEP-M1 pins, and the digests match
  `deps-tsjs/pins.json`.
- `pools.json` carries the selection digest of every subject (26 of 26).
  `census.py select` fails when a digest is missing or differs, and it
  passed for all 26.
- The python selections are the DEP-M2 pins, with the same file counts as
  `deps-python/pins.json`.
- Every checkout was verified at its pinned commit with no tracked
  modification (`census.py select`).

| Dialect | Subject | Commit | Files | Selection SHA-256 |
|---|---|---|---|---|
| c | libuv/libuv | `840404ce8ba7cc0204be52389a6cfff9f2c90fb6` | 369 | `1be420cae656a314f38b720d2dc9aee8c9881b247f19be014dc5730b3418534b` |
| c | curl/curl | `01346829096c61b372692f6dc43ffa778c6caccd` | 1024 | `8645d470721b5b0cfb5c02ae0cff6b6c0225e62c5a983415b0ba20ad37e0071f` |
| c | libevent/libevent | `79ddfb460847999b807cba76d04e73891f29c6ee` | 149 | `254e02dc86f22de7b7c8154192d5b71ebe4517fd14d9493875d9b36777aedf18` |
| cpp | fmtlib/fmt | `1be298e1bd68957e4cd352e1f676f00e07dcfb57` | 71 | `16e50087710207b549c69406a8497440a4bfc781eea0bd65868f2b1db45f019a` |
| cpp | nlohmann/json | `55f93686c01528224f448c19128836e7df245f72` | 476 | `4fdba691579fccf7767072ee632fa5ba9ebdbd6fcf1973a36e31d3aba26bb6e3` |
| cpp | gabime/spdlog | `79524ddd08a4ec981b7fea76afd08ee05f83755d` | 147 | `6fd0bc151433d350ca336d39abe0336d0f749a96c0d5da4b846e5fc310807e5e` |
| java | google/guava | `c5b5a383a1f7f4a84c17de910f61181011c95908` | 3227 | `97cf70fc32244355008dd1b99cd34b6bc186d11055801f26bfc02e5c9f344729` |
| java | square/retrofit | `3ab0f1a2c18666adb79ebf4eacef6fbc40d3e801` | 306 | `4af729d66a5e318b5d4e0d47232fe266b82e89ec73b57cb83dbb5197f7c0eb8f` |
| java | apache/maven | `2bdd9fddda4b155ebf8000e807eb73fd829a51d5` | 1030 | `86470b5ab65f138712dd0654eead94770d2f818214f8085456f9d878375ade85` |
| csharp | JamesNK/Newtonsoft.Json | `4e13299d4b0ec96bd4df9954ef646bd2d1b5bf2a` | 944 | `a99998d4b5b9193c1c3903a3dccc26294077ab35862c6b9609a3d96b697a103b` |
| csharp | App-vNext/Polly | `9ad5ae9b4ff9beb4321b0762249ce173b984f817` | 801 | `5921c24bb68685a9dd0e59e4272461a134245d7e943d6f611b67bc9d984d708a` |
| csharp | UnityCommunity/UnityLibrary | `e82df4c7b82f6316dfb962ce46cf4faa169d5b8c` | 145 | `6e036e57945d12ee489e4a4e7e96339803c0adc75527952c9fafcd90ff8dee1d` |
| javascript | eslint/eslint | `a438ec39512c3381f4785a1f3058982ce9845970` | 389 | `c53187bac639f4936d262263f2f78b102ac88fdbff64c051805434a278b1e524` |
| javascript | openlayers/openlayers | `88fc44564552176b761dbb9531f9977386d041c0` | 373 | `dbd3eaa03dc4b34ac34951dacf051bcbff4f5f57443c65e63b8171528c3a9567` |
| javascript | webpack/webpack | `5a106753839fd7e1b86138c3a5f6b348341147a7` | 746 | `94c078c579f1162de58e38bb677d318012a80770825ea539bd34461c4c0dca5f` |
| typescript | gcanti/fp-ts | `669cd3ed7cb5726024331a7a1cf35125669feb30` | 204 | `99a0d2969b016f8ecbfe9b1495548d16037b99cdf6f2884a56d17c8600f915df` |
| typescript | ReactiveX/rxjs | `72bc92191ab959e27a969dc4476e14d95416573f` | 586 | `96581ca12364b1247407385da8e2d07d2b4027e6182bfd9ede2a661fad24e068` |
| typescript | react-bootstrap/react-bootstrap | `8b1cb721001cb1a47b068002d1bed12d12b8d88b` | 233 | `bf3d134145c8d943e005f3cd388a71ba2fb23687b6b95def5787439f3e9b71ee` |
| typescript | tailwindlabs/headlessui | `d13526d02a2de92c4ad7b62c15cd980636543fe2` | 201 | `e0ce54fbac2d399937ed46bfd69e474f3b9d521b8ebfcfdf4b2ff1c72140f3fb` |
| rust | BurntSushi/ripgrep | `4649aa9700619f94cf9c66876e9549d83420e16c` | 98 | `d30486d71972aa786310c1941a321978b5d3e34f6af5788d02de4b2ad13b204d` |
| rust | clap-rs/clap | `ac5fda6a799e4c640d671edd1111d4a5e723dc1a` | 329 | `455d448f758d33e82d4a65ae669ff5c5d20ab62b305642b68de0e356602df70d` |
| rust | crossbeam-rs/crossbeam | `2920c984290229ab4e0ca0452ef09e48a82063f3` | 114 | `d6a339c59df09f06630436c9a8822497dd62e95f33691a60381753440d838b8b` |
| rust | rust-lang/regex | `2b527599eb9eea0dcc288c704584f242f26a5c61` | 227 | `237500b1bafcc98d1ba2210f4085c651c9fbfcb314fb083f8db5e3ff5a377936` |
| python | fastapi/fastapi | `864b569cf8453654fc3bc2c64108c0f644e2918c` | 1175 | `e2234bfe9fe9672354e03779e18e393d178b6d1566cea53ae52ab660d451d848` |
| python | pallets/flask | `22d924701a6ae2e4cd01e9a15bbaf3946094af65` | 83 | `ea99047683ff71e873b9d734ed00f6771ef648c804af0ff618a0af5d039bb730` |
| python | python-attrs/attrs | `c8bb9bfaa2843e7844b5bb13bed4370b51feec4f` | 56 | `5c2462530f6e93260483f20ea9b7c74fbc51b5d13f60b830b3917652b707bcfc` |

## Census (native output through the filter, no library run)

Counts are native declarations of the kinds the library emits for the
dialect (`join.KINDS`). Would-bind is the count the filter binds. Raw is the
count the native tool binds. `raw=rule` counts declarations whose native
binding equals the rule's, including both nothing. Seed `20261203`.
Declarations a macro expansion writes (outside the native scope, L1):
c 2666, cpp 1292. Elaborated tag declarations dropped by I13: c 178, cpp 146.
Clean files are the files Clang parsed without error.

| Dialect | Tool | Subjects | Files | Native error files | Library-kind decls | Would-bind | Would-bind, clean files | Raw binds | raw=rule | Bar (>=200, >=3) |
|---|---|---|---|---|---|---|---|---|---|---|
| c | `clang@21.0.0+clang-2100.3.34.2` | 3 | 1542 | 1050 | 21283 | 3609 | 400 (meets) | 5626 | 19219 | meets |
| cpp | `clang@21.0.0+clang-2100.3.34.2` | 3 | 694 | 109 | 19296 | 5024 | 3890 (meets) | 5889 | 18379 | meets |
| java | `javaparser@3.28.2` | 3 | 4563 | 0 | 92172 | 18500 | n/a | 18486 | 92158 | meets |
| csharp | `roslyn@5.9.0.0` | 3 | 1890 | 0 | 24515 | 3697 | n/a | 3892 | 24320 | meets |
| javascript | `typescript@6.0.3` | 3 | 1508 | 0 | 18946 | 12258 | n/a | 12875 | 18295 | meets |
| typescript | `typescript@6.0.3` | 4 | 1224 | 0 | 12666 | 4716 | n/a | 4761 | 12619 | meets |
| rust | `rustc-ast-tree@1.98.1` | 4 | 768 | 0 | 23442 | 7368 | n/a | 7385 | 23419 | meets |
| python | `cpython-ast@3.13.17` | 3 | 1314 | 0 | 9458 | 1360 | n/a | 1360 | 9458 | meets |

Per subject (every pool is read whole, so the counts show which subject
carries it):

| Dialect | Subject | Files | Native error files | Library-kind decls | Would-bind | Share of dialect | Would-bind, clean files |
|---|---|---|---|---|---|---|---|
| c | libuv/libuv | 369 | 61 | 6274 | 351 | 9.7% | 221 |
| c | curl/curl | 1024 | 861 | 10572 | 1959 | 54.3% | 135 |
| c | libevent/libevent | 149 | 128 | 4437 | 1299 | 36.0% | 44 |
| cpp | fmtlib/fmt | 71 | 38 | 7530 | 2065 | 41.1% | 1001 |
| cpp | nlohmann/json | 476 | 26 | 7380 | 2345 | 46.7% | 2324 |
| cpp | gabime/spdlog | 147 | 45 | 4386 | 614 | 12.2% | 565 |
| java | google/guava | 3227 | 0 | 76634 | 15936 | 86.1% | n/a |
| java | square/retrofit | 306 | 0 | 4275 | 272 | 1.5% | n/a |
| java | apache/maven | 1030 | 0 | 11263 | 2292 | 12.4% | n/a |
| csharp | JamesNK/Newtonsoft.Json | 944 | 0 | 14284 | 1758 | 47.6% | n/a |
| csharp | App-vNext/Polly | 801 | 0 | 8143 | 1839 | 49.7% | n/a |
| csharp | UnityCommunity/UnityLibrary | 145 | 0 | 2088 | 100 | 2.7% | n/a |
| javascript | eslint/eslint | 389 | 0 | 3728 | 2070 | 16.9% | n/a |
| javascript | openlayers/openlayers | 373 | 0 | 4217 | 4017 | 32.8% | n/a |
| javascript | webpack/webpack | 746 | 0 | 11001 | 6171 | 50.3% | n/a |
| typescript | gcanti/fp-ts | 204 | 0 | 7263 | 4031 | 85.5% | n/a |
| typescript | ReactiveX/rxjs | 586 | 0 | 1809 | 584 | 12.4% | n/a |
| typescript | react-bootstrap/react-bootstrap | 233 | 0 | 953 | 9 | 0.2% | n/a |
| typescript | tailwindlabs/headlessui | 201 | 0 | 2641 | 92 | 2.0% | n/a |
| rust | BurntSushi/ripgrep | 98 | 0 | 4769 | 1622 | 22.0% | n/a |
| rust | clap-rs/clap | 329 | 0 | 6411 | 1022 | 13.9% | n/a |
| rust | crossbeam-rs/crossbeam | 114 | 0 | 3530 | 918 | 12.5% | n/a |
| rust | rust-lang/regex | 227 | 0 | 8732 | 3806 | 51.7% | n/a |
| python | fastapi/fastapi | 1175 | 0 | 5910 | 122 | 9.0% | n/a |
| python | pallets/flask | 83 | 0 | 1657 | 293 | 21.5% | n/a |
| python | python-attrs/attrs | 56 | 0 | 1891 | 945 | 69.5% | n/a |

One subject carries most of several pools: guava 86% of java, fp-ts 85% of
typescript (react-bootstrap has 9 would-bind symbols), attrs 69% of python
(fastapi has 122), curl 54% of c. The bars hold, and the reading prints
every verdict with the per-subject split, so a result that rests on one
subject is visible.

Difference shapes per dialect (library-kind declarations; `agree` and `agree-none` omitted; share is of would-bind):

| Dialect | Shape | Count | Share | Over 10%? |
|---|---|---|---|---|
| c | `native-trailing-comment-of-declaration` | 1682 | 46.6% | yes |
| c | `blank-line-gap` | 276 | 7.6% | no |
| c | `code-between` | 55 | 1.5% | no |
| c | `native-took-trailing-comment` | 25 | 0.7% | no |
| c | `block-bound-to-earlier-declaration` | 14 | 0.4% | no |
| c | `native-none` | 10 | 0.3% | no |
| c | `run-extent-differs` | 2 | 0.1% | no |
| cpp | `native-trailing-comment-of-declaration` | 578 | 11.5% | yes |
| cpp | `blank-line-gap` | 248 | 4.9% | no |
| cpp | `code-between` | 35 | 0.7% | no |
| cpp | `comment-inside-prefix` | 20 | 0.4% | no |
| cpp | `native-took-trailing-comment` | 18 | 0.4% | no |
| cpp | `native-none` | 17 | 0.3% | no |
| cpp | `trailing-comment-on-line-above` | 1 | 0.0% | no |
| java | `native-took-trailing-comment` | 14 | 0.1% | no |
| csharp | `blank-line-gap` | 171 | 4.6% | no |
| csharp | `directive-between` | 24 | 0.6% | no |
| javascript | `blank-line-gap` | 590 | 4.8% | no |
| javascript | `rule-run-extends-above-native` | 34 | 0.3% | no |
| javascript | `non-doc-comment-between` | 20 | 0.2% | no |
| javascript | `trailing-comment-on-line-above` | 5 | 0.0% | no |
| javascript | `comment-on-lead-line` | 2 | 0.0% | no |
| typescript | `non-doc-comment-between` | 27 | 0.6% | no |
| typescript | `blank-line-gap` | 19 | 0.4% | no |
| typescript | `native-none` | 1 | 0.0% | no |
| rust | `non-doc-comment-between` | 13 | 0.2% | no |
| rust | `comment-inside-prefix` | 6 | 0.1% | no |
| rust | `native-none` | 2 | 0.0% | no |
| rust | `run-extent-differs` | 2 | 0.0% | no |

In c, every one of the 55 `code-between` instances is a sibling enumerator
(Clang binds the comment above the previous enumerator across it). In cpp,
30 are sibling enumerators (15 in fmtlib/fmt, 15 in gabime/spdlog) and 5
sit under an own-line macro that expands to nothing (2 in fmtlib/fmt, 2 in
nlohmann/json, 1 in gabime/spdlog). The filter reads the macro line as code
(L9).

F1 moved 17 cpp declarations to `comment-inside-prefix` (3 to 20). 15 came
from `native-took-trailing-comment` (33 to 18), whose rule span had been the
block above the lead. 2 came from `native-trailing-comment-of-declaration`
(580 to 578), which already read 0. Would-bind falls from 5039 to 5024.
By subject the 20 are nlohmann/json 15, fmtlib/fmt 4 and gabime/spdlog 1.
Of the 17 F1 moved, 14 are nlohmann/json friend operator templates with an
indented comment between `template<...>` and the name, 1 is a nlohmann/json
struct, and 2 are fmtlib/fmt declarations whose indented comments sit inside
a `template <...>` parameter list, which is the prefix (I14). The 3 earlier
cases are unindented. The cold critic reads all 20 at the reading, as part
of the adjudication. The local population payload lists them by shape.

## Frozen in-scope population (F3)

A payload `<dialect>.jsonl.gz` holds, for every selected file, the declarations the library's symbol scope covers,
with their labels. `census.py freeze` writes it from the filtered native
output alone. Its first line is a header: the dialect, the kind mapping
below, the subjects with their pins, and the native kinds outside scope with
counts. Then comes one line per selected file, in pool order and the byte
order of the path: `{subject, path, native_error, decls}`. Each decl is
`[line, col, lead_line, kind, name, label_line, label_end_line, raw_line,
raw_end_line, shape]`. The label is the filter's span and the raw span is
the native tool's. The payloads name every selected path and every declaration of the pools,
so they are not committed (F2). They stay in ignored scratch
(`workspace/lx6p2/population/`) and reproduce from the pins and the recipe
below. What is committed is `calibration/oracles/lx-docspan/population/digests.json`:
per dialect, the SHA-256 over the uncompressed payload and its aggregates
(files, in-scope decls, W, W on clean files, the subjects with their pins,
the tools, the native kinds outside scope). `census.py freeze` refuses to
write a regenerated payload whose entry differs from it. `census.py grade`
refuses a supplied payload that is missing, unreadable, or not those bytes
and aggregates.

In scope means a native kind that a library kind admits (`join.KINDS`, the
join used for the fixtures):

| Dialect | In-scope native kinds |
|---|---|
| c | `enum`, `enumerator`, `field`, `function`, `struct`, `typedef`, `union`, `variable` |
| cpp | `alias`, `class`, `constructor`, `conversion`, `destructor`, `enum`, `enumerator`, `field`, `function`, `method`, `namespace`, `struct`, `typedef`, `union`, `variable` |
| java | `annotation`, `annotationMember`, `class`, `compactConstructor`, `constructor`, `enum`, `field`, `interface`, `method`, `record` |
| csharp | `class`, `constructor`, `conversionOperator`, `delegate`, `destructor`, `enum`, `enumMember`, `event`, `field`, `indexer`, `interface`, `method`, `namespace`, `operator`, `property`, `record`, `recordStruct`, `struct` |
| javascript, typescript | `ClassDeclaration`, `Constructor`, `EnumDeclaration`, `EnumMember`, `FunctionDeclaration`, `GetAccessor`, `InterfaceDeclaration`, `MethodDeclaration`, `MethodSignature`, `PropertyDeclaration`, `PropertySignature`, `SetAccessor`, `TypeAliasDeclaration`, `VariableDeclaration` |
| rust | `assoc_const`, `assoc_type`, `const`, `enum`, `field`, `function`, `impl`, `macro`, `mod`, `static`, `struct`, `trait`, `type_alias`, `union`, `variant` |
| python | `class`, `function`, `module` |

| Dialect | Files | In-scope decls | Would-bind (W) | W, clean files | Population SHA-256 (uncompressed) |
|---|---|---|---|---|---|
| c | 1542 | 21283 | 3609 | 400 | `5fe1e5ba46504105a6d97839b3bc11703032f80acece4df1c5fb233071ae15b4` |
| cpp | 694 | 19296 | 5024 | 3890 | `9885bfd4ce5e5ee68c416ac7528d2d9001b5e969b76240cf360ae4f523fd2969` |
| java | 4563 | 92172 | 18500 | n/a | `78228aa63618d8b0e4b6da25ec3df87d5c94c181f8b961536a64cdf0a2e921f4` |
| csharp | 1890 | 24515 | 3697 | n/a | `d4dbe55ac20e9205599fea9fb3596b55760370f611fe035a4be524cd3e9bd514` |
| javascript | 1508 | 18946 | 12258 | n/a | `cbfbf0b8bcdc91dcf5ebb928b728ba7627c41f6c0286d800940731bbecf45d9c` |
| typescript | 1224 | 12666 | 4716 | n/a | `3de5bba66aad5d76aa5e4d89368c43aa9c9c282182553a2c071f0f282b5bde4f` |
| rust | 768 | 23442 | 7368 | n/a | `915d13c2d37cd2851c5d8d2624de566e324f98951c5a64d1edfacc754cdb1453` |
| python | 1314 | 9458 | 1360 | n/a | `59e265712016391367c3db829cdefdae23eff9953398edf28fb90adaa7505d94` |

Native kinds outside the symbol scope are counted, never scored:

| Dialect | Native kind | Count | Why outside |
|---|---|---|---|
| cpp | `concept` | 1 | a C++20 concept: no library kind admits it |
| java | `enumConstant` | 6527 | an enum constant: no library kind admits it, and the fixture's constants have no symbol |
| typescript | `ModuleDeclaration` | 42 | a namespace or module block: no library kind admits it, and the fixture's namespace has no symbol |

The other five dialects report no kind outside scope. Every population count
equals the census table above. Grading takes W and each expected label from
these files (see "What the reader run computes").

## Hand-check draws (F52-R4 condition 4)

Each shape over 10% of would-bind gets a random 30. The draw is fixed by
seed `20261203`. `census.py report` draws it with
`random.Random("<seed>:<dialect>:<shape>")` over the shape's instances
sorted by (subject, path, line, col, name). It prints the rows and a digest
entry per draw (`draw_digests`): the rng key, the instance count, the count
drawn, and the SHA-256 of the rows in canonical JSON (`census.draw_digest`:
sorted keys, no spaces, UTF-8). The rows name pool paths and declarations,
so they stay in local scratch and the digests pin them (K411 of
Amendment 2). The cold critic hand-checks them against the F15-R4 text, and
the reading reports the outcome. The c `code-between` shape fell from 484 to
55 instances (1.5%) once I9, I12 and I13 were fixed, so it needs no draw.
Only two shapes remain over 10%. F1 leaves the c population and its draw
unchanged. The cpp population falls from 580 to 578, so its draw is
redrawn with the same seed (Q3).

| Dialect | Shape | rng key | Drawn | Rows SHA-256 (canonical JSON) |
|---|---|---|---|---|
| c | `native-trailing-comment-of-declaration` | `20261203:c:native-trailing-comment-of-declaration` | 30 of 1682 | `b934c92c469a43dbf6a5c2e2df830be9f7678bbdf1ddf1f10f46e1547fa6d426` |
| cpp | `native-trailing-comment-of-declaration` | `20261203:cpp:native-trailing-comment-of-declaration` | 30 of 578 | `3e036e973b5c4969135c5a8a14f7ad02513e434adbbffed036207f21eca93916` |

The c draw holds 28 curl/curl rows, 1 libuv/libuv and 1 libevent/libevent:
18 fields and 12 enumerators. The cpp draw holds 13 nlohmann/json rows, 10
fmtlib/fmt and 7 gabime/spdlog: 24 enumerators and 6 fields. In every row
the native tool binds a comment that starts on the declaration's own line
(3 c rows run over several lines), and the rule binds nothing.

## What the reader run computes

The reader run is `fathom-lang extract`, built at the bundle-2 commit, on
every selected pool file. It is the door path that fills `doc_line` and
`doc_end_line`, and it compares against these labels.

1. **Denominator.** The grader reads the frozen population payloads (F3)
   and checks each against the committed `population/digests.json`. It
   refuses on a missing payload or a mismatch, and on a payload whose
   subjects (name, commit, selection digest) are not `pools.json`'s for its
   dialect. W, the expected symbols and their labels come only from it.
   The grader never derives them from the reader output.
2. **Reader records.** The input is one `fathom-lang extract -root
   <checkout> <selected paths>` document per subject, read with its
   subject's dialect. A document that does not parse, a duplicate path or a
   path outside the selection refuses. So does a record whose comparison
   fields break the result contract (F3 of Amendment 2): `line` an int of at
   least 1, `doc_line` and `doc_end_line` both absent or both ints (0, 0 or
   a span), never a float or a bool, and a read result (no skip, no error)
   that names no dialect (Amendment 3). A selected path with no record, or a
   subject with no document, is read as missing, not dropped.
3. **Join.** In each file, a reader symbol joins an expected declaration by
   line, last name segment and admitted kind, the `join.py` rule
   (`join.admits`), with the pool dialect's kinds. The one exception (Q5) is
   a c or cpp pool's `.h` header: the reader picks its dialect from its
   content (c, cpp or objective-c), so a c-pool header can be read as cpp
   and a cpp-pool header as c. Such a header joins with the routed
   dialect's kinds (`join.ROUTES`). The cpp kinds admit every c native kind. The c kinds
   admit no cpp-only native kind (`class`, `method`, `namespace` and the
   like), so such a row in a file routed to c is a `missing-symbol`
   shortfall. A routed file is disclosed: routed files and their positives
   are counted by dialect, and each of its shortfalls carries
   `routed-<dialect>`. A dialect outside the kind table (objective-c)
   admits nothing, so its positives are `missing-symbol` shortfalls with
   that feature. Any other route (another suffix or dialect) is rejected:
   the file is counted as misrouted, it is not joined, and every positive in
   it is a `misrouted` shortfall carrying `misrouted-<dialect>`; the pool
   dialect's kinds never credit it (Amendment 3). The row and its label do
   not change. The join's connected components are graded:
   - one declaration and one symbol: the symbol is joined;
   - declarations with no symbol: `missing-symbol` (a positive is a
     shortfall, a 0 label is counted as `missing_none`);
   - symbols with no declaration: outside the native scope, counted by kind,
     with the count of those carrying a non-zero span. The exception is
     kinds whose rule never binds, which are graded as label 0, so any
     non-zero span on them is a wrong binding. Those kinds are python
     `PythonVar`, `PythonField` and `PythonTypeAlias`, and the minted
     `<module>` symbols (`JSModule`, `CppModule`);
   - several declarations or symbols in one component: ambiguous. Each one
     is listed for the critic with its pairs, and it is graded by label: a
     symbol is wrong when its non-zero span is no label of its candidates.
     Each label clears at most one span (K412 of Amendment 2): every row,
     a 0 label too, is matched to a symbol carrying its label or 0, and the
     matching is then extended over every join. A row that only a symbol
     carrying another row's non-zero label can take makes that symbol a
     wrong binding. A duplicate symbol carrying its own row's label is not
     wrong.
     Each symbol credits at most one positive (F1 of Amendment 2): the
     positives are paired with the symbols carrying their labels by a
     maximum matching, and a positive is bound only when paired. A positive
     left unpaired is a wrong positive when one of its candidates is wrong,
     and otherwise a shortfall (`unbound` when its candidates are all 0,
     else `ambiguous-unbound`).
4. **Classes** per expected declaration, for label L and reader span R:
   - correct-bound: L ≠ 0 and R = L.
   - correct-none: L = 0 and R = 0.
   - shortfall: L ≠ 0, and R = 0, or the symbol or the file is missing, or
     the reader reports an error for the file.
   - inconclusive: L ≠ 0 and the reader skips the file with a typed reason.
   - wrong: R ≠ 0 and R ≠ L (counted per reader symbol).
   A file the reader reads incomplete gives 0 by the pkg/lang rule. Its
   positives left at 0 are shortfalls with the `incomplete-read` feature.
   No class removes a positive from W. A positive whose candidate is a wrong
   binding is counted with the wrong bindings. The grader refuses to give a
   verdict unless bound, shortfall, inconclusive and wrong positives add up
   to W.
5. **Shortfall shapes** are named mechanically from the population row and
   the source bytes (`join.shortfall_shape`). Each is the joined string of
   these features:
   - the cause: `unbound`, `ambiguous-unbound`, `missing-symbol`,
     `missing-file` or `read-error`;
   - the native kind;
   - `lead-above-name` when lead line < name line;
   - `multi-line-run` when the run spans several lines;
   - the opening form of the run's first comment (`//`, `///`, `/*`, `/**`,
     the python docstring quote);
   - `nested` when the name column is past column 1;
   - `incomplete-read` when it applies;
   - `routed-<dialect>` when the reader read a c or cpp `.h` header as
     another of c, cpp and objective-c, `misrouted-<dialect>` for any other
     route.
   Every shape is printed with its count.
6. **Metrics** per dialect (`census.py grade`, `join.grade`):
   - subjects and files, with files read, missing, read with an error,
     skipped by reason, incomplete, routed to another dialect (with their
     positives, bound positives and shortfalls), and misrouted (with their
     positives);
   - expected declarations, W, and the joined, missing, ambiguous and
     outside-scope counts, by kind, with the ambiguity census (every
     ambiguous component, its pairs, its positives and those bound);
   - bound B;
   - the share B/W, with both counts;
   - wrong bindings, each listed by path, line, key, L and R;
   - shortfalls by shape, and inconclusive positives by reason;
   - every count split by native error file versus clean file (a Clang
     error file is one whose translation unit had errors, mostly from
     generated config headers that are absent).
   Both agreements are reported over joined symbols, as F52-R4 condition 3
   asks:
   - **raw**: R against the native tool's own span, using the delimiter-only
     tolerance for Clang;
   - **filtered**: R against L.
   For every native-versus-rule difference shape of the census, the reading
   gives the reader's classes on that shape's symbols.
7. **Verdict** per dialect, by the bars above: FAIL, UNMEASURED, PROVEN or
   PARTIAL. No other outcome exists.
   For c and cpp it is given for all files and for clean files alone, and
   PROVEN needs both (Bars, Q1).
8. **Adjudication.** F52-R4 sends every disagreement between filter and
   reader to the F15-R4 text, read by a cold critic who is neither program.
   - The critic reads every wrong binding.
   - For shortfalls, the critic reads a random 30 per shortfall shape, or
     all if fewer. The draw uses `random.Random("20261203:<dialect>:<shape>")`
     over instances sorted by (subject, path, line, col, name).
   - Where the critic rules the label wrong, the reading reports the
     corrected record and its count. The filter is not edited for that
     reading.
   - The verdict uses the critic's rulings.
9. **Fixtures.** The reader bundle adds a Go test that compares the reader
   with every committed fixture label. It must match exactly, with no skip.
   A dialect whose fixture does not match is not run on its pool.

## Oracle file digests

The bytes this preregistration freezes, under `calibration/oracles/lx-docspan/`. The commit holds the same bytes. The `testdata/population/` pair is the synthetic test pool frozen (F2 of Amendment 2), not pool data.

| File | SHA-256 |
|---|---|
| `filter.py` | `d8698a19d1eed371f571409f99c73f4d0e3bd72afd2e951a876c3317448cba37` |
| `test_filter.py` | `d093ad324c0afd0be313728b80a32a65536a6d6bea6a2337852d60c5a03f4aed` |
| `test_census.py` | `e7188d524fd0ce68241361233c09f78d0b0341d5ef62b6efa105861d45630fb0` |
| `pyast.py` | `5481eb562cacd67e978900ad05a230af5c73a9ac1790c7e9b44418854881aba8` |
| `tsdoc.cjs` | `c72e99b221cbbac3bd6e26eaf216f727c1a2ae7149ab5d0329b4b907bc443c66` |
| `JavaDocDump.java` | `38b6bc776ba08f64b503793f2c47b747ed1fa21d733e79cf3ca5037090e2c1f1` |
| `roslyn/DocDump.cs` | `4f8d6772dc80551553019133e44234b8201509f32425315cc5fd9eea6cac04ce` |
| `roslyn/RoslynDocDump.csproj` | `8e4301181b12b82f1c0389eca97517efd95c56f60c4e2232b2d2c69480a0e6e1` |
| `rustast.py` | `c9efca63dc6e4c5174f81dcc1840d56a17a65b02dbfc99598521176a0e553fdb` |
| `clangdoc.py` | `9bccd24ce39fb96a5516837d2b7d47362a22814135a3ed97dbd351433b2a00d1` |
| `join.py` | `a2667219902dfd546a40faf8c03fdb131553d8d9ced6713f17e51acce91a698e` |
| `census.py` | `663af5016ba61bcbfb54c670fd680bc0fa8773911d042f6ee17b3013d0768782` |
| `pools.json` | `e0e3ce0088d3fb452325dd10dc08a486a5afcc21fa78710519c1593b4ad1104b` |
| `shapes/c.json` | `dbf57650f14400848d3dfb9aa9619a32c84f98e6aa4b9ddf7e98e1313bd13686` |
| `shapes/cpp.json` | `696ba54aec1f28c315a8e33f65849e93ef56d4365b070f3ac2d8187f546df8c6` |
| `shapes/java.json` | `b37e312a2b72bd8ea188ee9a796d81ae98dfd538fc742b7e1b18021acb3a73b1` |
| `shapes/csharp.json` | `613dd954bd4cc3cb30678096563691ecc24f88d04f877486b3ed8a87b7ea738e` |
| `shapes/javascript.json` | `2166c7cbbde2a7527c0d9f946c2c704a07a3fba8d3b9a5cf334e2418ff768f72` |
| `shapes/typescript.json` | `f7e11129bd31f5066734a42e68a47172b0a953f2cec14c5325636bd430122c94` |
| `shapes/rust.json` | `41bbf1385d8c5eba40a649d0a1ddd0afdfbf36d593d8432d58204b1f8d955c6b` |
| `shapes/python.json` | `7bb5ce3b31f9f1436762606d2aa7c2bb7730d99704d66366794b729df6908155` |
| `population/digests.json` | `4698ed019bc20def4968422cac55a1da12539f37053325641ce095540230bdba` |
| `testdata/population/digests.json` | `4f5cb878f102a684634f6989f741bc49f70b5c7b3479cadae7e1d19e225c7771` |
| `testdata/population/python.jsonl.gz` | `77d9e5be78942356f2d6044db6251754a6af66038ea0cf316c5b8ce1747361bc` |

The population payloads are not committed (F2 of Amendment 2). Their SHA-256 over the uncompressed bytes is in `population/digests.json` and the population table above, and does not depend on zlib. Written with mtime 0 and no file name, the gzip files also reproduce byte-identically with the same zlib.

## Reproduction

```sh
# tools (paths are local; the digests above pin them)
OR=calibration/oracles/lx-docspan
FX=pkg/lang/testdata/lx6
A=workspace/lx6p2            # gitignored
export TMPDIR=$PWD/workspace/tmp   # clangdoc.py spills each Clang dump (up to ~1 GB) here

# filter, census and grading tests
(cd $OR && python3 -m unittest test_filter test_census)

# Roslyn dumper, built offline from the lane's package folder
cp $OR/roslyn/* $A/roslyn-docspan/ && (cd $A/roslyn-docspan && dotnet restore --source <nuget folder> && dotnet build -c Release -o bin --no-restore)

# fixtures: native, filter, join (fathom-lang extract on fixtures only)
go build -o workspace/bin/fathom-lang ./cmd/fathom-lang
python3.13 $OR/pyast.py $FX/python/shapes.py > $A/fx/python.native.json
node $OR/tsdoc.cjs <typescript-6.0.3>/lib/typescript.js $FX/typescript/shapes.ts > $A/fx/typescript.native.json
node $OR/tsdoc.cjs <typescript-6.0.3>/lib/typescript.js $FX/javascript/shapes.js > $A/fx/javascript.native.json
java -cp javaparser-core-3.28.2.jar $OR/JavaDocDump.java $FX/java/Shapes.java > $A/fx/java.native.json
dotnet $A/roslyn-docspan/bin/RoslynDocDump.dll $FX/csharp/Shapes.cs > $A/fx/csharp.native.json
python3 $OR/rustast.py <rustc-1.98.1> $FX/rust/shapes.rs > $A/fx/rust.native.json
python3 $OR/clangdoc.py clang c $FX/c/shapes.c > $A/fx/c.native.json
python3 $OR/clangdoc.py clang c++ $FX/cpp/shapes.cpp -std=c++20 > $A/fx/cpp.native.json
for each dialect d and fixture f:
  workspace/bin/fathom-lang extract $FX/$f > $A/fx/$d.extract.json
  python3 $OR/filter.py $d $FX/$f $A/fx/$d.native.json > $A/fx/$d.filtered.json
  python3 $OR/join.py $d $A/fx/$d.filtered.json $A/fx/$d.extract.json $OR/shapes/$d.json > $FX/$f.docspan.json

# pools: selection, native, census (no library run)
python3 $OR/census.py select $OR/pools.json $A/roots.json $A/pool          # exit 0: pins, cleanliness, digests
python3 $OR/census.py native $OR/pools.json $A/roots.json $A/tools.json $A/pool   # exit 0: every child exit 0, one record per selected path
python3 $OR/census.py report $OR/pools.json $A/roots.json $A/pool 20261203 > $A/census.json
python3 $OR/census.py freeze $OR/pools.json $A/roots.json $A/pool $A/population $OR/population/digests.json   # exit 0: payloads equal the committed digests (scratch only)

# at the reading (not run here): one extract document per subject, then the grade
#   fathom-lang extract -root <checkout> <selected paths> > $A/reader/<subject>.extract.json
#   python3 $OR/census.py grade $OR/pools.json $OR/population/digests.json $A/population $A/reader $A/roots.json
```

The native step was re-run for all eight dialects for Amendment 1. Every
subject's child exited 0 with exactly one record per selected path, and
every output is byte-identical to the first run's.

`roots.json` maps each subject name to a local checkout at its pinned
commit. `tools.json` names the executables in the table above. Neither is
committed, because both hold local paths.

The fixture labels regenerate byte-identically from these commands, and so
does the population (its gzip files too, written with mtime 0). For
Amendment 2 the freeze was re-run from the pool native output into scratch:
every payload is byte-identical to Amendment 1's committed gzip file, and
every entry equals the committed digests.
After the critic's review, `report` was re-run from the same native output:
every count and every drawn row equals the earlier report, and the draw
digests above are its `draw_digests`. A grade with an empty reader
directory reads all eight scratch payloads against the committed digests
and `pools.json` subjects and refuses none.

## Limits

- **L1 Native scope, c and cpp.** Clang's AST has no macro definitions and
  no declarations under an inactive `#if` branch. A declaration whose name a
  macro expansion writes is counted (`macro_expanded_skipped`) and not
  reported. At the reader run all of these fall outside the native scope:
  they are counted by kind and never scored.
- **L2 Clang errors.** Each file is parsed alone with the subject's include
  flags. Generated headers (`event-config.h`, `curl_config.h`) and platform
  headers are absent, so many files parse with errors (counts in the census
  table). Clang recovers and keeps the declarations it can, and a dropped
  declaration is never scored. The doc span comes from source bytes, and
  Clang supplies the lead and name positions. The reader run splits every
  count by error and clean file, and the c and cpp verdicts are given for
  clean files alone as well (Bars), so a verdict that rests on error files
  is visible.
- **L3 Raw native quirks are shapes, not truth.** These all show as
  difference shapes, and the filter decides each one:
  - Clang `-fparse-all-comments` attaches a field's trailing comment, binds
    across blank lines, across sibling enumerators and across an own-line
    macro that expands to nothing.
  - JavaParser attributes a trailing `//` comment instead of the Javadoc
    above.
  - The TypeScript compiler takes the last of adjacent JSDoc blocks.
- **L4 rust.** The AST is the pre-expansion one, so items a macro generates
  are not seen, and `cfg`-disabled items are. `RUSTC_BOOTSTRAP=1` on a
  stable compiler is used for the dump only.
- **L5 csharp.** The two-parse union can see a member under both `#if`
  branches once each, at different lines, and both are kept.
- **L6 javascript and typescript.** Variables are reported at file and
  namespace scope only, as the library emits them.
- **L7 Draws.** The draws above are fixed now. The hand-check is the cold
  critic's, at the reading, together with the adjudication of shortfalls.
  This preregistration records no hand-check outcome.
- **L8 Unmeasured dialects.** None. Every dialect's pool has at least 200
  would-bind symbols and at least 3 subjects, as the census table shows.
  W is frozen (F3), so the reader run cannot lower it. A dialect becomes
  UNMEASURED there only when inconclusive coverage leaves fewer than 200
  conclusive positives, or fewer than 3 subjects holding them (Bars).
- **L9 Own-line macros that expand to nothing.** I9 puts an own-line export
  macro in the lead only when Clang sees it expand to an attribute. In cpp
  five declarations sit under an own-line macro that expands to nothing
  under the census flags (counted in the census). The filter reads that line
  as code and labels them 0, while F15-R4 may bind them. They are counted
  as `code-between`, the reading gives the reader's class on each of them,
  and the cold critic rules on them as an adjudication, not as a filter
  edit. No c declaration is in this case.
