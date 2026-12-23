# LP2-77: test conservation in the library

Measured 2026-12-23 on fathom history up to commit `24b0a5c06`, over 3493 non-merge commits that change Go files.

## Agreement with the internal detector

`view.ReadTestConservation` was run beside `integrity.Check` on each commit and its parent. Every base test was treated as guarded. The kinds compared were deleted, renamed, weakened and skipped, by path and base line.

| Kind | Internal findings |
|---|---|
| deleted | 7032 |
| renamed | 175 |
| weakened | 118 |
| skipped | 5 |

There is one disagreement, the same before and after the wrappers moved onto the library. Commit `f3915040d`, `internal/analysis/impact/testgap.go` line 69: the internal detector reports a deleted test for a function that is not in a `_test.go` file. The library reads `_test.go` files only, so it does not report it. On `_test.go` files there is no disagreement. No file of these commits read as unknown.

## Labelled removals

A label is a `-func Test` line of a `_test.go` diff whose name no `_test.go` file of that commit declares. Labels come from diff and grep text, not from a Go parser.

- 6942 labels over the range.
- 32 sit inside a string literal of the old file, so they are not tests.
- Of the other 6910, all are found: 6904 as removed and 6 as renamed.

`pkg/lang/view/testdata/conservation/removals.tsv` pins the 131 labels of the 102 commits that have at most three. `TestReadTestConservationFindsLabelledRemovals` reads them from git history.

## Limits

- Two tests whose bodies differ only in identifier names have the same hash. A removed test with such a twin in the changed files reads as renamed. The internal detector does the same.
- A test moved into a file the change does not touch reads as removed.
- Assertion and skip detection is by call name.

## Closure

`pkg/lang/view` still imports only `pkg/lang` and the standard library. `go/ast`, `go/parser`, `go/scanner` and `go/token` are standard library, and `TestViewClosure` passes with no change to the package budget.
