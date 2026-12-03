# LX-47 CycloneDX inventory export

Verdict **PASS for the T27 inventory slice**. The T28 corpus supplied
467 traced components and 283 canonical package URLs across 35 documents. The initial inventory stops remain in scope.

## First census

LAND-63 supplied 371 named inventory occurrences of 371 across the 13
published dependency subjects. The named share was 100 percent and cleared
the 20 percent build floor. After grouping within trees, the first
population had at most 121 distinct reference identities. The 357 Actions
entries comprised 123 commit pins and 234 unknown pins. The 14 images
comprised 12 tag pins and two untagged references. The five baseline LX-27
controls contributed 15 named of 15 entries in their separate test receipt.
The 20 preliminary source slices contributed 190 named of 192 entries.
Both scoped readings retain their declined and withheld sites.

| Subject | Files read | Occurrences | Stops |
| --- | ---: | ---: | --- |
| cobra | 66 | 11 | binary 1, unclassified 8, vcs-metadata 1 |
| go-cli | 978 | 29 | binary 8, file-byte-limit 1, unclassified 111, vcs-metadata 1 |
| prometheus | 1,541 | 70 | binary 9, file-byte-limit 1, unclassified 246, unreadable 3, vcs-metadata 1 |
| fastapi | 2,557 | 73 | binary 176, unclassified 99, vcs-metadata 1 |
| flask | 235 | 20 | binary 5, unclassified 103, vcs-metadata 1 |
| attrs | 141 | 39 | ambiguous 1, binary 6, unclassified 36, unreadable 1, vcs-metadata 1 |
| fp-ts | 431 | 2 | binary 1, unclassified 6, vcs-metadata 1 |
| rxjs | 1,308 | 7 | binary 121, unclassified 43, unreadable 5, vcs-metadata 1 |
| react-bootstrap | 629 | 3 | binary 2, unclassified 18, vcs-metadata 1 |
| eslint | 2,362 | 61 | binary 42, unclassified 168, unreadable 6, vcs-metadata 1 |
| openlayers | 2,325 | 36 | binary 427, file-byte-limit 5, generated 1, not-regular 2, unclassified 118, unreadable 3, vcs-metadata 1 |
| webpack | 0 | 0 | inventory-limit 1 |
| headlessui | 478 | 20 | binary 1, unclassified 23, vcs-metadata 1 |
| fathom | 0 | 0 | inventory-limit 1 |

The first census read this repository at
`6b08a2242ff081f8446b0421d8824521d3c3f1d5`. It and webpack stopped before
reading any files. T28 registered 14 whole supplemental trees prior to
grading. That replay produced 438 traced components and 254 canonical
package URLs in 28 documents. Its native name comparison matched 190 of
190 components. The 200-component minimum stopped that replay at BR5.
Under T28-R3 the full Python packaging and remaining TypeScript scopes
were [registered](../../../../calibration/oracles/lang-library/lx47-sbom/br5-supplement.md)
before the next grade, which matched 198 of 198 names. The complete
[pinned Rust cohort](../../../../calibration/oracles/lang-library/lx47-sbom/br5-rust-supplement.md)
was registered before the final grade. Both prior replays and every stop
accompany the reading. The [preregistration](../../../../calibration/oracles/lang-library/lx47-sbom/preregistration.md)
records the exact cohort scopes. The command's bounded-read outcomes and
the corresponding native acceptance totals are in the relay receipts.

## Enlarged replay

| Bar | Reading |
| --- | --- |
| BR1 Schema | 35/35 corpus bills valid. 335 invalid mutations rejected. |
| BR2 Trace | 467/467 components have a source path and positive line. The replay compares the full source occurrence multiset with inventory. |
| BR3 Package URL | 283/283 corpus URLs round-trip exactly. Corpus URLs include 223 GitHub and 60 Docker. Separate fixtures contribute 10 Docker, 10 GitHub and 10 generic URLs. |
| BR4 Completeness | 0 false complete declarations across 23 subjects with native GitHub names. |
| BR5 Names | 219/219 GitHub components matched a name in the pinned parser's output over its accepted files. |
| BR6 Scanner | 35/35 corpus bills accepted offline. The 94 versioned GitHub PURL and version pairs match exactly. |
| BR7 Determinism | Three byte-identical reads per corpus subject and three creation orders across five fixture trees. Inventory and bill agree on withheld multiplicity. |
| BR8 Credentials | Five negative and clean wire controls. The original masked URL wire and direct credential-shaped references remain covered. |
| BR9 Aggregate | Twelve explicit complete and incomplete cases, including an inventory-limit stop, partial input evidence and unsupported dialects. |

BR4 and BR5 use the native GitHub parser for written remote names. It
accepted 271 workflow or action files and
rejected 1. Docker and generic names
have no corresponding native name comparison in this reading. OSV accepts
the whole CycloneDX document while version matching covers GitHub Actions.
It supplies no version match for Docker images or generic chart
components. Terraform locators and unsupported forms carry absent PURLs
and explicit reasons. Across the 35 corpus bills, seven inventory sites
were withheld and 184 named components omitted a package URL. All 35
compositions reported incomplete within their stated input scope. A slash-bearing Terraform locator remains
unversioned without an inferred generic namespace.

## Cold controls

The standalone token-shaped Terraform source is withheld with its typed
reason. An Actions tag containing a hash retains its authored version and
a canonical package URL. A reusable workflow in a written `.github`
repository retains the commit pin and subpath. A written 32-byte BLAKE3
digest appears in the image version, the CycloneDX hashes and the package
URL. These controls use the same schema and pinned package URL parser.
The convergence fixtures also exercise a synthetic GitHub token inside a
Terraform locator, an AWS-shaped locator beside an ordinary one, an Actions
tag beginning with a hash, and a reusable workflow path containing a plus
sign. The credential check uses the finite literal families of the
repository guard before grouping. Each affected occurrence carries its
withholding reason and a safe path and line. The receipt omits entity
and fact text. Paths with a recognized credential shape are omitted
from withholding and coverage stops. The implied provider and unsafe
filename controls require the whole bill to omit the matched bytes.
The ordinary provider and locator remain. The workflow keeps its exact written commit
with an explicit package URL omission. The leading hash round-trips
through the pinned package URL serializer. All cold fixtures stay outside
the corpus totals.

Before grading, the manifest must match the frozen subject and revision
registration. The verifier compares written versions against inventory
even for components without a package URL. Both webpack and Fathom must
retain the preregistered root `inventory-limit` subtree stop in the
independent inventory and in the bill, and both bills read incomplete.

## Contract and residual

This is a projection of the inventory's authored image, action, Terraform
and Helm entries. Each component's immutable key uses its exact written
identity and preserves every site. CycloneDX image version uses the written
tag first, then the digest. The Docker PURL uses the written digest when
available. Supported hashes are independently encoded. A digest the format
cannot represent has a hash omission reason. Source-local defaulted values
carry their authored provenance. The bill retains its written reference and
reports unsupported, unproven and withheld input evidence.

The package and dependency graph steps stay open under F36 and ADR-063.
The CLI uses the existing standalone JSON path and CycloneDX's standard
wire instead of a first-party envelope. The opt-in replay adds no Go module
and default validation retains the public golden and emitted-field checks.
