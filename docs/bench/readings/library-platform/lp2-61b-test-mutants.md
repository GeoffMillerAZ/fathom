# LP2-61b Go test mutants under the Go toolchain

Read on 2026-12-23 with go1.27.4 on darwin/arm64.

## Method

- Modules: `golang.org/x/mod` v0.42.0, `golang.org/x/text` v0.43.0, `github.com/spf13/cobra` v1.10.2.
- Test files are those `go list` builds on the platform, in packages that pass `go vet` and `go test` unchanged. No package was excluded.
- Sample rule: for each module, operator and place, the first mutants in the order of the SHA-256 of module, file, operator and offset. 40 outside a function literal and 20 inside one.
- One mutant at a time, through `-overlay`, three at once. The run took about 2 minutes.
- `add-skip`: `go test -json` shows one test or subtest logging from the inserted line and then skipped.
- `drop-assertion`: `go/ast` counts exactly one failure call statement fewer in the file.
- Record: `calibration/oracles/lang-library/lp2-61b/records.jsonl`, written by `record.go` beside it.

## Result

| Operator | Mutants run | In a function literal | `go vet` passed | Seen |
|---|---|---|---|---|
| add-skip | 180 | 60 | 180 | 180 |
| drop-assertion | 180 | 60 | 180 | 180 |

`TestGoTestMutantsUnderGoToolchain` lists the recorded files again. It checks that each recorded mutant is still the same bytes and that test conservation reads it as its class, `skipped` or `weakened`.

## Sites and refusals

Counts over every test file of the sample frame, not only the sample.

| Module | add-skip edits | test-already-skips | drop-assertion edits | not-the-tests-testing-t |
|---|---|---|---|---|
| x/mod | 159 | 16 | 392 | 1 |
| x/text | 448 | 24 | 688 | 11 |
| cobra | 299 | 1 | 598 | 0 |

- `x/mod` also reads `fuzz-target-not-listed` for 2 files.
- `x/text` reads `imported-helper-not-read` 17 times, counted once per file: a test is handed to a package outside the standard library that is not a known assertion library.
- `test-already-skips`: the test already calls a skip, so test conservation would not report a new one.
- `not-the-tests-testing-t`: a failure call on a `testing.TB`, a logger or another value.

## Change from the row

The empty function is `func(...interface{}) {}`, not `func(...any) {}`. The first run used `any`. Cobra declares go 1.15, where `any` does not exist, and `go vet` failed on its `drop-assertion` mutants.

## Not proven

- `spread-call`, `shadowed-receiver`, `assertion-library`, `unnamed-testing-parameter` and `reread-differs` do not occur on these modules. Hand-written fixtures exercise all but the last.
- Assertion libraries are known by import path: quicktest, qt, is, gomega, gocheck and any path ending in `assert` or `require`. A dot import of one reads `dot-imported-assertions`. A helper reached through a field, or one in the same module path without a dot, is not seen.
- The run result of a `drop-assertion` mutant is not claimed.
- Fuzz targets and suite methods are not listed.
- A top-level helper function that takes a `testing.T` is not a test, so it has no site.
- The offline test reads the modules from the module cache and downloads one only when it is absent.
