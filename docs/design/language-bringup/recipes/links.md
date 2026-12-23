# Recipe: links

## Claim
The set of the dialect's structural link forms is read, and each local target is resolved or unknown.

## Files a cell touches
The dialect's reader in pkg/lang, the view operands, fixtures for each link form.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The tool's own resolved configuration, or a fixture that lists every link form.

## Exemplar tests
- `pkg/lang/docker_compose_semantic_test.go` `TestLX22ComposeTreeUsesDeclaredBuildAndLayerPaths`
- `pkg/lang/reports_test.go` `TestHelmTemplateReportsWhatItDoesNotRead`

Exemplar commit: 840586100f78

## Mutation that must fail
Skip one link form. The fixture for that form must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
