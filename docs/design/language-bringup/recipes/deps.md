# Recipe: deps

## Claim
A standalone dependency reader is admitted: its edges are right and what it cannot read is unknown.

## Files a cell touches
pkg/lang/deps (reader and admission list), fixtures, a reading under docs/bench/readings.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The language's own build or module lister over pinned development subjects.

## Exemplar tests
- `pkg/lang/deps/python_test.go` `TestPythonDependencyAdmission`
- `pkg/lang/deps/tsjs_test.go` `TestTSJSDialectAdmission`

Exemplar commit: 82d5de1cbdb8

## Mutation that must fail
Drop one import form. The edge comparison must report a missing edge.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
