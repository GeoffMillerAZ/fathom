LX-44 verdict: PASS

E1 and E5 clear B2 on Go with zero disagreement (725 and 1,585 oracle positives), re-read after
round 1 with an E1 check that can now fail. B1 holds with 100 fixtures, zero wrong, every label
matched by a cold relabel. E2, E3 and E4 are claimed on
fixtures and git conformance only: the pinned corpus has fewer than 35 positives for each. The
generated git conformance set (round 2) holds 1,600 cases, 3,200 verdicts: 2,048 agree, 1,152
read unknown on a stated unread form, 0 diverge. No
holdout was run; one is owed.

Count (first section, committed before build): the Go `test` and Go `generated` cells clear the floor; every other ring 1 cell reads unmeasured.

## Pre-registration

Written before any product code and before grading.

- Rules graded: E1 to E8 of the LX-44 design note (issue #356). Classes `test`, `generated`,
  `vendored`, read value `undecided`, read status `unknown` (D1).
- K1 cell: ring 1 language by class. N is the count of oracle-positive files, E the count the
  exact core decides with the same class, coverage E/N. Floor 0.20, applied only where N is at
  least 35; below that the cell reads `unmeasured` with N as the reason.
- B1: at least 10 fixtures per exact rule (5 positive, 5 negative), labels written from the rule
  text before the code, zero wrong, every label re-read by a cold reviewer.
- B2: zero disagreement on at least 35 oracle-positive and at least 35 oracle-negative files, and
  coverage at least 0.20. A perfect run at n = 35 clears the Wilson 95 lower bound of 0.90
  (0.901). Below 35 positives the claim is fixtures only.
- B4: coverage at least 0.20 with N at least 35. B5: a rule that decides nothing fails B2.
- Pool, registered before grading: `calibration/corpus.yaml` at its tag refs and resolved shas,
  deduplicated by repository URL (80 repositories; `cli/cli` keeps the Go cohort pin
  `45ffa3c6`, `BurntSushi/ripgrep` keeps its Rust cohort pin). The Go cells use every pool
  repository that holds a `.go` file: the Go cohort (cobra, cli, prometheus) enlarged with the
  pinned repositories of other cohorts that hold Go modules (19 repositories, 43 modules,
  8,088 `.go` files). No holdout was run; one is owed.
- Oracles: Go generated, `go/ast.IsGenerated` on the parsed file. Go test, `go list -e -json`
  per module over every directory that holds a `.go` file, with `GOPROXY=off`, `GOWORK=off`,
  `GOFLAGS=-mod=mod` and the module cache filled first; positive is `TestGoFiles`,
  `XTestGoFiles` and the `_test.go` entries of `IgnoredGoFiles`. Attributes, `git check-attr -z
  --stdin --source=<pin> linguist-generated linguist-vendored` with `GIT_CONFIG_GLOBAL=/dev/null`,
  `GIT_CONFIG_NOSYSTEM=1` and an empty `HOME`.
- Versions in this VM: go1.27.3 linux/amd64 (the note names 1.26.3; the `go/ast.IsGenerated`
  and `go/build` file rules read here are unchanged between them), git 2.43.0.

## Count (K1)

| Language | Class | N (oracle positive) | E (exact core, same class) | Coverage | Cell |
|---|---|---:|---:|---:|---|
| go | test | 1,585 | 1,585 | 1.000 | over the floor |
| go | generated | 725 | 725 | 1.000 | over the floor |
| go | vendored | 0 | 0 | n/a | unmeasured, N = 0 |
| java, c, cpp, csharp, python, javascript, typescript, rust | generated | 0 | 0 | n/a | unmeasured, N = 0 |
| c | vendored | 1 | 0 | n/a | unmeasured, N = 1 |
| java, cpp, csharp, python, javascript, typescript, rust | vendored | 0 | 0 | n/a | unmeasured, N = 0 |
| java, c, cpp, csharp, python, javascript, typescript, rust | test | not counted | 0 by construction | n/a | unmeasured (D5 debt, C3) |

- Go test: 3,556 oracle-negative files. 2,947 files sit outside any `go.mod` module (2,838 of
  them in `docker/cli`, whose root carries `vendor.mod`, not `go.mod`) and 100 under `testdata`
  (2 of them named `_test.go`): the oracle gives no verdict and they leave N.
- Go generated: 7,363 oracle-negative files, 0 parse errors, 0 files that match only through
  block-comment text (the named `go/ast.IsGenerated` divergence class is empty on this pool).
- Go vendored: no pool module has both `go.mod` and `vendor/modules.txt` at its root. The only
  `vendor/modules.txt` (`docker/cli`) sits beside `vendor.mod`, so the native tool reads no
  vendor tree there and E4 does not apply.
- Non-Go `generated` and `vendored`: an author-written attribute is the only native signal, so the
  attribute census (K2) is the count. Ring 1 non-Go hits: one C file marked
  `linguist-vendored` (swift-nio), through a pattern with a `/`, which E6 does not admit.
- Non-Go `test`: no runner-collection harness was built in this lane. The exact core decides no
  non-Go test file, so E is 0 for every such cell whatever N is; per D5 those cells read
  `unmeasured` with a debt row that C3 closes, and the floor is applied only to the cells the
  exact core claims.

## Census (K2, descriptive)

| Signal | Count |
|---|---:|
| Pool repositories with a `.gitattributes` file | 35 of 80 |
| `.gitattributes` files | 80 |
| `.gitattributes` files with a `linguist-generated` or `linguist-vendored` line | 4 |
| of those whose every linguist line E6 admits | 1 (`nestjs/nest`, `package-lock.json`) |
| `[attr]` macro lines | 0 |
| Other attribute lines (ignored by E6) | 303 |
| Files carrying `linguist-generated` set | 52 (50 Go in gqlgen, 2 lock files in nest) |
| Files carrying `linguist-vendored` set | 2 (swift-nio) |
| Go files with the E1 line before the package clause | 725 |
| Go modules with `vendor/modules.txt` beside `go.mod` | 0 |

The 50 gqlgen Go files carrying `linguist-generated` all carry the E1 line too. Their attribute
source uses patterns with `/`, so E2 reads `unknown` for them and E1 decides them.

## Decision at the floor

The Go `test` and Go `generated` cells have N at least 35 and coverage 1.000, over the 0.20 floor.
No measured cell is under the floor, so the first bundle (E1 to E8) is built.

## Build

The exact core lives in `internal/repofacts/fileclass.go` (D4): `NewFileClasser` over a bounded
`FileClassTree` (`RootTree` reads through `os.Root`, refuses a non-regular file and any name
that resolves outside the root) and `Classify`, which returns every matched rule with its
class in rule order, `primary` (E2, E3, E1, E4, E5), the conflict flag, explicit attribute
negations and each failed read with its reason. Classes `test`, `generated`, `vendored`; read
value `undecided`; `unknown` is a read status (D1). The library runs no tool, no git and no
network; the oracles below run only in opt-in tests.

## Bars

| Bar | Rule | Sample | Result |
|---|---|---|---|
| B1 | E1 to E6 | 100 fixtures after round 2 (89 after round 1, 77 before); at least 5 positive and 5 negative per rule (`TestFileClassFixtures`), plus E7 conflicts and E8 values | zero wrong; a cold reviewer given only the rule text relabelled all 89 after round 1 and agreed on all 89, and relabelled the 11 round 2 fixtures from round 2's rule text and agreed on all 11 |
| B2 | E1 generated, Go | 725 oracle positive, 7,363 oracle negative, 8,088 files | zero disagreement, 0 unknown, 0 block-only files (counted only when the comments that make `go/ast.IsGenerated` true are all `/*` comments; any other oracle-only file fails the check, `TestFileClassE1GradeCatchesALineMiss`); coverage 1.000; Wilson 95 lower bound 0.9947 (positives), 0.9995 (negatives): PASS |
| B2 | E5 test, Go | 1,585 oracle positive, 3,556 oracle negative; 2,947 without a verdict (outside a module, `testdata`) | zero disagreement; coverage 1.000; Wilson 95 lower bound 0.9976 and 0.9989: PASS. Name agreement with `go list` holds by construction; the informative splits are small: 2 `_test.go` files under `testdata` (no oracle verdict, E5 says not test), 0 `_` or `.` prefixed `_test.go` names, 14 test files under `_`-prefixed directories (both say test) |
| B2 | E2 generated, E3 vendored | corpus N under 35 for every ring 1 language | fixtures only; git conformance (`git check-attr -z`, isolated config) on every admitted fixture: 98 verdicts on git 2.54.0 after round 2 (78 on git 2.43.0 after round 1, 60 before), zero disagreement; generated set (round 2): 1,600 two-line cases, 3,200 verdicts on git 2.54.0, 2,048 agree, 1,152 unread, 0 diverge |
| B2 | E4 vendored, Go | corpus N = 0 | fixtures only |
| B4 | floor | Go test, Go generated | coverage 1.000 at N 1,585 and 725 |

Reproduce: `FATHOM_FILECLASS_CORPUS=<checkouts> go test ./internal/repofacts -run TestFileClassCorpusOracle -v`
(module cache filled first, `GOPROXY=off`) and `FATHOM_FILECLASS_GIT=1 go test ./internal/repofacts -run 'TestFileClassGitConformance' -v`
(the generated set's checked-in answers are compared with the reader on every run, and with the
git on PATH under `FATHOM_FILECLASS_GIT=1`).

## Round 1 (review of pull request 380)

Six fixes, each with a failing test first: git's token parse (`-linguist-generated=true` is
unset, `!linguist-generated=x` unspecified); state kept apart from value (`=`, `=unspecified`,
`=unset` read unknown with the value in the reason); `primary` withheld behind an unknown rule
ahead of the first match, and `ConflictUnknown` set while a rule reads unknown; the E1 block-only
count made able to fail; E4 on every regular file under a Go vendor root; `core.ignorecase` named
among the unread sources.

