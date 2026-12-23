# Recipe: inputs

## Claim
Every typed external input is listed with its position and pin class.

## Files a cell touches
The dialect's facts reader in pkg/lang, fixtures for each input form and pin class.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The tool's own parsed configuration at a pinned version.

## Exemplar tests
- `pkg/lang/github_actions_semantic_test.go` `TestLX26PinnedActionsFacts`
- `pkg/lang/dockerfile_facts_test.go` `TestDockerfileImageFacts`

Exemplar commit: 8603d1c79053

## Mutation that must fail
Class a moving reference as pinned. The pin class test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
