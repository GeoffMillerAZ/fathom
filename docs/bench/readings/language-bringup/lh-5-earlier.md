# LH-5. Earlier Go and Python versions

The [pilot](lh-2.md) retains its original results. This second trial at
f915d8db7 adds two release boundaries using the same construct files,
independent controls and a fresh read of their declarations. A cohort
covers its enrolled examples at its lower bound. Its grade makes no
whole-language or runtime claim.

## Go 1.24 through 1.25

Go 1.27.3 with a 1.23 language setting accepted a generic alias. That
answer alone cannot distinguish the releases. The default Go 1.23.12
type checker specifically required the experiment for both the example
and a held-out map alias. The default Go 1.24.4 checker accepted both.
Both checkers accepted a non-generic alias and diagnosed assigning a
boolean to an integer. Both used go/types with Config.GoVersion set to
their own version. The reader exposed List and Lookup without errors.

These results match the [1.23 preview](https://go.dev/doc/go1.23#language)
and [1.24 release](https://go.dev/doc/go1.24#language). Only the lower
boundary was exercised in the native trial. The CLI grades both 1.24 and
1.25 against it and leaves 1.27 outside the table.

## Python 3.5

CPython 3.12.11 and 3.9.6 each ran 32 cases twice. The four grammar
settings ran from 3.4 through 3.7. The two parsers agreed on async/await,
a held-out async iteration, annotations, a plain assignment and malformed
syntax. Both rejected async/await and iteration in 3.4 mode with a
feature-specific diagnostic and produced the expected nodes from 3.5 on.
The reader returned f and drain as functions. The CLI grades 3.5 as proven.

The [grammar setting](https://docs.python.org/3.12/library/ast.html#ast.parse)
is approximate. In the four tests of formatted strings at 3.4 and 3.5,
3.12.11 produced a formatted value where 3.9.6 rejected the syntax.
Retain both answers. The 3.6 through 3.7 cohort stays unmeasured even
though annotation checks agreed. The 3.0 through 3.4 cohort lacks an
earlier grammar control. Neither interpreter ran historical code.

## Replay

Use the scripts in `calibration/oracles/lang-library/lh-5-earlier/` from
the repository root. Compare output with `pkg/lang/testdata/lh-5-earlier/`.

- Run `python -IBS calibration/oracles/lang-library/lh-5-earlier/python_modes.py`
  with each recorded interpreter and compare with its python-VERSION.json.
  The script compares two complete trials before returning either result.
- On Apple Silicon macOS with CPython 3.12 or later and external TMPDIR,
  put the two [archives](https://go.dev/dl/) in release.sha256 in a private
  directory. Run `python3 -IBS calibration/oracles/lang-library/lh-5-earlier/go_modes.py DIRECTORY`
  and compare with go.json. The script checks the archive digests and runs
  the probe twice per version without installing a toolchain.
- Run `go test -race -count=1 -run 'Test(PilotCohortEvidence|FactsEarlierCohorts|FactsPilotBoundaries|DialectsPrintsCohorts)$' ./pkg/lang ./cmd/fathom-lang`.
