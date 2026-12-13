LX-74d count: N2 answers 25,763 of 25,813 usable repeat endpoints (99.81%) after FIX 1; the T85 GO stands. The T139 holdout reads inconclusive and final at its first native check (T140). Plan row LX-74d stays unchecked.

# LX-74d Markdown heading paths: the native count and its corrections

The native-only N1 to N7 count of note LX-74d (ruling T67-R2), read by
ruling T85, its two superseded diagnostics, the T85-R4 repair, and the
counts the FIX 1 changes to P1 and D4 move. No product code decides a
number here. The holdout of T67-R3 stays sealed: no figure below reads it.

## Inputs

- Pool: the LX-74c development pool, 2,439 modified Markdown file
  revisions. Subjects and pins as in the LX-74c reading: book
  `4717cec4ba387b4925cff394d71e3d95fb36476b` (746), community
  `1b20e8f66c13f35a59b690958610bdcac51ae93a` (357), docusaurus
  `f37f9035584917a97a260b91fc2842cba4f8b94f` (380), reference
  `8ae7bb4e14595acba232a957446c440066bafeb3` (466), and the 23 kit pin
  commits of this repository (490). Selection by
  `calibration/oracles/lang-library/lx74d-holdout/lx74d-freeze.py`. The
  selection without its local clone roots has SHA-256
  `f071bbc2188bd44602b9a0355694fd7916f78a83809ca2c2459f6bd01b960ae4`. All 823
  commit and tree pairs of the T85 source freeze reproduce, and the unique
  blobs are 950, 478, 419, 590 and 722 per subject.
- Native side: `lx74d-native.cjs` over the LX-74a instrument
  (`t53-native.cjs` SHA-256
  `ec1cf1587c9e6e55a48c71c2c0d322c07e7c4199bdd6cd9abbf6539a38fa36bc`,
  `skip.cjs` `aae2ec800ddb7fd27686042c189eaa14cd13e57ed98a1d9559d5d960fd9909ea`),
  CommonMark 0.31.2 (tarball
  `da3b40eb5a06824b4618ed5a2964bec3f4e6a95fd3dd904715f9293c777828f1`,
  installed from the lockfile), Node v24.21.0 from the vendor archive. The
  T85 reading used a packaged build of the same Node version with a different
  executable digest. With the r1 sources, this setup reproduces the T85-R4
  aggregate byte for byte (below), so the build difference moves nothing.
- Counter: `lx74d-count.py`. At FIX 1 its SHA-256 is
  `8f4116eab648c7ba203ae20ff52e89f64ef0f84acbcdbd81bad6d61c830167ef` and
  `lx74d-native.cjs` is
  `c75eeb1e0dfd2d9a4199e2083ce78aaf7f0d4dd68e35427b24a9ff11b719859e`.

## Runs and what changed after each

| Run | Aggregate SHA-256 | N1 usable / all | N2 answered | Changed after it |
| --- | --- | ---: | ---: | --- |
| Diagnostic r3 freeze, reconstructed | `a92125504a5f637db5043d4a7849468adcfe93cb33da477dcdde43b2ed3d10e3` | 25,813 / 25,853 | 25,763 (99.81%) | P1 tiling added (freeze r4) |
| Diagnostic r4 freeze, reconstructed | `cf849dcc51757e67cf88e8a1ff085e830fd87a05567f287801f9426d12c8b4eb` | 25,813 / 25,853 | 0 (0%) | span end from the heading line to the node's last line (freeze r5) |
| T85 count, r7 freeze | `2b6781ed97dc0a1831060401c74344b263591f07e0573b1212d8dfda713ae38f` | 25,813 / 25,853 | 25,678 (99.48%) | B8 written-heading and generated-skip repair (T85-R4, freezes r8 and r9) |
| T85-R4 repair | `f7458f634cdaa799f0f161287057cefeb61aa0b525944b9a52f2e937a19ab6a2` | 25,813 / 25,853 | 25,678 (99.48%) | FIX 1: P1 accepts a preamble, D4 path keys are the reported names |
| FIX 1 | `a92125504a5f637db5043d4a7849468adcfe93cb33da477dcdde43b2ed3d10e3` | 25,813 / 25,853 | 25,763 (99.81%) | none |

