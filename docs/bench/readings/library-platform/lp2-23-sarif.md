# LP2-23 reading: the SARIF writer

The renderer moved from `internal/verify` to `pkg/lang/export`. `internal/verify` keeps `renderSARIF` and
`RenderSARIFRun` as wrappers.

## Measured

- Gate SARIF is byte-equal before and after. `TestGateSARIFBytesMatchGolden` holds it to a golden that the
  renderer wrote before the move. The golden covers gate refusals, a strict unknown, provenance, no provenance
  and no results. It is a constructed input, not a run of `fathom verify` over this repository's plans.
- The vendored OASIS SARIF 2.1.0 schema accepts the output of `export.WriteSARIF`, `boundaries --sarif` and
  `review -sarif` (`TestWriteSARIFPassesSchemaValidator`, `TestBoundariesSARIF`, `TestReviewSARIF`).

## Not proven

- GitHub code scanning acceptance was not checked. No sample was uploaded. Results about no one file (an empty
  rule scope, a limit hit, an unknown property) carry no location. GitHub documents a location as required, so it
  may reject or drop them.
- Strict `fathom verify` on `proof-credibility.md` and `portable-receipts.md` was not run.
- A removed file's result names a path of the old tree.
- `check -sarif` is not built. It stays with `library-excellence.md#LX-3`.
