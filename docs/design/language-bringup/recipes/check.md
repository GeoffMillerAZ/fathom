# Recipe: check

## Claim
Native syntax problems are reported for the enrolled files with a position.

## Files a cell touches
cmd/fathom-lang/check.go, its schema, the dialect's parser, seeded fixtures.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native parser or validator of the language at a pinned version.

## Exemplar tests
- `cmd/fathom-lang/check_test.go` `TestCheckDiagnosticsAndStrictExit`
- `cmd/fathom-lang/check_test.go` `TestCheckUnmeasuredRingOneSyntax`

Exemplar commit: 1bccfb775dff

## Mutation that must fail
Seed one syntax error and discard the dialect's diagnostics. The strict exit test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