T85-R2 records that two diagnostic runs were read before the span-end
correction and the final freeze. Their outputs were not part of the
delivered record, so the two rows are reconstructions: the r1 counter with
the one difference each freeze names. r3 had no tiling test. r4's spans
ended at the heading line, so no populated side tiled. The r3
reconstruction equals the FIX 1 aggregate byte for byte. On this pool,
tiling fails on no usable side once a preamble is allowed. Freezes r6 and r7
changed only N4, N5 and N7 reporting and the tier-flip tiling, and the r7
aggregate is the T85 count.

## The T85 count (r7) and its reading

N1 reproduced the 25,813 usable repeat endpoints of LX-74c bar B4, with 40
more on setext sides withheld whole (25,853 in all). N2 answered 25,678 of
25,813 (99.48%) against the line of 80%, 0.33 points under the K3
path-unique share of 99.81%. Without the N3 move pairs it answered 96.32%.
T85 read GO.

N6, which T85-R3 did not accept, is resolved by T85-R4 outcome (a). The
counter departed from the landed LX-74c B8 rule in two places. It misread 34
level-only pairs with equal written headings under M8 (68 endpoints: book
36, community 6, docusaurus 24, reference 2). It counted the 648 kit
endpoints of generated-skip sides as `no-fingerprint` residuals. Repaired
with failing-first controls (`test_lx74d_b8_reconciliation.py`), the
baseline reproduces 50,589 of 80,378. The path-tier N6 then read 76,267
(94.89%). N1 to N5 and N7 did not move.

T85-R5, the row's known noise: 408 same-name pairs with equal bodies read as
one true `removed` and one true `added` each, 816 of the 1,519 path-tier
rows. 401 of them sit under exactly one changed ancestor at equal depth, 2
change depth and 5 change several ancestors or none. LX-5b is sized from the
401. After FIX 1 the 408, 401, 2 and 5 are unchanged. The row total is
1,449, so the share is 816 of 1,449 (56.3%): 85 tiling residual rows left
the tier, 15 of their pairs became statements and the rest clean pairs.
Without the 40 setext rows the count script labels as tiling (next
section), the share is 816 of 1,409 (57.9%).

## Counts FIX 1 moves

P1 accepts a preamble or front matter before the first heading. The r1
counter required the first span to start at byte zero. The D4 change is in
the product: the native side already keyed paths by the reported names, so
no native count moves for it. Old (T85-R4) to new (FIX 1), pooled:

| Figure | T85-R4 | FIX 1 |
| --- | ---: | ---: |
| N2 answered usable endpoints | 25,678 (99.48%) | 25,763 (99.81%) |
| N2 without N3 pairs | 24,862 (96.32%) | 24,947 (96.65%) |
| gap to the K3 path-unique share | 0.33 points | 0.00 points |
| clean pairs, endpoints | 24,256 | 24,314 |
| `changed` body, endpoints / entries | 82 / 41 | 106 / 53 |
| `added` | 567 | 569 |
| `removed` | 773 | 774 |
| `unknown-identity` from tiling, endpoints | 125 | 40 |
| path-tier rows | 1,519 | 1,449 |
| path-tier statements | 1,381 | 1,396 |
| N4 tier-flip outcomes | 9 added, 10 removed, 1 tiling | 9 added, 11 removed |
| N5 depth 0 / 1 / 2 / 3 | 8 / 14 / 25,694 / 12 | 16 / 22 / 25,715 / 60 |
| N5 no-ancestor members | 8 | 16 |
| N6 path-tier answered | 76,267 (94.89%) | 76,352 (94.99%) |
| N6 residual-only files gaining a statement | 12 | 18 |

Per subject, N2 now reads community 97 of 97 (was 54), docusaurus 24,500 of
24,500 (was 24,484), kit 1,140 of 1,190 and reference 26 of 26 (was 0). The
40 tiling endpoints left are the 40 setext endpoints that N1 excludes. They
sit on unusable sides. P6 and the product handle those as on main
(`no-fingerprint`), but `lx74d-count.py` (lines 112 to 116, unchanged from
T85) counts any side that is not path-usable as tiling. The evidence ledger
below grades tiling `unknown-identity` as natural 0. The
50 unanswered usable endpoints are kit's path repeats (`unknown-occurrence`,
13 entries). Unchanged: N1, the N6 baseline 50,589, N3, N4 flips (20) and
the 105 name-tier silences, N5 hazards (all 0), N6 no-entry files (0), N7
(0 invalid UTF-8, no unclassified outcome). B6 reruns the LX-74c census:
K8 container 114 and setext 14 before, container 114 and setext 8 after, no
new cause.

