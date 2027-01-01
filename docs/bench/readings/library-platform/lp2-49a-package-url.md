# LP2-49a: package URL from a pinned dependency edge

## Question

Does packageurl-python 0.17.6 parse and print back every URL the reader emits, unchanged?

## Method

`calibration/oracles/lang-library/lp2-49a/record.py` reads the source files of the
subjects in `subjects.json` at their pinned revisions with `fathom-lang deps`. It
parses and prints each distinct URL and writes `record.json`.
`TestPackageURLsRoundTripReferenceParser` reads each recorded target and version
again and compares the result with the printed form.

## Result

| Ecosystem | Distinct URLs |
|---|---|
| Go | 177 |
| npm | 69 |
| Cargo | 78 |
| Total | 324 |

The parser changed none of them. External edges without a URL: 123 `unpinned` and
103 `ecosystem-unmeasured`. No subject produced `target-shape`. Only fixtures cover it.

## Replay on 2027-01-01

Packageurl-python 0.17.6 parsed and printed all 324 recorded URLs unchanged.
This replay uses the original URL set. LP2-49b subsequently withheld Cargo
identity, so the 78 Cargo rows describe parser behavior only.

The same parser returned seven additional fixture URLs unchanged.
Run `python3 calibration/oracles/lang-library/lp2-49a/record.py --fixtures-only`
with that version to regenerate `fixtures.json`. `TestReadPackageURL` requires
an exact match between the emitted fixtures and those parser results. They
cover an uppercase npm scope, a mixed-case npm name, an escaped exclamation
mark, build metadata, Go major-version and package subpaths and an uppercase
Go module path. They add nothing to the project counts.

The CUE output contract requires exactly one of `package_url` and
`package_withheld` on every external edge. It rejects both fields on other
resolutions. A caller validating older records that lack both fields must
regenerate those external edges to meet this contract.

## Limits

The round trip proves the URL form. It does not prove that the named package exists
in a registry or that the pin is what a build fetches. The npm name is lowercased while the
scope keeps its case. For example, `JSONStream` yields `pkg:npm/jsonstream@1.3.5`
at version 1.3.5. The URL alone cannot recover the spelling of a legacy name.
Use the edge's written target for that.
