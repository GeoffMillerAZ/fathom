LX-69 verdict: CEILING

Under the literal reading of F192-R3 a, 16 of the 28 declared files are provable through a written pattern
outside the provider. All 16 come through one scope, G: `third_party/agentic-kit/**` at `.fathom/guard.cue:86`,
the guard scope that names everything under the agentic-kit mirror.

Rule (F214-R2 a): a pattern whose match set under its own reader is everything under one directory is a
directory name. In `internal/filter`, the package that matches guard scopes, the spelling `D/**` and the bare
anchored `D` compile to the same match set when D holds none of `*`, `?` and `[`: the file D itself and everything
under it (`internal/filter/filter.go` lines 75 to 90, 153 to 156 and 158 to 167). To count the two spellings
differently would measure the spelling and not the syntax. Under the rule, G is a directory name, and the pattern
row reads 1 provable file.

This classification is made after the count. No file is excluded: the covered counts stand, and the literal 16 is
printed beside the 1. The grounds of the rule predate the count; its text does not. The rule would read the same if
G matched no declared file.

The two grounds:

1. A directory name (F214-R2 b). For a directory name F192 already rules: under N5 the target cannot be decided,
   so its files are covered and 0 are provable. `needs` keeps neither a written pattern nor a written directory
   today, and it files G under its patterns list. That shows LX-69a keeps neither. It does not by itself show
   that G is a directory. The rule shows that.
2. N6 (F214-R2 c). G holds the whole provider. A reader that took G as a reason would keep every file of
   agentic-kit that is not a Go file, present and future (Go files stay under W3b and N4), so `needs -check` could
   never report a stray file of that kind as unexplained. The check is the product, so that slice is not built at
   any count.

F214-R3 c and d, as written:

> F192-R3 a fixed only that the lane stops at 10 or more. F192-R3 d fixed what such a count means for a ceiling: it
> reopens it. Without R2 a the pattern row reads 16 provable, and that trigger is met on the day the record lands,
> so no ceiling could stand. R2 a is what lets this ceiling stand, and the record says so.
>
> What a reader may still hold against it: the architect predicted 0, read 16 and classified the 16 away, and
> without that classification LX-69 could not close. The record prints that sentence too, so the reader can judge
> with the facts in hand.

## What the ceiling says

- The unit: files of the 28 declared files that a slice would prove. F179 did not name the unit of its bar ("no
  unbuilt slice of LX-69 reaches 10 files").
- The directory slice was first left out: F179-R4 sized five slices and not LX-69c. The lane stopped before
  writing a verdict (F188-R1). The directory slice covers more than 10 files and proves none.
- The population is the two kit mirrors in this tree and nothing else. The ceiling says nothing about another
  repository.
- No reader is built: no pattern reader and no directory reader (F214-R5). The 28 files stay declared, which is a
  true state: none is unexplained.
- The `needs` view of dialects other than Go is owned by LX-67f and is no part of this ceiling (F216-R5). The
  reopen triggers below are unchanged, and LX-67f is not one of them.

## Slice table

| Slice | Files of the 28 covered | Files provable | Status |
|---|---:|---:|---|
| Relative spellings (LX-69b) | 1 | 1 | not built |
| Test reads | 6 | 6 | not built |
| Following from a declared file | 1 | 1 | not built |
| CUE imports | 0 | 0 | not built |
| A command run from a script or task file | 0 | 0 | not built |
| Patterns (LX-69c) | 28; 21 by a positive pattern | 1 (V, the `AGENTS.md` of agentic-kit) | 16 under the literal reading, all through scope G, which F214-R2 reads as a directory name |
| Directories (LX-69c) | 16 direct, 28 nested; the five directories of F192 alone 10 direct, 19 nested | 0 | not built; under N5 a directory name is an edge whose target cannot be decided |

The first five rows give each slice's size as F179-R4 counted it, an upper bound on what a reader would prove.

### Directories and their naming lines

Members are counted from `.check.declared[].path` of `bash scripts/kit-needs-check.sh --out DIR`. Direct means the
file's parent is the directory. Nested means the file is under it. A file is counted once in each total.

| Directory | Naming lines | Direct | Nested |
|---|---|---:|---:|
| `third_party/app-kit/fathom-pack` | `.fathom/observations/O1404.md:8`, `ADR.md:4029`, `docs/design/fathom-dir.md:105` | 1 | 4 |
| `third_party/agentic-kit/docs/project-intent` | `docs/intent/README.md:5` | 5 | 5 |
| `third_party/agentic-kit/fathom-pack` | `docs/design/fathom-dir.md:105` | 2 | 5 |
| `third_party/agentic-kit/foundations/decision` | `internal/decide/hexagonal_test.go:34` | 1 | 5 |
| `third_party/agentic-kit/foundations/decision/typesafe` | `internal/ask/budget.go:10` (a comment) | 1 | 1 |
| The five, together | | 10 | 19 |
| `third_party/agentic-kit` (provider root) | G: `.fathom/guard.cue:86`, `:87`, `docs/intent/README.md:54`. D: `.fathom/observations/O777.md:4`, `docs/bench/readings/vb29-codefacts-m14.md:51` | 4 | 21 |
| `third_party/app-kit` (provider root) | D: `.fathom/observations/O777.md:4`, `docs/bench/readings/vb29-codefacts-m14.md:51` | 2 | 7 |
| All seven, together | | 16 | 28 |

The report's `written_directories` also lists `third_party/agentic-kit/cmd/release-notes`,
`.../foundations/investigation/investigation-journal` and `.../foundations/quality/reliability-stats`. They hold no
declared file.

## The pattern count (F192-R3 a)

### Method

1. The 28: `bash scripts/kit-needs-check.sh --out DIR --exposure`, `.check.declared[].path` of both reports
   (app-kit 7, agentic-kit 21).
2. Patterns spelled from the root: the report's `written_patterns`, with file and line (the written walk outside
   `third_party/` and the testdata exclusions). app-kit: none. agentic-kit: G at `.fathom/guard.cue:86`, `:87` and
   `docs/intent/README.md:54`.