## Build bars on development inputs (FIX 2)

The product at FIX 1 against the native witness, over the 2,439 pool
revisions, 309 seeded cases and 87 authored cases. `lx74d-evidence.py` runs
the candidate and main builds of `_adapter/delta.go`. Each returns the delta
document as the exact bytes `json.Marshal` emits, each entry's bytes, and the
two door results the view was given, marshalled before the view runs. The native document is
`lx74d_predict.py`. The aggregate (`evidence.json`) has SHA-256
`243bd6d91783bcd1c704d62734371272e9571ec058f177298723618cf8c50817`, the seed
file `8a174b27b39eea7b6b2e3f2d923b14b7a2bab9e18e6a9eae38c9c0f9cbafedbe`
(seed 7474, unchanged from FIX 1) and the authored-input file
`c8a7074dc9b56cdf9fb49ccecf914ff294c4f6f08869b71fb82546cf4755c870`. Two
runs wrote all three files byte for byte. Mismatch receipts are plain JSON.
There were none. Instrument SHA-256 as committed: `lx74d-evidence.py`
`4724ce7bbbbd83515b07f18ddacd01a40058a53a83a6199a3c7b23f35e78b7b2`,
`lx74d_predict.py`
`4d622809f4a51d220b6c68aa908f94737a6b3e17a57c126429e78d2454aa3b8a`,
`_adapter/delta.go`
`b888f256b917d54df488ef3ccc7400944809f8d5b0b26d51aed362e248125586`,
`lx74d-b4-parity.py`
`23a276611d1a85c9fa29d1f1441094476f5f3d4cc11d7202f37479ffe648618a`.

Build binding. The candidate adapter was built from the product source of
`4aaf03ce7e48f40eb6751e5294a1f6e3aa84f701` (tree
`6a41f28fbc867db27b451955c5098352b9dff5d2`), binary
`4d72c9b6415d1465dfa0f94ac3ca26cfa8c782a51dc29055a9fea2889a66d561`. The main
adapter was built from `26521f2cda23fc5a679f84b5d7c2329438829c47`, binary
`d400abacc991eb15c4541974dfa283ac9f2cea6889d778b30bbd17713808ad42`. The FIX 1
record wrongly said the FIX 1 build commit
`ed7c4fff4b1ac85ee47099c08cadf046b4d3b1ec` had the same tree as the
delivered fix commit. It does not: `ed7c4fff4` has tree
`e76ec09532221122661106f6d5cb0779d9002c67` (also the tree of the re-authored
`7f081aa30e54d11638ef041808d955523895b38d`), and the delivered
`66946c8c80008007068492cec307cc451506cc0d` has tree
`69d051e398e75af34bed84d6c311da7942abdcb0`. The two differ only in
`test_lx74d_b8_reconciliation.py` and the change note. `pkg/`, `cmd/`,
`internal/`, `go.mod` and `go.sum` are identical across `ed7c4fff4`,
`66946c8c8` and `4aaf03ce7`, and neither of the first two holds the adapter,
which was copied in from the working tree for each build. The LX-74c census
aggregate is
`66715d776b965f9a279a4baab9d036fb78976194a97e46b0e9706a3f3b50959f`.

- B1: the witness input holds every endpoint on a usable, path-usable side
  of door output, with public names: 75,955 pool endpoints on 4,510 sides,
  including all 25,813 usable path-tier endpoints (the N1 floor), and 80,464
  seeded. The file is byte-identical to the FIX 1 input (SHA-256
  `cc63b324c9bbe8873027fa86cff077b43b23771b59ff41da7e415a9f37a905d4`).
  `TestLX74dPathWitnessDevelopmentReplay` read it with zero mismatches over
  156,419 endpoints on 5,103 sides.
