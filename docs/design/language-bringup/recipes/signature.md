# Recipe: signature

## Claim
Each declaration carries a signature that holds no literal value.

## Files a cell touches
The dialect's extractor, pkg/lang/redact.go and doc.go, a public fixture.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native AST for the declaration text. Redaction is proved by a seeded literal that must not appear.

## Exemplar tests
- `pkg/lang/literals_test.go` `TestSignatureCutsAtTheFirstQuote`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: 0246e0e41a3a

## Mutation that must fail
Remove the quote cut for the dialect. The seeded literal must reach the output and fail the test.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