Re-read on the same pool (80 repositories, pins as above, go1.27.3, git 2.43.0): the E1 and E5
cells are unchanged (725 / 7,363 and 1,585 / 3,556, zero disagreement, 0 block-only files, 0
`go list` failures). K2 is unchanged: no pool attribute line uses a token form items 1 and 2
changed. E4 still has no pool positive. The `primary` change is visible: 681 of the 2,597 pool
files with a match now withhold `primary` (372 in gqlgen, 309 in cli/cli), because their root
`.gitattributes` uses a pattern outside E6, so E2 and E3 read unknown ahead of E1 and E5.

## Round 2 (review of pull request 380)

Item 1, failing test first: git's `parse_attr_line` drops a whole line when any token's name
(after one leading `-` or `!`, before the first `=`) is empty, starts with `-`, holds a character
outside `A-Z a-z 0-9 - . _`, or starts with `builtin_`; the reader skipped only the bad token. It
now drops the line and counts it ignored. The line split follows `read_attr_from_file` and
`parse_attr_line` exactly where it was found short: a quoted pattern is C-unquoted and its tokens
start after the closing quote, a first-line BOM is dropped, a line ends at a NUL byte, a line of
2,048 bytes or more is ignored. Eleven fixtures (100 in all), each checked against git 2.54.0.