- B2: every product entry, in emitted order, with its full identity, and
  every residual, equals the native document. The native side attests eight
  fields of each record (`name`, `package`, `kind`, `signature`, `line`,
  `end_line`, and the node's `start_byte` and `end_byte`). Each emitted
  before and after record is also bound to the occurrence the door returned
  at the same node span: it must equal that symbol field for field (`key`,
  `canonical`, `tier`, both fingerprints, `fingerprint_withheld`, every node
  field and the rest). Its fingerprints must agree with what the native side
  attests: a signature digest, a body digest exactly when the written body is
  not blank, and in a changed pair, a different signature digest exactly at a
  level change and a different body digest exactly at a body change. The
  results are captured before the view runs, so a view that wrote into an
  input symbol would emit a record the door never returned. The control op
  `view-writes` does exactly that, and B2 rejects it: the control test fails
  under an adapter that captures the results after the view and passes
  under the committed one. Pool:
  6,876 of 6,876 entries (1,396 path-tier) and 11,258 bound records. Seeds:
  718 of 718 entries and 908 records. Authored: 14 of 14 entries and 14
  records. Zero missing, extra, different or reordered. The 9
  generated-skip revisions are handled as on main (P6) and graded against
  main's bytes.
- B3: 2,352 pool documents with no path-tier group are byte-identical to
  main's. In the 87 with one, every entry without `heading_path` is
  byte-identical to main's, and the residual counts reconcile with the
  witness reason by reason, `no-fingerprint` included. The document fields
  `path` and `partial` equal main's. The 284 seeded and
  87 authored path-tier documents and the 25 seeded whole documents agree too.
- Ledger: each N2 outcome and each fixture shape reaches 30 graded cases
  (table below). Natural cases come from pool history. Seeded edits of pool
  documents top up a short label, and clean pairs are not seeded. Authored
  inputs are a third top-up class beside the seeded edits (next item). A
  graded case counts toward every label it reads, so authored cases also add
  to labels that natural or seeded cases already cover, such as clean pairs
  and ancestor `unknown-identity`. Natural and seeded counts are unchanged
  from FIX 1.
- Authored: five labels cannot occur in door output: S12, S13, S14,
  `no-fingerprint` and tiling `unknown-identity`. They come from three
  conditions: a non-exact ancestor (S12), a non-exact path member (S13 and
  `no-fingerprint`) and a heading dropped by the caller (S14 and tiling
  `unknown-identity`). A usable side has every section exact, and the door
  drops no heading. They are graded
  through the view with authored inputs. Each input is a pool document and
  a copy. The adapter applies the authored edit to the door's result before
  the view reads it: it clears one section's signature fingerprint, or drops
  one section after the first. `lx74d_predict.apply_edits` gives the native
  side the same edit. The coverage is narrow:
  - 87 cases from three constructions: 30 for S12 (non-exact ancestor), 27
    for S13 (non-exact path member) and 30 for S14 (dropped heading).
    `no-fingerprint` is counted off the S13 and S12 cases, and tiling
    `unknown-identity` off the S14 cases. Three S12 cases also read S13.
  - Every edit is on side 0.
  - All 30 drop cases have identical before and after bytes.
  - None of the 14 authored entries is path-tier, so the authored cases
    grade residuals, not path-tier entries.
  - "Not exact" is reached only by an empty signature fingerprint, never by
    a withheld fingerprint, a missing body hash or a stray body hash.

| Label | Natural | Seeded | Authored | Graded |
| --- | ---: | ---: | ---: | ---: |
| `S01-repeat-two-parents` | 85 | 262 | 53 | 400 |
| `S02-repeat-one-parent` | 13 | 65 | 6 | 84 |
| `S03-level-skip` | 35 | 174 | 31 | 240 |
| `S04-ancestor-retitled-name-tier-sibling` | 2 | 37 | 0 | 39 |
| `S05-ancestor-relevelled-equal-text` | 0 | 30 | 0 | 30 |
| `S06-ancestor-relevelled-closing-hashes` | 0 | 30 | 0 | 30 |
| `S07-subtree-moved` | 5 | 49 | 0 | 54 |
| `S08-unique-before-repeated-after` | 11 | 49 | 4 | 64 |
| `S09-top-level-beside-nested` | 8 | 45 | 11 | 64 |
| `S10-two-ancestors-one-name` | 0 | 30 | 0 | 30 |
| `S11-ancestor-userinfo-altered` | 0 | 32 | 0 | 32 |
| `S12-ancestor-not-exact` | 0 | 0 | 31 | 31 |
| `S13-path-member-not-exact` | 0 | 0 | 30 | 30 |
| `S14-heading-dropped-by-caller` | 0 | 0 | 30 | 30 |
| `S15-added-name-under-other-path` | 41 | 62 | 0 | 103 |
| `S16-unusable-side` | 5 | 25 | 0 | 30 |
| `S17-no-repeat-control` | 2,338 | 0 | 0 | 2,338 |
| `added` | 42 | 62 | 0 | 104 |
| `changed:body` | 32 | 1 | 0 | 33 |
| `changed:both` | 0 | 30 | 0 | 30 |
| `changed:level` | 0 | 60 | 0 | 60 |
| `clean-pair` | 85 | 252 | 53 | 390 |
| `no-fingerprint` | 0 | 0 | 30 | 30 |
| `removed` | 7 | 81 | 0 | 88 |
| `unknown-identity-ancestor` | 0 | 62 | 31 | 93 |
| `unknown-identity-section` | 0 | 41 | 0 | 41 |
| `unknown-identity-tiling` | 0 | 0 | 30 | 30 |
| `unknown-occurrence` | 13 | 65 | 6 | 84 |
| `unusable-side-members` | 5 | 25 | 0 | 30 |

- B4: `lx74d-b4-parity.py` replays the LX-5a Go history (1,027 revisions)
  and the LX-54d Python development history (1,436 revisions) through
  both adapters, with zero byte differences.
- B5: all ten corrupted witnesses are rejected. Nine are applied to 30
  graded cases each. The userinfo-only element corruption is applied to the
  one seeded case with a URL ancestor. The record mutant, a path-tier
  entry's before-body fingerprint changed to another valid digest, is
  applied to 30 graded cases. B2 rejects all 30. The FIX 1 eight-field
  comparison accepted all 30. The document-field mutant (`path` set to
  `other.md` and `partial` to true in a path-tier document) is applied to 30
  path-tier cases. B3 rejects all 30. B2 alone accepts it.
- B6: the LX-74c census reruns with no new cause (above).
- B8: a second candidate run over all 2,835 requests is byte-identical.

## Holdout

No count above depends on holdout data. The holdout floors, admission,
seeding and checks are fixed by architect ruling T106. The T67-R3 holdout
was fetched under T139 and stopped at its first native check. Its reading
is the next section.

Development figures T106-R10 asks for, development only. They come from a
native-only pass (`lx74d-native.cjs` and `lx74d_predict.py`, no product
build) over the same 2,439 pool revisions, with the ledger's labels. The
pooled totals equal the ledger and N1 above.

| Subject | Revisions | Natural clean-pair cases | R4 j cases (`added` + `removed` + `changed` body + path `unknown-occurrence`) | Usable repeat endpoints | Same, capped at 200 a revision |
| --- | ---: | ---: | ---: | ---: | ---: |
| book | 746 | 0 | 0 (0 + 0 + 0 + 0) | 0 | 0 |
| community | 357 | 13 | 3 (0 + 1 + 2 + 0) | 97 | 97 |
| docusaurus | 380 | 38 | 43 (34 + 4 + 5 + 0) | 24,500 | 6,958 |
| kit | 490 | 28 | 43 (7 + 2 + 21 + 13) | 1,190 | 1,190 |
| reference | 466 | 6 | 5 (1 + 0 + 4 + 0) | 26 | 26 |
| Pooled | 2,439 | 85 | 94 (42 + 7 + 32 + 13) | 25,813 | 8,271 |

The cap binds in 32 docusaurus revisions and nowhere else. One fifth of the
capped supply is 1,654, so the R4 k floor is the lesser value, 1,000.

Provenance (ruling F207-R1 a): the pass behind this table is
`lx74d-holdout/split.py`, landed unchanged (SHA-256
`ba45f60804ffe61365b871d12e3e6f945401ac9cf2daccfa3027602560fd2c4c`). It ran
from the lane's scratch before it was committed.

Holdout entry point (rulings F204 and F207): `lx74d-holdout.py`, with the
stages `freeze`, `native`, `product` and `b1`. Every file it loads is listed
by digest in `holdout-sources.sha256`, whose SHA-256 is
`52074f3c3131b80891289e25174bb0c2e9adc0a062c179d505d2f697adf2fc81`. Each stage
refuses a mismatch before its first check and prints that digest first. The
operator compares it with this line. Its controls ran on development data and
made-up repositories only.

## Holdout reading, 2026-12-13: inconclusive and final (T139, T140)

The sealed run of T139 stopped at the first native check, on admission. Under
T63-R3, T106-R5 and T106-R6 b it reads inconclusive. It is not a pass and not a
fail. No product value was read, so it says nothing about the product. The
reading is final for this holdout (T140-R4). The rules fixed before the run
give no repeat for a stop at the first check, because F221-R7's one repeat
follows a change to a seeding generator, and seeding comes after this check.

The subjects at their registered pins, released by the foreman under T140-R5
after the F204-R7 search at `26521f2cd` and `3073bfaf9` found no registration for
another row (zero Git hits; 14 record hits, each the LX-74d enrollment, its
critiques or its own plan):

| Freeze name | Subject | Pin | Revisions | Repeat endpoints | On usable sides | On unusable sides |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| S1 | rubocop/rubocop | `23584ab19744a1327e4890a8013fae7e37cd5ff2` | 8 | 3,224 | 3,224 | 0 |
| S2 | getsentry/sentry-python | `72b6be09e891178ac438ed59dd74f01ff165ebe6` | 206 | 34,658 | 20,030 | 14,628 (42.21%) |
| S3 | apollographql/apollo-server | `75bd58a5f64f36ffe4c89184b8fc2d840ee45c88` | 185 | 7,802 | 6,557 | 1,245 (15.96%) |
| Pooled | | | 399 | 45,684 | 29,811 | 15,873 (34.75%) |

S2 alone holds 92.2% of the endpoints on unusable sides. The figures are the
first-check receipt's, by subject.

| Step | Time (UTC) | Result |
| --- | --- | --- |
| Fetch of the three registered subjects | 08:19:31 | 399 revisions frozen |
| First native check, admission | 08:24:47, exit 3 | 29,811 of 45,684 repeat endpoints on usable sides, 65.25%, against the floor of 70% |
| First native check, clean pairs | same | 268 against 30, held |
| First native check, natural statements | same | 249 against 30, held: 159 `added`, 80 with a changed body, 10 `removed` |
| First native check, capped endpoints | same | 19,079 against 1,000, held |

No seeding, second check, plan, adapter build, product run or B1 was reached.
The foreman verified both receipt digests: the first-check receipt
`93a83760229290e40881cb42891dfd62702dff1e715eb5f67bbe3f09f063f599` and the
aggregate `57b7ecd22f7f6cb5aa2bffe83781ada97b009326db86861ef3645098055d6661`.
The fetch receipt is
`3d871632be1a25be41dcad440a89d4295a0dc0d48492c8620b8c7ec0b9530da8`, and the
freeze list `3b3f9122973bbd601428ab9f07169ed71759a7e23626cf4a69cf6e70d02a3c24`.
The entry point printed the manifest digest
`52074f3c3131b80891289e25174bb0c2e9adc0a062c179d505d2f697adf2fc81` first,
equal to the one in the section above, and exited 3.

Receipts in `lx-74d-holdout-t139/`, byte copies of the released files, with
`SHA256SUMS`: `first-check.json`, `native.exit` and `native.stdout`. The native
stage wrote nothing to standard error. The freeze list is not copied: it holds
the operator's checkout roots. The release manifest is SHA-256
`6d56fa7b3fbd655ff06185b182296378507e88821e6bbe5bf9f5529180596c9f`.

What the stop shows about the instrument and the pool (T140-R3):

| | Repeat endpoints | On unusable sides | Share | Repeat endpoints per revision |
| --- | ---: | ---: | ---: | ---: |
| The three holdout subjects (399 revisions) | 45,684 | 15,873 | 34.75% | about 114 |
| The development pool (2,439 revisions) | 25,853 | 40 | 0.155% | about 11 |

The development pool did not represent the holdout. Its cause is studied in the
open under T140-R7, and no change to the instrument, the product or a generator
is made before the architect rules on that study.

A stated limit of the product (T141-R3, narrowed by LX-74f under T148-R7,
worded under T154-R6). Files whose headings include one in a block quote, or
one not written as an ATX line, are withheld whole, and the delta leaves a
revision unanswered when either side holds one. A heading not written as an
ATX line is a setext heading, or the key lines of a front matter block the
reader does not recognize (a changeset file with quoted keys). The native
witness counts that last case under its own class
`setext-after-unrecognized-front-matter`. The product has no class for it:
it withholds such a file whole as it does any setext heading. Pooled native
counts, as sides before and after: on the development pool, `container`
114/114 and `setext` 14/8; on the three spent subjects, `container` 29/31 and
`setext-after-unrecognized-front-matter` 3/3. Every other native class counts
zero on both. Since LX-74f, a file that holds a heading inside a list item is
read in part. The list-held heading reads `container-heading`, and a section
holding the first line of such a list keeps `no-exact-node`. The delta
answers a section around a list-held heading only where that heading changes
no heading path, name group or ancestor. Every other section around one,
candidates included, is counted as a residual and stays inside this limit.
That proves less than answering the sections whose identity depends on
whether list-held headings count.

Before LX-74f, on the three spent subjects, the oracle, which applies the
whole-file rule, counted 15,873 of 45,684 repeat endpoints in 31 of 399
revisions on such revisions. On the earlier development pool that rule
removed none. The [LX-74f development reading](lx-74f-markdown-list-headings.md)
answers 15,732 of those 15,873. The other 141 are in S3: 105 in sections
headed by a list-held heading and 36 in sections that meet a heading list.

The whole-file rule was the product's own since LX-74a (M7 and A4): the
reader withheld the file at `internal/extractor/mdextract.go:144-148`, and
the delta sent both sides to residual at `pkg/lang/view/delta_markdown.go:28-31`
and `43-44`, on main at `104e29a90`. The matrix cell for Markdown `delta`
has no line of stated limits. Its reason cites the LX-74f reading and says
in one sentence what that reading answers.

Custody at the fetch, in the foreman's words (`READING-T139-CUSTODY-AT-FETCH`,
audit SHA-256 `7e626a0c8f8e676d1551d5b4894961e74434c69b65c158953680429e9af8d252`):

