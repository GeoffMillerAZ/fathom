# LP2-48c: input slots of GitHub Actions

## Question

Is every `env` entry of a workflow, job or step, and every `with` entry of a
step, read as a fact with the class the native parsers give it?

## Method

`calibration/oracles/lang-library/lp2-48c` lists the entries of each workflow
and action with GitHub's `@actions/workflow-parser` 0.3.61. It classes each
written value with the expression parser of actionlint v1.7.12. It compares both
with `fathom-lang extract`, file by file, over the subjects in `subjects.json`.

```
cd calibration/oracles/lang-library/lp2-48c
go run . -v -tools <dir holding node_modules> -fathom-lang <binary> -checkouts <dir>
```

`TestGHASlotsAgreeWithNativeParsers` holds the fixtures to the native answer:

```
go run . -tools <dir> -record ../../../../internal/extractor/testdata/ghaslots
```

## Result

| Subject | Entries | Secret refs | Literals | Expressions | Read unknown | Absent | Disagree | Extra |
|---|---|---|---|---|---|---|---|---|
| cli/cli | 158 | 26 | 70 | 62 | 0 | 0 | 0 | 0 |
| pytorch/pytorch | 1229 | 106 | 496 | 627 | 0 | 0 | 0 | 0 |
| open-telemetry/opentelemetry-demo | 151 | 6 | 88 | 57 | 0 | 0 | 0 | 0 |
| actions/starter-workflows | 19 | 1 | 17 | 1 | 0 | 0 | 0 | 0 |
| Total | 1557 | 139 | 671 | 747 | 0 | 0 | 0 | 0 |

The bar of 400 entries, 100 secret references, 100 literals and 100 other
expressions is met. No entry read unknown, against a limit of 0.05.

## Not compared

- 16 pytorch files are skipped as generated. `extract` says so for each file.
  They hold 2012 native entries.
- The parser rejects one pytorch file, so it has no truth.
- Secret names and the mixed mark are not graded. They rest on fixtures.

## Limits

- `mixed` means the value is not exactly one secret reference. `a || b` over two
  secrets is mixed.
- A value that reads the whole `github` context reads unknown, because that
  context holds the token.
- `env` of a job container or service is not read.