3. Other spellings: `git ls-files` outside `third_party/` and `testdata/`, every token that holds `third_party`,
   `app-kit`, `agentic-kit` or `appkit` and a glob byte (`*`, `?`, `[`, `{`). Dropped: Markdown bold, fixture paths
   of a nonexistent `third_party/kit/`, URLs, and other repositories' `third_party/` in a reading. Patterns that
   name neither a provider nor its parent (`**/*.go`, `*.md`) are out of scope.
4. For each pattern: its syntax, from the program that reads it; its polarity (select or exclude); and the declared
   files it matches under that syntax.
5. Provable (the literal reading): a declared file that a pattern of known syntax and positive polarity outside the
   provider matches, with W3b and N4 applied (a Go file is proven only as a member of a needed directory, never by
   a written name). An exclusion matches files to skip and proves none.

The reasons per file come from `bash scripts/kit-closure.sh --kit K --reasons`. The exposure of F192-R3 e comes
from `bash scripts/kit-needs-check.sh --exposure`. That script runs, per kit, on a scratch copy of the tracked tree:

    fathom-lang needs -root <scratch> -provider third_party/<kit> -entry third_party/<kit>/<cmd> -check \
      -declared <the (c), (d), (e) and include paths, with their reasons> -written \
      -written-exclude third_party [-written-exclude <SCAN_EXCLUDE paths>] [-exposure]

with `<cmd>` the kit's command in `kit-closure.sh` (`cmd/appkit`, `cmd/release-notes`).

### Patterns found

| Code | Occurrences | Text | Syntax (reader) | Polarity | Declared files matched |
|---|---|---|---|---|---|
| G | `.fathom/guard.cue:86` (scopes), `:87` (its note), `docs/intent/README.md:54` (the router cell `fathom intent export --guard` generates line 86 from) | `third_party/agentic-kit/**` | guard scope, `internal/filter`: a `/**` suffix is everything under the directory | select (the edit scope of invariant I15) | all 21 of agentic-kit |
| B | `.fathom/rules/dependency-boundaries.json:6`, `:12` | `third_party/**/*.go` | the `from` glob of a dependency-boundary rule | select | the 5 Go files of agentic-kit |
| V | `docs/bench/readings/vb29-codefacts-m14.md:29` | `third_party/agentic-kit/{CLAUDE,AGENTS}.md` | brace list, prose in a reading | names | the `AGENTS.md` of agentic-kit (no `CLAUDE.md` is mirrored) |
| X | `internal/semantic/layers/obligations/layer.cue:35` and its schema copy (`corpus: exclude`), `Taskfile.yml:50`, `:100` (`find -not -path`), `scripts/check-merge-debris.sh:20`, `:32` (`case`, a `:!` pathspec), `scripts/clean-clone-check.sh:45`, `scripts/fmt-changed.sh:15` (`case`), `docs/bench/readings/self-use/2026-10-11-compiled-layer-staleness.md:45` (`:(exclude)`), `docs/layers.md:92` (prose of the exclude) | `third_party/**`, `third_party/*` | doublestar, `find -path`, bash `case`, git pathspec: each matches every file under `third_party/` | exclude | all 28, as files to skip |
| D | `.fathom/observations/O777.md:4`, `docs/bench/readings/vb29-codefacts-m14.md:51` | `third_party/{agentic-kit,app-kit}`, `third_party/*` | brace list, shell glob | names the two provider roots | none as files (the directory rows) |
| S | `cmd/fathom/ui/input.css:20` to `:37`, `scripts/ui-css.sh:37` to `:55` and `:79` to `:96`, `docs/app-kit.md:289` | `.../appkit/ui/<package>/*.go` | Tailwind `@source`, shell | select | none: no declared file of app-kit is a Go file |