> First sealed fetch started at 08:19:31.492978Z and three exact clean
> registrations were fetched. The incremental R4b audit finished at 08:15:06Z
> and the operator was cleared then. Actual fetch began about 4 minutes 25
> seconds later. I recounted accessible records through the actual fetch
> cutoff. The intervening interval adds no matching input or exposure. Treat
> the clearance-to-fetch delay as a procedural limit when reading the run
> record.

| Lane | Transcript files | Records through cutoff | Matching records before candidate landing | Matching records after landing through fetch | Matching tool inputs |
| --- | ---: | ---: | ---: | ---: | ---: |
| cap | 367 | 133,777 | 9 | 0 | 0 |
| god | 7 | 110,272 | 0 | 0 | 0 |

> The issued note was in both lanes' context before the baseline, candidate
> and instrument froze. No matching input was classified as network, local or
> unknown. The T137-R5 scope limits carry over. Histories, caches and index on
> the integration host are shared. One unreadable directory under the
> integration work roots remains unisolated after the allowed attempt. Git
> discovery pruned package cache trees and the configured caches were checked
> separately by name. Tools-a's daemon was unreachable and its accessible
> offline service list was empty. Backend-only sessions, memory, browser data
> and copies outside readable host transcripts were outside the scan.

A name read is not a breach (T138-R2). The nine matching records in lane cap
come from before candidate `c735bccaf` landed. The architect's approvals log
holds no read approval for lane cap from the fetch to T140
(`LX-T138-CAP-APPROVALS`, SHA-256
`e55d46ef8ab41f7f2dcb1776868e34f4c6e7847d21637146af0a71877e6b00b4`). The foreman
compared it with the protected paths of T138-R5 b: zero approvals, so zero
intersect a protected path (T138-R5 d).

The three subjects are spent for this row (T140-R5, under T106-R6 d). The
foreman's F204-R7 search cleared all three, and its T140-R5 handoff released
their checkouts, the freeze list and the native receipts to lane cap at
08:46:08Z. They are now in the row's development pool. The live capability
cell for Markdown `delta` cites the LX-74c holdout and claims nothing from this
one. A new holdout is owed for the row (T140-R8). It is registered by a later
ruling, after any instrument change lands and the development reading is taken
again on every development subject, these three included.

## Status

The count is a record. The T139 holdout reads inconclusive and final. Plan
row LX-74d stays unchecked until a new holdout, registered under T140-R8,
and its gate.
