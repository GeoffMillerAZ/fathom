# Recipe: docspan

## Claim
A public symbol carries the span of its bound documentation and never a wrong one.

## Files a cell touches
internal/extractor doc span code, the dialect's extractor, a fixture of the doc shapes, a reading.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native AST's doc attachment over frozen pinned populations.

## Exemplar tests
- `pkg/lang/lx6_docspan_test.go` `TestLX6GoDocSpans`
- `pkg/lang/lx6_docspan_ts_test.go` `TestLX6DocSpanFixtures`

Exemplar commit: fb75bbabcf54

## Mutation that must fail
Bind a comment across a blank line. The fixture test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
