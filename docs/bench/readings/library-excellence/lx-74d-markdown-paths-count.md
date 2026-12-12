LX-74d count: N2 answers 25,763 of 25,813 usable repeat endpoints (99.81%) after FIX 1; the T85 GO stands. Plan row LX-74d stays unchecked.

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

## Build bars on development inputs (FIX 1)

The product at FIX 1 against the native witness, over the 2,439 pool
revisions and 309 seeded cases. `lx74d-evidence.py` runs the candidate and
main builds of `_adapter/delta.go`. Each returns the delta document as the
exact bytes `json.Marshal` emits, plus each entry's bytes. The native document
is `lx74d_predict.py`. The aggregate (`evidence.json`) has SHA-256
`bbb72b128d82faa1a8197de4dc7e1621e97402e59bf936774043dc3e50e3cae9`, and the
seed file `8a174b27b39eea7b6b2e3f2d923b14b7a2bab9e18e6a9eae38c9c0f9cbafedbe`
(seed 7474). Mismatch receipts are plain JSON. There were none. Instrument
SHA-256 as committed: `lx74d-evidence.py`
`37b2d3ed683a0af695f0d781e10bfd43ec081d7290c2fa172262690b1e30fd98`,
`lx74d_predict.py`
`70a82c1993ab255a030d61f2b2bd3618ea155780bf8a3b0c49a53d421a959b40`,
`_adapter/delta.go`
`b2c080c56a1513db2ce0a67c580bc8154d61f19441861d0fa10d4ced7b48817b`,
`lx74d-b4-parity.py`
`23a276611d1a85c9fa29d1f1441094476f5f3d4cc11d7202f37479ffe648618a`. The
candidate adapter was built from FIX 1 commit
`ed7c4fff4b1ac85ee47099c08cadf046b4d3b1ec` (tree
`e76ec09532221122661106f6d5cb0779d9002c67`, the same tree as the
re-authored `7f081aa30e54d11638ef041808d955523895b38d`). Its binary is
`34eda0dab1c6c6412afe27c3471e4ae2cd6dea2aa55c0bfa3c6817ce099fc0ee`. The main
adapter was built from `26521f2cda23fc5a679f84b5d7c2329438829c47`, binary
`659199e5a9fa368fdb9a74b2934a6fedcb5ee5ed1dde3e4103fa0ec45f835ec8`. The LX-74c
census aggregate is
`66715d776b965f9a279a4baab9d036fb78976194a97e46b0e9706a3f3b50959f`.
The figures above came from a run made before a dead no-op loop was
deleted from the residual reconciliation. Rerun as committed, the script
writes the same `evidence.json` and seed file byte for byte.

- B1: the witness input holds every endpoint on a usable, path-usable side,
  with public names: 75,955 pool endpoints on 4,510 sides, including all
  25,813 usable path-tier endpoints (the N1 floor), and 80,464 seeded.
  `TestLX74dPathWitnessDevelopmentReplay` read it with zero mismatches over
  156,419 endpoints on 5,103 sides.
- B2: every product entry, in emitted order, with its full identity and a
  projection of each before and after record to eight fields (`name`,
  `package`, `kind`, `signature`, `line`, `end_line`, and the node's
  `start_byte` and `end_byte`), and every residual, equals the native
  document. No bar grades the other record fields: `key`, `canonical`,
  `tier`, `body_fingerprint`, `signature_fingerprint`,
  `fingerprint_withheld`, the node's line and column fields, and the rest
  of the symbol record. B3 compares them by bytes only for entries without
  `heading_path` and for documents with no path-tier group. Pool: 6,876 of 6,876
  entries, 1,396 of them path-tier. Seeds: 718 of 718. Zero missing, extra,
  different or reordered. The 9 generated-skip revisions are handled as on
  main (P6) and graded against main's bytes.
- B3: 2,352 pool documents with no path-tier group are byte-identical to
  main's. In the 87 with one, every entry without `heading_path` is
  byte-identical to main's, and the residual counts reconcile with the
  witness reason by reason. The 284 seeded path-tier documents and 25
  seeded whole documents agree too.
- Ledger: each N2 outcome and each fixture shape reaches 30 graded cases.
  Seeded edits top up a short label, and clean pairs are not seeded.
  Natural plus seeded: changed level 0+60, body 32+1, both 0+30; added
  42+62; removed 7+81; path `unknown-occurrence` 13+65; ancestor
  `unknown-identity` 0+62; section `unknown-identity` 0+41; unusable-side
  members 5+25. Clean pairs read 85 natural plus 252 from documents seeded
  for other labels, 337 graded (S01 85+262). The clean-pair floor is met
  naturally (85 of 30), and no seed targets clean pairs. For the shapes, the least-supplied
  ones read: S04 retitled ancestor with a name-tier sibling 2+37, S05/S06
  re-levelled ancestor 0+30 each, S10 two ancestors of one name 0+30, S11
  userinfo ancestor 0+32, S16 unusable side 5+25. The no-repeat control
  has 2,338 natural cases. Five labels cannot occur in door output: an
  ancestor that is not exact, a path-tier member that is not exact
  (`no-fingerprint`), and a heading dropped by the caller (tiling
  `unknown-identity`). A usable side has every section exact, and the door
  drops no heading. The Go fixtures in `delta_markdown_path_test.go` carry
  those five.
- B4: `lx74d-b4-parity.py` replays the LX-5a Go history (1,027 revisions)
  and the LX-54d Python development history (1,436 revisions) through
  both adapters, with zero byte differences.
- B5: all ten corrupted witnesses are rejected. Nine are applied to 30
  graded cases each. The userinfo-only element corruption is applied to the
  one seeded case with a URL ancestor.
- B6: the LX-74c census reruns with no new cause (above).
- B8: a second candidate run over all 2,748 requests is byte-identical.

## Holdout

The T67-R3 holdout is sealed and was not opened. No count above depends on
holdout data. The note fixes the holdout floors at the count ruling from
N2. T85 states none, so they remain for the architect.

## Status

The count is a record. Plan row LX-74d stays unchecked until its holdout
and gate.
