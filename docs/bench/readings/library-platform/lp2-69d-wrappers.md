LP2-69d verdict: PASS

# LP2-69d: the wrappers read by the native tools

Every clause of the bar holds on macOS arm64, Linux amd64 with glibc and Linux amd64 with musl. macOS was run on a local
machine. Both Linux records come from the workflow `.github/workflows/wrappers-reading.yml`, GitHub Actions run
51866156789 on commit `f9e6f3508` of main.

Scripts, pins and records are in `calibration/oracles/lang-library/lp2-69d/`.

## Installs

| Platform | Run | Commands equal to the bare binary | Foreign archives refused |
|---|---|---|---|
| macOS arm64 (`darwin-arm64`) | yes | 23 of 23 | pip 3 of 3, npm 3 of 3 |
| Linux amd64 glibc (`linux-amd64-glibc`) | yes | 23 of 23 | pip 3 of 3, npm 3 of 3 |
| Linux amd64 musl (`linux-amd64-musl`) | yes | 23 of 23 | pip 3 of 3, npm 3 of 3 |

On each platform pip 26.3.1 installed the wheel with `--no-index` into a fresh virtual environment. npm 11.21.3 installed
the main and the platform tarball with `--offline` and a fresh cache. Every record states that the network was off.

| Platform | Python | Node |
|---|---|---|
| `darwin-arm64` | 3.15.2 | 24.21.0 |
| `linux-amd64-glibc` | 3.12.3 | 22.23.5 |
| `linux-amd64-musl` | 3.14.11 | 24.24.0 |

Each command was compared on the bytes of standard output and the exit code, three ways: bare, pip and npm.
Standard error was not compared.

The archives are proof builds of version 0.0.0. Their notices file is a placeholder, so they are not for distribution.

## Types

TypeScript 5.9.3 and mypy 2.5.0, both `--strict`.

| Measure | tsc | mypy |
|---|---|---|
| Golden files accepted, of 49 over 27 schemas | 49 | 49 |
| Seeded wrong documents rejected, of 78 over 26 schemas | 78 | 78 |

The type checks were repeated on macOS arm64 on 2027-01-02. The 49 files
contain 101 documents. The new file, `deps-coverage-mixed.jsonl`, has a
header and three coverage rows. It sorts before `deps-rows.jsonl`, so
the three wrong documents for this schema now exercise `grounds` and
`family` on a coverage row. Both files are checked for acceptance.

A separate check assigned the default and `-script-edges` rollup reports
to `Rollup` in both languages. Both tools accepted the omitted field and
the literal `true`. Both rejected `false` and the string `"true"`. These
cases are outside the golden totals. The install readings above are unchanged.

The wrong documents are 26 with a wrong type, 26 with a missing required field, 25 with an unknown enum member and 1 with
a second wrong type, for the one schema with no enum. The script picks the positions in document order with sorted keys.
`closure-go-packages` has an enum that its golden never reaches, so no wrong document was seeded for it.

Two goldens are not documents as committed:

- `dialects.json` holds type names where the document holds values. The output of `fathom-lang dialects` was checked in
  its place.
- A measured level is pinned as a placeholder. It was replaced with one level before the check.

17 committed JSON goldens have no published schema, so no type covers them. `records/types.json` names them.
