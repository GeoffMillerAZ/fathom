# Recipe: read

## Claim
The standalone reader dispatches the dialect and reads its files. It does not claim complete extraction.

## Files a cell touches
pkg/lang/dialect (manifest and classify rule), internal/extractor (the reader), a sample in pkg/lang/dialects_test.go.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
A level reading from the language loop, or one classified sample read through the public Reader.

## Exemplar tests
- `pkg/lang/dialects_test.go` `TestEveryListedDialectReadsASampleOfItsOwn`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: 9bde2c0aae6d

## Mutation that must fail
Drop the dialect's classify rule. The sample test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
