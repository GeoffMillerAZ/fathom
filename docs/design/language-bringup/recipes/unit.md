# Recipe: unit

## Claim
Each file is a member of the unit that the native listing puts it in. No unit cell is proven yet, so the exemplars below come from the module fact.

## Files a cell touches
The dialect's reader, a fixture with two units and one file outside both.
Also pkg/lang/capabilities.json, lx-1-evidence.json and the changelog note.

## Oracle kinds that may prove it
The language's own unit or package listing over pinned subjects.

## Exemplar tests
- `internal/extractor/tsextract_module_test.go` `TestModuleSymbolOnlyWhereTheManifestNamesIt`
- `pkg/lang/capabilities_test.go` `TestCapabilitiesDefaultCodeFacts`

Exemplar commit: 7767696c3b15

## Mutation that must fail
Move one file to the wrong unit. The membership comparison must fail.

## A written ceiling needs
The construct that cannot be decided, why no oracle or reader can decide it, a test that shows the unknown with its reason, and the measured share it covers.
