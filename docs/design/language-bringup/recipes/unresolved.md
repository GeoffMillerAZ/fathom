# Recipe: unresolved

## Claim
References the reader saw and could not bind are reported with a position and a ground.

## Files a cell touches
The dialect's reader, its report path in pkg/lang, a fixture with one unbindable reference.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native resolver or a hand-listed fixture that names every unbound position.

## Exemplar tests
- `pkg/lang/dockerfile_facts_test.go` `TestDockerfileSemanticFacts`
- `pkg/lang/reports_test.go` `TestHelmTemplateReportsWhatItDoesNotRead`

Exemplar commit: 13b759cc6267

## Mutation that must fail
Drop one unbound reference silently. The report test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
