LP2-69d verdict: MISS

# LP2-69d: the wrappers read by the native tools

The verdict is MISS because two platforms were not run: `linux-amd64-glibc` and `linux-amd64-musl`. This machine has no
container host. The missing half is the workflow `.github/workflows/wrappers-reading.yml`, which a person starts. It has not run yet.
Everything run here met the bar.

Scripts, pins and records are in `calibration/oracles/lang-library/lp2-69d/`.

## Installs

| Platform | Run | Commands equal to the bare binary | Foreign archives refused |
|---|---|---|---|
| macOS arm64 (`darwin-arm64`) | yes | 23 of 23 | pip 3 of 3, npm 3 of 3 |
| Linux amd64 glibc (`linux-amd64-glibc`) | no | not measured | not measured |
| Linux amd64 musl (`linux-amd64-musl`) | no | not measured | not measured |

pip 26.3.1 installed the wheel with `--no-index` into a fresh virtual environment. npm 11.21.3 installed the main and the
platform tarball with `--offline` and a fresh cache. The network was off under `sandbox-exec`. Python was 3.15.2 and Node
24.21.0. Each command was compared on the bytes of standard output and the exit code, three ways: bare, pip and npm.
Standard error was not compared.

The archives are proof builds of version 0.0.0. Their notices file is a placeholder, so they are not for distribution.

## Types

TypeScript 5.9.3 and mypy 2.5.0, both `--strict`.

| Measure | tsc | mypy |
|---|---|---|
| Golden files accepted, of 48 over 27 schemas | 48 | 48 |
| Seeded wrong documents rejected, of 78 over 26 schemas | 78 | 78 |

The wrong documents are 26 with a wrong type, 26 with a missing required field, 25 with an unknown enum member and 1 with
a second wrong type, for the one schema with no enum. The script picks the positions in document order with sorted keys.
`closure-go-packages` has an enum that its golden never reaches, so no wrong document was seeded for it.

Two goldens are not documents as committed:

- `dialects.json` holds type names where the document holds values. The output of `fathom-lang dialects` was checked in
  its place.
- A measured level is pinned as a placeholder. It was replaced with one level before the check.

17 committed JSON goldens have no published schema, so no type covers them. `records/types.json` names them.