Two facts about V (F214-R2 e): `needs` does not list it today, because the brace stops the run; and W6 says a
reading that lists provider files is one a caller should exclude. V is a brace list, a finite set of exact names,
so F214-R2 a does not reach it, and it is in no other slice row.

### Totals

| | app-kit | agentic-kit | Total |
|---|---:|---:|---:|
| Declared | 7 | 21 | 28 |
| Covered by a written pattern outside the provider (X included) | 7 | 21 | 28 |
| Covered by a positive pattern | 0 | 21 | 21 |
| Provable, the literal reading | 0 | 16 | 16 |
| Provable under F214-R2 a | 0 | 1 | 1 |

## The 28 declared files

Each file is written relative to its kit root. A file spelled from the repository root in this record would be
kept as a written path, and the declared count would fall. Columns: closure reasons, class of F179-R2, the line
that names it, the patterns that cover it, the positive ones, provable under the literal reading, provable under
F214-R2 a.

| Kit | File | Reasons | Class | Naming line | Covered by | Positive | Literal | F214 |
|---|---|---|---|---|---|---|---:|---|
| app-kit | `LICENSE.md` | d | provenance and identity | named by no file except the generated keep list | X | none | 0 | 0 |
| app-kit | `README.md` | d | provenance and identity | named by no file except the generated keep list | X | none | 0 | 0 |
| app-kit | `appkit/ui/docs/prose.css` | c | relative spelling (stylesheet import) | `cmd/fathom/ui/input.css:7`, `scripts/ui-css.sh:44`, `:66` | X | none | 0 | 0 |
| app-kit | `fathom-pack/README.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105`, `.fathom/observations/O1404.md:8`, `ADR.md:4029` | X | none | 0 | 0 |
| app-kit | `fathom-pack/layers/ui-appkit/KILL.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105`, `.fathom/observations/O1404.md:8`, `ADR.md:4029` | X | none | 0 | 0 |
| app-kit | `fathom-pack/layers/ui-appkit/layer.cue` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105`, `.fathom/observations/O1404.md:8`, `ADR.md:4029` | X | none | 0 | 0 |
| app-kit | `fathom-pack/layers/ui-appkit/prompt.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105`, `.fathom/observations/O1404.md:8`, `ADR.md:4029`; `.fathom/layers/ui-appkit/layer.cue:17` relative to the kit root (F188-R6) | X | none | 0 | 0 |
| agentic-kit | `AGENTS.md` | d | provenance and identity | named by no file except the generated keep list | G, V, X | G, V | 1 | 1 (V) |
| agentic-kit | `LICENSE.md` | d | provenance and identity | named by no file except the generated keep list | G, X | G | 1 | 0 |
| agentic-kit | `README.md` | d | provenance and identity | named by no file except the generated keep list | G, X | G | 1 | 0 |
| agentic-kit | `docs/project-intent/README.md` | include | include file | `third_party/agentic-kit.include:1` (the directory); directory named at `docs/intent/README.md:5` | G, X | G | 1 | 0 |
| agentic-kit | `docs/project-intent/adopt-prompt.md` | include | include file | `third_party/agentic-kit.include:1` (the directory); directory named at `docs/intent/README.md:5` | G, X | G | 1 | 0 |
| agentic-kit | `docs/project-intent/examples.md` | include | include file | `third_party/agentic-kit.include:1` (the directory); directory named at `docs/intent/README.md:5` | G, X | G | 1 | 0 |
| agentic-kit | `docs/project-intent/integration.md` | include | include file | `third_party/agentic-kit.include:1` (the directory); directory named at `docs/intent/README.md:5` | G, X | G | 1 | 0 |
| agentic-kit | `docs/project-intent/monorepo.md` | include | include file | `third_party/agentic-kit.include:1` (the directory); directory named at `docs/intent/README.md:5` | G, X | G | 1 | 0 |
| agentic-kit | `fathom-pack/README.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105` | G, X | G | 1 | 0 |
| agentic-kit | `fathom-pack/guard-pack.cue` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105` | G, X | G | 1 | 0 |
| agentic-kit | `fathom-pack/layers/agentic-kit-standards/KILL.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105` | G, X | G | 1 | 0 |
| agentic-kit | `fathom-pack/layers/agentic-kit-standards/layer.cue` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105` | G, X | G | 1 | 0 |
| agentic-kit | `fathom-pack/layers/agentic-kit-standards/prompt.md` | d | fathom-pack, reason (d) | the closure's (d) rule (the whole `fathom-pack/`); directory named at `docs/design/fathom-dir.md:105` | G, X | G | 1 | 0 |
| agentic-kit | `foundations/decision/conformance_test.go` | e | test read (a test walks the directory) | `scripts/kit-closure.sh:140` (TEST_READS); `internal/decide/hexagonal_test.go:34` (the directory) | G, B, X | G, B | 0 | 0 |
| agentic-kit | `foundations/decision/decisiontest/conformance.go` | e | Go file a declared test imports | the decisiontest import of each declared `conformance_test.go` (`foundations/decision/conformance_test.go:10`, kit-relative) | G, B, X | G, B | 0 | 0 |
| agentic-kit | `foundations/decision/llm/conformance_test.go` | e | test read (a test walks the directory) | `scripts/kit-closure.sh:140` (TEST_READS); `internal/decide/hexagonal_test.go:34` (the directory) | G, B, X | G, B | 0 | 0 |
| agentic-kit | `foundations/decision/openai/conformance_test.go` | e | test read (a test walks the directory) | `scripts/kit-closure.sh:140` (TEST_READS); `internal/decide/hexagonal_test.go:34` (the directory) | G, B, X | G, B | 0 | 0 |
| agentic-kit | `foundations/decision/typesafe/conformance_test.go` | e | test read (a test walks the directory) | `scripts/kit-closure.sh:140` (TEST_READS); `internal/decide/hexagonal_test.go:34` (the directory) | G, B, X | G, B | 0 | 0 |
| agentic-kit | `foundations/evidence/evidence-producer/schema.cue` | e | test read (by path) | `scripts/kit-closure.sh:141`; `internal/semantic/producers_test.go:187` (path joined at run time) | G, X | G | 1 | 0 |
| agentic-kit | `foundations/quality/scenario-bank/schema.cue` | e | test read (by path) | `scripts/kit-closure.sh:142`; `schema/labs/schema_test.go:56` (relative spelling) | G, X | G | 1 | 0 |
| agentic-kit | `go.work.sum.upstream` | d | provenance and identity | named by no file except the generated keep list | G, X | G | 1 | 0 |

Class totals: provenance and identity 6, include file 5, fathom-pack 9, test reads 6, a Go file a declared test
imports 1, relative spelling 1. They match F179-R2.

## Reopen triggers (F192-R3 d, F214-R6)

LX-69 reopens when:

1. a kit is added;
2. the declared count pinned by LX-69g (app-kit 7, agentic-kit 21, `declared_count` in
   `scripts/kit-needs-check_test.sh`) rises;
3. one unbuilt slice shows 10 or more provable files. For patterns it fires when patterns that are not directory
   names under F214-R2 a together prove 10 or more of the declared files. A check repeats the method above, and no
   tool computes it;
4. the "Revisit when" of ADR-120 fires.

## Exposure (F192-R3 e)

`bash scripts/kit-needs-check.sh --exposure` at the delivery tip still reads 28 declared files: app-kit 7,
agentic-kit 21, with 0 unexplained on both kits.

## Row

`{id: LX-69, oracle: lexical, path: docs/bench/readings/library-excellence/lx-69-non-go-references.md, pattern:
"^LX-69 verdict: CEILING$", needs: "LX-67,LX-69a"}`. LX-55 leaves the needs: no slice of LX-69 reads the occurrence
evidence of LX-55 (F192-R2 d).

## Not ordered

- Namers: no reader, so no naming line needs to count. The removal trial of the 9 pack files (F179-R3) stays owed
  if O1404 closes with no row for a pack read from a mirror (F192-R2 b).
- A full upstream tree: nothing is ordered. A directory rule for the builder is a documented future of ADR-120
  ("the include list grows past a handful of lines"), and it is not pre-built (F192-R2 c).
