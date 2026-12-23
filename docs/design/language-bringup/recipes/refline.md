# Recipe: refline

## Claim
Each emitted reference carries its line. Unnamed callable and malformed occurrences are counted.

## Files a cell touches
internal/extractor/calllines.go and the dialect's extractor, the rows and extract schemas.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native compiler or AST call positions over the comparable build scope.

## Exemplar tests
- `pkg/lang/lx10_refline_test.go` `TestLX10CallSiteLines`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: fd4a3c8daa21

## Mutation that must fail
Report the enclosing declaration line instead of the call line. The site test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
