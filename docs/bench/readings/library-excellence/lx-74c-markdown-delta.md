LX-74c development verdict: PASS

# LX-74c Markdown section delta

This comparison admits unique flat Markdown section identities. Both
nonempty versions need usable section evidence. A matched section can
change level, body, or both. A level change requires equal written
heading text after removing the line ending, leading spaces and
opening hash run. A missing body hash requires an empty written body.
A retitle emits a removal and an addition. A move keeps the same
section identity and emits no entry. Each Markdown delta includes one
`<document>` residual for the source outside its sections.

## Native population

The CommonMark 0.31.2 instrument was verified at public LAND-167
`d617635ec58d23782cb01337d0c97981bb2cfc05`. All 14 source blobs and
both pinned runtime digests match the native census. The instrument
reads the first-parent Markdown history at each subject pin, with
each modified `.md` file compared against the first parent. The kit
pool uses the 23 registered kit pin commits and contributes 490
revisions at 275 paths.

| Cohort | Public pin | Files | Native sections | Usable sections | Added | Removed | Changed |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| book | `4717cec4ba387b4925cff394d71e3d95fb36476b` | 746 | 10,088 | 7,510 | 153 | 134 | 1,581 |
| docusaurus | `f37f9035584917a97a260b91fc2842cba4f8b94f` | 380 | 38,132 | 37,844 | 97 | 127 | 380 |
| reference | `8ae7bb4e14595acba232a957446c440066bafeb3` | 466 | 10,363 | 10,345 | 32 | 32 | 1,044 |
| community | `1b20e8f66c13f35a59b690958610bdcac51ae93a` | 357 | 10,379 | 9,488 | 68 | 42 | 418 |
| kit | 23 kit pin commits | 490 | 11,416 | 10,768 | 305 | 161 | 906 |
| Pooled | | 2,439 | 80,378 | 75,955 | 655 | 496 | 4,329 |

Usable-side native admission was 94.50%. Nine revisions had a
generated skip. Container and setext headings were the natural
whole-file fingerprint withholds. The census found 6 attested
level-only changes and 7 changes with one empty body. One
reorder-only revision was silent. The 64 revisions with changes
outside sections size LX-74p. The 50 populated headingless sides
size LX-74r. The 42 native retitle pairs size LX-5b. Heading-path
identity is LX-74d.

## Development bars

| Bar | Outcome |
| --- | --- |
| B1 | Both ways agreed on all 2,439 history revisions. 4,329 changes, 655 additions and 496 removals. Both short strata reached 30 with 24 level-only supplements and 23 empty-body supplements. |
| B2 | The signature and body change regions match the native region sets. Ten level changes with rewritten closing hashes and ten with rewritten URL userinfo produce only identity residuals. |
| B3 | Every section on the native and SDK sides matched by name and line range. Exact node byte spans agreed. Generated skips produced only the source coverage and partial residuals. |
| B4 | All 25,813 repeat-identity endpoint occurrences in history stayed in `unknown-occurrence`. |
| B5 | All ten corrupted witnesses were rejected, including an equal pair presented as changed and a body hash absent from a nonblank span. |
| B6 | 28 frozen native document projections passed through the view tests, plus the two added M8 residual fixtures. Exact-path and stdin CLI checks passed. The final CRLF pool has 15 terminator-only pairs and 15 pairs with a body edit on both-CRLF snapshots. Ten empty-heading and ten BOM fixtures withheld. |
| B7 | The Go replay on 1,027 revisions matched its prior bytes. The Python native replay on 1,436 revisions plus 80 seeds matched the prior grade with zero disagreements. Existing Go and Python output goldens pass. |
| B8 | 50,589 of 80,378 native section endpoints (62.94%) were answered by exact identity and region evidence. 183 of 2,439 modified files (7.50%) carry only residuals. 227 files emit zero entries, including files with equal pairs. |

The first CRLF replay exercised 30 line-ending-only pairs. The frozen
correction retains 15 such pairs and adds 15 before-and-after CRLF
pairs with a written body edit. Those additional witnesses were
hashed before their product replay. Both readings agree with their
native witness. The registered seed for the repaired pool is 7463.

The native witness SHA-256 for the final grade is
`4dde52309ab80b6c409773ed2ffe2c9370f1b33ad07614341fd6375d8df04025`.
The independent holdout and Markdown capability records remain owed.

2026-12-13: LX-74f changed the delta for files with a heading held in a
list. Such a file is now read in part instead of withheld whole
([LX-74f development reading](lx-74f-markdown-list-headings.md)).
