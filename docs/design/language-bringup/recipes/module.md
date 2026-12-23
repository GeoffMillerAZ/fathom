# Recipe: module

## Claim
Each file has a module symbol where the manifest names it.

## Files a cell touches
The dialect manifest, the module pass in internal/extractor, a default Reader fixture.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
A fixture that lists the expected module symbol per file.

## Exemplar tests
- `internal/extractor/tsextract_module_test.go` `TestModuleSymbolOnlyWhereTheManifestNamesIt`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: 7767696c3b15

## Mutation that must fail
Remove the capability from the manifest. The fixture test must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
