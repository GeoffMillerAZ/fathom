# Recipe: resources

## Claim
Resource attributes are read with their evidence, and an unread value is unknown with a reason.

## Files a cell touches
internal/iacfacts (route and reader), its CLI test, native fixtures.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The tool's own schema or parser over committed fixtures. No provider lookup or execution.

## Exemplar tests
- `pkg/lang/iac/read_test.go` `TestReadFileRoutes`
- `pkg/lang/iac/read_evidence_test.go` `TestResourceReadEvidence`

Exemplar commit: 395004db75a2

## Mutation that must fail
Report an unread attribute as absent. The evidence test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
