# Recipe: span

## Claim
Each public symbol carries the line range of its declaration.

## Files a cell touches
The dialect's extractor in internal/extractor, a fixture, the span reading under docs/bench/readings.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The native parser or AST of the language, compared symbol by symbol over pinned subjects.

## Exemplar tests
- `pkg/lang/jenkinsfile211_test.go` `TestJenkinsfile211PublicDispatch`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: 473cd2920dee

## Mutation that must fail
End every range one line early. The range test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
