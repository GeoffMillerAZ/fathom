LX-44 count: the Go `test` and Go `generated` cells clear the floor; every other ring 1 cell reads unmeasured.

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
