LP2-52b verdict: PASS

# Native output identity, 2026-12-28

The comparison base is `990070792`. Its embedded schema directory is identical
to the one at `85cb2ce75` used for the comparison. On Darwin arm64, Go 1.27.3,
`fathom-lang schema -compat DIR` exited 0 with `coverage.schemas_compared` 64,
77 current schemas and an empty `payload.breaks`. The 13 new schemas cover
existing commands and modes that previously had no catalog entry.

`TestEveryNativeOutputCarriesTheEnvelope` checks the classifications against
the dispatch switch, registered verbs and all schema names. It exercises
document, header and headerless paths. The seeded command runs also check
identity on real reports and generated files, including the package record.
The cookbook validates the new forms against their published schemas.
`IdentifyDocument` is the function on the command path. The former plan
anchor, `Envelope`, was the type of the compatibility report. The edge starts
at `cmdExtract` because the unqualified name `main` resolved to 579 symbols.
The verifier independently confirmed reach from `cmd/fathom-lang/main.main`.

A comparison of the changed CLI output fixtures against the base found 55
that differed only by the two top-level fields or header fields. The 56th,
the dependency tree companion, also changed the digest of its transport.
The row reconstruction tests check the transport against the stored digest.
Legacy archive resume keeps the original header bytes in the running digest.

The schema name is the short catalog id. The tier is the schema's `x-tier`,
independent of an existing symbol's evidence tier. Native documents get no
new wrapper. Headerless streams, text, the dependency pair array, SARIF,
CycloneDX, the JSON-RPC transport and schema definitions retain their own
formats. Neither provenance nor coverage is inferred.
