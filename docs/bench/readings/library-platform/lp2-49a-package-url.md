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

## Limits

The round trip proves the URL form. It does not prove that the named package exists
in a registry or that the pin is what a build fetches. Encoding cases the subjects
do not hold, such as an upper-case npm scope, rest on fixtures.
