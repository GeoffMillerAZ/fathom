# LP2-155: CSS fingerprints and delta

A selector's fingerprint is its own tokens, the tokens of its rule's block and the preludes around it. A custom
property's is its name, its value and the preludes around it. Comments are dropped. Whitespace counts only where CSS
may read it. A rule with a `//` outside a string or url, or a brace pair only a template writes, has no fingerprint.
A file with an unclosed comment, string or block has none at all.

## Proof

Test: `TestCSSFingerprintAgreesWithPostCSS` in `internal/extractor/cssfingerprint_test.go`. It reads 1500 seeded edits
of three hand-written style sheets, recorded by `calibration/oracles/lang-library/lp2-155/record.js`. postcss 8.5.35
judges each edit by the declarations in the edited rule or custom property.

| Edits | Count | Same fingerprint |
|---|---|---|
| A declaration changed | 715 | 0 |
| No declaration changed (layout and comments) | 785 | 785 |

## Limits

- The style sheets are hand-written. No public project was read.
- The edits stay inside a rule. A change of the enclosing at-rules is covered by `TestCSSFingerprint`, not by postcss.
- Keyframes and Tailwind names have no fingerprint.
- Values are kept as written, so `#FFF` and `#fff` differ.
- A digest is unkeyed, so it is no confidentiality control.