Item 2, convergence (F21-R8). The generated set takes 40 line forms: for each of
`linguist-generated` and `linguist-vendored`, the token forms `attr`, `-attr`, `!attr`,
`attr=true`, `attr=false`, `attr=x`, `-attr=x`, `!attr=x`, an invalid name (`foo@bar`), a
`builtin_` name, a second valid attribute (`text`), a trailing comment, `--attr` and a bare `-`,
on `*.go`, and the pattern forms quoted (`"*.go"`), leading `!`, trailing `/`, a literal base name
and an `[attr]` macro line; plus a line naming both attributes and a line using the macro. Every
ordered pair is a root `.gitattributes` over `a.go`: 1,600 cases, 3,200 verdicts, git's answers
checked in at `internal/repofacts/testdata/fileclass_gitconf.golden` (git 2.54.0, isolated
config). Every case either states git's answer or reads unknown with a reason.

| Reader | Agree | Unread | Diverge |
|---|---|---|---|
| before round 2 (round 1 head) | 1,684 | 1,152 | 364 |
| after item 1 | 2,048 | 1,152 | 0 |

The 364 divergences before round 2 are one mechanism, item 1's line drop, across five forms: an
invalid name (109), a `builtin_` name (109), a trailing comment (109), `--attr` and a bare `-`
(37). After item 1 none remains, so (c) did not trigger and no form joined the unread list for a
divergence. The unread forms stand as E6 states them: a pattern outside the admitted grammar
(quoted, a leading `!`, a trailing `/`, any other `/`, any glob but `*.ext`), an `[attr]` macro
line anywhere in the tree, and a value other than `true` or `false`; the 1,152 unread verdicts
all come from these. By git's answer: `set` 371 agree / 245 unread, `unset` 265 / 75,
`unspecified` 1,094 / 742, `true`, `false` and `x` 106 / 30 each.

The answers are pinned to git 2.54.0: git 2.43.0 does not reserve `builtin_` names, so it keeps
a line the newer git drops. The corpus oracle was not re-run in round 2; E1 and E5 read no
attribute line and are unchanged, and whether item 1 moves any pool file's `primary` is not
measured.

## Matrix states (D5, proposed)

Go: `partial` (E1 to E5, E1 and E5 proven on the corpus). Other ring 1 dialects: `partial` for
`generated` and `vendored` (E2 and E3, fixtures and conformance), `unmeasured` for `test` with a
debt row C3 closes. Not registered in this lane: see below.

## Owed

- A holdout reading.
- Registering the fact in the capability matrix and exposing it from `pkg/lang` (D5). Both
  reach `internal/repofacts` from `pkg/lang`, which pushes `TestLangClosure` over its 80-package
  budget (81); the same budget blocks moving `langclass`'s Go marker scan (raw lines, 4 KiB) onto
  E1 in this lane. That needs a ruling on the budget or on where E1 lives.
- Non-Go `test` cells need runner-collection harnesses (C3).
