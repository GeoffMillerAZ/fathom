LX-74h count: STOP. K4 meets its line with 1,487 innermost `changed` pairs in 971 file revisions (line: 300 in 50). K11 does not: 94,326 of 401,865 native field endpoints (23.47 percent) are answered with equal pairs (line: 50 percent). This is the count's reading for the architect's ruling, not a ruling.

# LX-74h count: CUE field deltas on the development pool

The count before code of `LX-NOTE-74h` version 3 (ruling T70), moved to
lane cap by F129-R3. It counts K1 to K14 natively on the development
pool. Only K9, K10 and the K13 symbol counts are read from the reader,
and they are labelled so. No product delta is computed. No floor is set
here. Floors are fixed at the count ruling.

## Instrument

- Native side: the LX-74b one, from
  `calibration/oracles/lang-library/lx74b-holdout/f122-a2-public/`. The
  pinned CUE v0.16.1 language server gives names and starts, the
  independent lexer gives ends and token streams, and the pinned
  formatter is the syntax veto. Runtime digests match
  `runtime-artifacts.sha256`: `cue-v0.16.1` `e409bdc5…`, `native-lsp`
  `f784d761…`. The executables stay outside tracked files.
- The enclosing-chain rule the note requires is
  `calibration/oracles/lang-library/lx74h-count/chain.py`. Its fixtures
  (`test_chain.py`, eleven cases) failed against a stub and pass against
  the rule. A frame is each enclosing bracket's opener, the `for`, `if`
  or `let` clause before a `{` (inside a list too, so `[for x in y {b:
  x}]` and `[{b: x}]` give `b` different chains), a leading `...`, a
  label, or nothing, with the `|` and `&` written at that frame's
  bracket depth. A plain struct brace after a label with no operator is
  direct struct membership and is not a frame, so `a: b: 1` and `a: {b: 1}` give `b` the same chain.
- The native expectation of Q1 to Q10 is `rules.py`. It ports the URL
  userinfo rule from its text in `pkg/lang/redact.go`. `test_rules.py`
  holds 11 cases from the note's build fixtures and passes with the
  runtime.
- The counter is the opt-in test `TestLX74hCount` in
  `pkg/lang/cue/lx74h_count_test.go`. It freezes the pool, captures one
  language server receipt per distinct source, reads every side through
  `lang.New(cue.Option())` for the three reader counts, and runs
  `count.py`. Each source is read alone in its own directory. On
  NetMeta at its pin and on `internal/ci` of cue-lang/cue at its pin,
  that gave the same document symbols as the full module checkout for
  every file except `cue.mod/module.cue`, which the native side
  withholds as a module file.
- Two full runs gave byte-identical `count.json`
  (`5c35083c9c443836b161b9d35140d94cf919e538ea6fdcf5ce32fe27ffe37989`)
  and identical pool, receipt and reader-fact files. git 2.54.0,
  go1.27.4, CPython 3.13.17, base `0899cb4dd`.

## Pool by pin

Kit pin history: the 23 commits that move a mirror's `.vendor-commit` up
to `ef3a5b8b5eaffb0efb75eccb6a158d835f6b1add`, each against its parent,
modified `.cue` files under `third_party/agentic-kit` and
`third_party/app-kit`. Development subjects: `git log --first-parent -n
200 PIN -- '*.cue'` over the whole repository, each commit against its
first parent, `git diff --no-renames --diff-filter=M`. The pool is
de-duplicated by commit and path, kit pins first. The subject receipt
is the SHA-256 of one line per revision: commit, path, before and after
source SHA-256 and the after blob.

| Subject | Repository | Pin | Ref | Commits | Revisions | Dropped as duplicates | Source receipt SHA-256 |
| --- | --- | --- | --- | ---: | ---: | ---: | --- |
| kit | this repository | 23 pin commits to `ef3a5b8b5` | kit pins | 23 | 73 | 0 | `3bc93845f541f391e25097bf5f9eded7785e176ac611261ce25f36af3f513185` |
| cue | cue-lang/cue | `6d609d768f1686f9a3a2a20197cacdbb70e5c79d` | v0.16.1 | 200 | 293 | 0 | `00f69a421ad2e291f60f66d2060552decb28a4adbd7afec4fbf52c00f900ca35` |
| netmeta | monogon/NetMeta | `b93a56d13f7333d5368f950f96faa7488f1719f2` | main | 158 | 371 | 0 | `63ebf409087663245190046a0ac86cc43eb083cd2919f4b917c016fca87376a6` |
| fathom | this repository | `90f0a01fa2df1c74eaeb875f13b61b31133ee09b` | main | 108 | 273 | 32 | `390bbca48849b911b0ed7d4429cd376e985ccc7ee0d3a74d9cfa54bfdb42d223` |
| catalog | kubevela/catalog | `bb2a97c2eef1378c32ff22c94b6f45a99e056fff` | master | 200 | 413 | 0 | `54614c2b6566d8dfbcf93f640a7bcffb64154976760d5a5e8cde9558b041c92b` |
| dagger | dagger/dagger | `ea275a3bafbc5b5c611e0b81bf2dd8a8add72f6b` | v0.2.36 | 200 | 478 | 0 | `b40335c7835ef65f0450ca7dc87947aec990a0a7967996db1f63f7b2df5ecb5c` |

The kit pin commits: `dfc2c4b38947 6875d004eeb0 89195c29aa97
4b49a2a33244 543076c417b2 ff3abf9a3ff4 be7308126acc a300eda48b22
89b542c4c981 6d3d7e5f95ba 4f4e77f04fcf c6282faf5274 68e15334c90f
40f6a308917c 195199ddce30 964c3dc60ffd ce31ab2cf4b6 1d264d4565e2
cbfbfeb7f741 a550895cd4e5 fc2b79223448 74c604389fca 1b6a58d07bbb`.
NetMeta and fathom each reach one root commit, which has no first
parent and gives no revision. No revision was a mode change only or a
non-regular file.

Pool receipts (SHA-256): frozen pool `92ccca803a4c3d7063943a80148d9a0358c4f446ad2dc5d85e5d21c5fe5603aa`,
native receipts `9f42da8786dafe80d001b80ee63f45bba712889f4bb87c43b0818fd8a2769685`,
reader facts `3d92350ac6e21b3b14a92410fd066b00a1465b43f65d4fa7dbb304f9b8f188c8`.

The subject pins are those of the LX-74b development pool as
`calibration/corpus.d/cue.yaml` records them. The LX-74b frozen source
receipt (`f4a43129…`) is not on this seat, so the pins are not checked
against it here. They are corroborated: the `.cue` files at the pins in
the LX-74b scopes (cue-lang/cue `internal/ci` 16, NetMeta 86, fathom
`schema` and `cue.mod` 65) equal the LX-74b candidate file counts, and
the LX-74b holdout reading names the same subjects. The clones are full
bare clones of the public repositories. The pool reads only commits
reachable from the pins. catalog and dagger are the spent LX-74b
holdout subjects (T74-R3). The kubevela family is catalog. Every table carries a pooled
column without it. cue-lang/cuelang.org is sealed and not in the pool.

Dialects: no revision has a side the LX-74b dialect rule reads as
`timoni`, so all 1,901 revisions are `cue` revisions. The `.fathom`
CUE files read `cue` through the CUE door: 26 sides, 10 under the
`fathom-concerns` manifest glob, 4 under the `fathom-layer-packs` globs
and 12 under neither.

## K1 supply

Names declared once per side by Q5's count (imports and the package
symbol included), on revisions whose populated sides are all usable.
The name classes need the native field walk, which runs only on usable
sides. "Native fields, all sides" counts native fields and definitions
on every populated side of every revision, generated skips and unusable
sides included (401,865). The "usable revisions" rows are the subset the
name classes are drawn from.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| added | 584 | 509 | 1,100 | 1,075 | 1,030 | 1,967 | 6,265 | 5,235 |
| changed: body only | 65 | 597 | 1,487 | 250 | 1,431 | 1,459 | 5,289 | 3,858 |
| changed: both | 2 | 1 | 22 | 0 | 3 | 14 | 42 | 39 |
| changed: signature only | 1 | 15 | 61 | 0 | 8 | 12 | 97 | 89 |
| cue revisions | 73 | 293 | 371 | 273 | 413 | 478 | 1,901 | 1,488 |
| equal pairs | 1,711 | 12,742 | 15,192 | 10,128 | 13,252 | 10,738 | 63,763 | 50,511 |
| fields after, usable revisions | 8,581 | 16,436 | 107,128 | 16,540 | 30,946 | 15,198 | 194,829 | 163,883 |
| fields before, usable revisions | 6,659 | 16,375 | 107,966 | 13,962 | 30,416 | 14,538 | 189,916 | 159,500 |
| modified file revisions | 73 | 293 | 371 | 273 | 413 | 478 | 1,901 | 1,488 |
| native fields after, all sides | 8,613 | 18,874 | 113,806 | 16,555 | 31,597 | 15,199 | 204,644 | 173,047 |
| native fields before, all sides | 6,665 | 18,772 | 112,241 | 13,965 | 31,039 | 14,539 | 197,221 | 166,182 |
| removed | 103 | 425 | 293 | 54 | 541 | 1,302 | 2,718 | 2,177 |
| revisions with an unusable side | 10 | 40 | 88 | 41 | 7 | 1 | 187 | 180 |
| usable revisions | 63 | 253 | 283 | 232 | 406 | 477 | 1,714 | 1,308 |

## K2 admission

Native fields on usable sides over all native fields on the cue
revisions: 385,563 of 401,865 (95.94 percent), 95.45 percent without
kubevela. The 132 generated sides (10,054 fields, all NetMeta) are
unusable under Q2 and stay in the denominator. With them apart the
share is 98.41 percent, a second row, not the note's figure.
`no-occurrence` is a populated side with no native field, which Q2
refuses. `lexer` is the LX-74b lexer refusing the side: a gap in the
native tool, not a product refusal, so those sides are unmeasured, not
unusable. They are 16 cue-lang/cue sides (3,188 fields, one vendored
schema under `cue.mod/pkg` that writes `#["working-directory"]`) the
reader reads, flagged for B3, and one catalog side the reader also
withholds whole. They stay in the denominator. The third share row sets
them apart too.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| generated skips and the lexer gap apart | 100.00 | 95.60 | 99.69 | 99.98 | 98.60 | 99.99 | 99.21 | 99.33 |
| generated skips apart | 100.00 | 87.50 | 99.69 | 99.98 | 98.60 | 99.99 | 98.41 | 98.37 |
| usable fields over native fields | 100.00 | 87.50 | 95.26 | 99.98 | 98.60 | 99.99 | 95.94 | 95.45 |

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| sides | 146 | 586 | 610 | 546 | 826 | 956 | 3,670 | 2,844 |
| skipped sides: generated | 0 | 0 | 132 | 0 | 0 | 0 | 132 | 132 |
| unmeasured sides: lexer (native tool gap) | 0 | 16 | 0 | 0 | 1 | 0 | 17 | 16 |
| unusable sides: cr | 0 | 0 | 0 | 0 | 3 | 0 | 3 | 0 |
| unusable sides: experiment | 0 | 13 | 0 | 0 | 0 | 0 | 13 | 13 |
| unusable sides: incomplete | 0 | 4 | 36 | 0 | 6 | 0 | 46 | 40 |
| unusable sides: module | 0 | 42 | 2 | 2 | 0 | 2 | 48 | 48 |
| unusable sides: no-occurrence | 15 | 2 | 0 | 78 | 0 | 0 | 95 | 95 |
| usable sides | 131 | 509 | 572 | 466 | 816 | 954 | 3,448 | 2,632 |

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fields on unmeasured sides: lexer (native tool gap) | 0 | 3,188 | 0 | 0 | 0 | 0 | 3,188 | 3,188 |
| fields on unusable sides: cr | 0 | 0 | 0 | 0 | 753 | 0 | 753 | 0 |
| fields on unusable sides: experiment | 0 | 1,235 | 0 | 0 | 0 | 0 | 1,235 | 1,235 |
| fields on unusable sides: incomplete | 0 | 54 | 657 | 0 | 123 | 0 | 834 | 711 |
| fields on unusable sides: module | 0 | 228 | 2 | 6 | 0 | 2 | 238 | 238 |
| fields on unusable sides: no-occurrence | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| fields on usable sides | 15,278 | 32,941 | 215,334 | 30,514 | 61,760 | 29,736 | 385,563 | 323,803 |
| native fields | 15,278 | 37,646 | 226,047 | 30,520 | 62,636 | 29,738 | 401,865 | 339,229 |
| native fields outside generated skips | 15,278 | 37,646 | 215,993 | 30,520 | 62,636 | 29,738 | 391,811 | 329,175 |
| skipped: generated | 0 | 0 | 10,054 | 0 | 0 | 0 | 10,054 | 10,054 |

## K3 repeats

A name counted twice or more on a side (Q5), by cause. The cause is read
from the frames of the name's occurrences below their innermost common
frame, in this order: list elements (a list, element or index frame),
comprehension bodies, disjunction or conjunction operands, a definition
declared again, a chain reopened (only plain struct frames), other.
"Taken out directly" counts the name's occurrences on both sides. "Q4
refuses under them" counts the unique fields Q4 refuses because a
repeated field encloses them, by that field's cause. The W1 line counts
the extra endpoints answered when W1 replaces "every field under a
repeated field" with an attested direct struct chain. The count the
note asks for, the fields Q4 refuses under a repeated field whose chain
is direct struct membership, is 15,083 of 17,722. The W1 line is the
gain in answered endpoints (13,094), counterparts the widening frees
included, so it is not a subset of that count. The 14 `other`
names are embeddings. The native Q5 count is the native fields and
definitions, imports and the package symbol. It leaves out the
synthesized `Test`+X symbols Q5 says to include, which only the reader
emits (726 on testdata sides, K13).

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| W1: fields Q4 refuses under them with a direct struct chain | 8 | 5,805 | 5,997 | 56 | 2,570 | 647 | 15,083 | 12,513 |
| W1: fields under a repeated parent with a direct struct chain, answered | 8 | 4,724 | 5,429 | 58 | 2,525 | 350 | 13,094 | 10,569 |
| all causes: fields Q4 refuses under them | 26 | 5,931 | 7,366 | 68 | 3,432 | 899 | 17,722 | 14,290 |
| chain reopened: fields Q4 refuses under them | 0 | 5,690 | 5,309 | 20 | 225 | 535 | 11,779 | 11,554 |
| chain reopened: fields taken out directly | 0 | 1,938 | 2,078 | 22 | 84 | 513 | 4,635 | 4,551 |
| chain reopened: names | 0 | 215 | 357 | 6 | 22 | 114 | 714 | 692 |
| comprehension bodies: fields Q4 refuses under them | 0 | 0 | 165 | 4 | 508 | 170 | 847 | 339 |
| comprehension bodies: fields taken out directly | 21 | 5 | 265 | 217 | 1,875 | 254 | 2,637 | 762 |
| comprehension bodies: names | 6 | 2 | 63 | 51 | 424 | 66 | 612 | 188 |
| definition declared again: fields Q4 refuses under them | 0 | 24 | 0 | 0 | 0 | 0 | 24 | 24 |
| definition declared again: fields taken out directly | 0 | 18 | 0 | 0 | 0 | 2 | 20 | 20 |
| definition declared again: names | 0 | 5 | 0 | 0 | 0 | 1 | 6 | 6 |
| disjunction or conjunction operands: fields Q4 refuses under them | 0 | 0 | 0 | 0 | 0 | 167 | 167 | 167 |
| disjunction or conjunction operands: fields taken out directly | 12 | 434 | 0 | 160 | 12 | 660 | 1,278 | 1,266 |
| disjunction or conjunction operands: names | 3 | 85 | 0 | 40 | 2 | 129 | 259 | 257 |
| list elements: fields Q4 refuses under them | 26 | 217 | 1,892 | 44 | 2,696 | 27 | 4,902 | 2,206 |
| list elements: fields taken out directly | 10,962 | 2,736 | 177,834 | 8,218 | 28,381 | 592 | 228,723 | 200,342 |
| list elements: names | 417 | 554 | 11,564 | 366 | 5,255 | 149 | 18,305 | 13,050 |
| other: fields Q4 refuses under them | 0 | 0 | 0 | 0 | 3 | 0 | 3 | 0 |
| other: fields taken out directly | 0 | 36 | 0 | 0 | 6 | 0 | 42 | 36 |
| other: names | 0 | 12 | 0 | 0 | 2 | 0 | 14 | 12 |

## K4 nesting

Under Q1 to Q10. As the note splits them, `changed` pairs are ancestors
of another `changed` pair (1,678) or innermost (1,487, the go-line
figure). The stricter "no entry of any kind under them" row (1,046 in 656
revisions) also takes out `changed` pairs whose only descendant entries
are `added` or `removed`. "Ancestor changed, no descendant entry" covers
`changed` pairs that have descendant fields and no descendant entry, by
where their token streams differ: per revision as the note asks (310
revisions, the cause the union over the revision), and per entry.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| ancestor changed pairs (of another changed pair) | 25 | 267 | 375 | 64 | 762 | 185 | 1,678 | 916 |
| changed pairs | 65 | 468 | 647 | 242 | 1,331 | 412 | 3,165 | 1,834 |
| entries: added | 578 | 299 | 281 | 1,063 | 673 | 441 | 3,335 | 2,662 |
| entries: ancestor changed, no descendant entry: a list or comprehension inside it | 0 | 10 | 3 | 0 | 6 | 2 | 21 | 15 |
| entries: ancestor changed, no descendant entry: a repeated or refused descendant | 3 | 21 | 53 | 1 | 77 | 23 | 178 | 101 |
| entries: ancestor changed, no descendant entry: a token of its own | 0 | 18 | 12 | 0 | 5 | 21 | 56 | 51 |
| entries: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a repeated or refused descendant | 1 | 4 | 3 | 0 | 5 | 0 | 13 | 8 |
| entries: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a repeated or refused descendant, a token of its own | 2 | 3 | 13 | 5 | 53 | 1 | 77 | 24 |
| entries: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a token of its own | 0 | 3 | 0 | 0 | 9 | 4 | 16 | 7 |
| entries: ancestor changed, no descendant entry: mixed: a repeated or refused descendant, a token of its own | 0 | 7 | 19 | 0 | 31 | 4 | 61 | 30 |
| entries: changed (body) | 62 | 455 | 643 | 242 | 1,320 | 402 | 3,124 | 1,804 |
| entries: changed (both) | 2 | 1 | 1 | 0 | 3 | 7 | 14 | 11 |
| entries: changed (signature) | 1 | 12 | 3 | 0 | 8 | 3 | 27 | 19 |
| entries: removed | 103 | 216 | 100 | 54 | 304 | 354 | 1,131 | 827 |
| equal pairs | 1,698 | 8,114 | 6,662 | 10,101 | 10,966 | 4,224 | 41,765 | 30,799 |
| innermost changed pairs | 40 | 201 | 272 | 178 | 569 | 227 | 1,487 | 918 |
| innermost changed pairs, no entry of any kind under them | 23 | 158 | 225 | 49 | 414 | 177 | 1,046 | 632 |
| revisions with an innermost changed pair | 26 | 128 | 164 | 144 | 375 | 134 | 971 | 596 |
| revisions with an innermost changed pair, no entry of any kind under it | 15 | 96 | 127 | 38 | 281 | 99 | 656 | 375 |
| revisions: ancestor changed, no descendant entry | 5 | 47 | 79 | 6 | 131 | 42 | 310 | 179 |
| revisions: ancestor changed, no descendant entry: a list or comprehension inside it | 0 | 8 | 3 | 0 | 4 | 1 | 16 | 12 |
| revisions: ancestor changed, no descendant entry: a repeated or refused descendant | 2 | 15 | 43 | 1 | 44 | 15 | 120 | 76 |
| revisions: ancestor changed, no descendant entry: a token of its own | 0 | 6 | 1 | 0 | 3 | 14 | 24 | 21 |
| revisions: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a repeated or refused descendant | 1 | 4 | 3 | 0 | 5 | 0 | 13 | 8 |
| revisions: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a repeated or refused descendant, a token of its own | 2 | 4 | 12 | 5 | 45 | 2 | 70 | 25 |
| revisions: ancestor changed, no descendant entry: mixed: a list or comprehension inside it, a token of its own | 0 | 4 | 0 | 0 | 6 | 3 | 13 | 7 |
| revisions: ancestor changed, no descendant entry: mixed: a repeated or refused descendant, a token of its own | 0 | 6 | 17 | 0 | 24 | 7 | 54 | 30 |

## K5 Q4 refusals

Per side, by the cause at the root of the refusal: "own" when the field
itself fails, "under a refused field" when an enclosing field does.
"Counterpart" counts fields that pass Q4 and are refused because their
counterpart fails. No refusal fell outside the note's causes, so no
`other` is escalated. Owner refusals (Q3) are apart.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| after counterpart | 0 | 6 | 23 | 0 | 11 | 9 | 49 | 38 |
| after own: file level not plain | 6 | 716 | 130 | 6 | 49 | 482 | 1,389 | 1,340 |
| after own: interpolated or parenthesized label | 0 | 101 | 61 | 0 | 73 | 60 | 295 | 222 |
| after own: pattern parent | 0 | 131 | 1,073 | 0 | 0 | 92 | 1,296 | 1,296 |
| after own: quoted label with a dot | 0 | 421 | 247 | 0 | 447 | 271 | 1,386 | 939 |
| after own: repeated parent | 8 | 888 | 1,570 | 37 | 936 | 306 | 3,745 | 2,809 |
| after under a refused field: file level not plain | 0 | 177 | 1,705 | 0 | 244 | 7,209 | 9,335 | 9,091 |
| after under a refused field: interpolated or parenthesized label | 0 | 43 | 0 | 0 | 114 | 40 | 197 | 83 |
| after under a refused field: pattern parent | 0 | 134 | 543 | 0 | 0 | 67 | 744 | 744 |
| after under a refused field: quoted label with a dot | 0 | 271 | 2,677 | 0 | 0 | 388 | 3,336 | 3,336 |
| after under a refused field: repeated parent | 8 | 2,095 | 2,243 | 4 | 812 | 156 | 5,318 | 4,506 |
| before counterpart | 0 | 47 | 60 | 2 | 7 | 5 | 121 | 114 |
| before own: file level not plain | 6 | 720 | 146 | 6 | 54 | 482 | 1,414 | 1,360 |
| before own: interpolated or parenthesized label | 0 | 109 | 56 | 0 | 73 | 60 | 298 | 225 |
| before own: pattern parent | 0 | 128 | 999 | 0 | 0 | 89 | 1,216 | 1,216 |
| before own: quoted label with a dot | 0 | 414 | 243 | 0 | 406 | 242 | 1,305 | 899 |
| before own: repeated parent | 6 | 876 | 1,471 | 23 | 910 | 301 | 3,587 | 2,677 |
| before under a refused field: file level not plain | 0 | 193 | 1,675 | 0 | 243 | 6,737 | 8,848 | 8,605 |
| before under a refused field: interpolated or parenthesized label | 0 | 41 | 0 | 0 | 111 | 38 | 190 | 79 |
| before under a refused field: pattern parent | 0 | 136 | 506 | 0 | 0 | 56 | 698 | 698 |
| before under a refused field: quoted label with a dot | 0 | 246 | 2,408 | 0 | 0 | 362 | 3,016 | 3,016 |
| before under a refused field: repeated parent | 4 | 2,072 | 2,082 | 4 | 774 | 136 | 5,072 | 4,298 |
| owner differs (all unknown-identity) | 0 | 0 | 0 | 0 | 169 | 60 | 229 | 60 |

## K6 enclosing construct

Names declared once per side, with equal signature and body tokens and
a different native chain. The side counts are revision sides whose file
level holds the construct, and the fields Q10 takes out (the top-level
fields of a side that is not plain, and everything under them).

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| after fields Q10 takes out | 6 | 893 | 1,835 | 6 | 293 | 7,691 | 10,724 | 10,431 |
| after files with a top-level attribute | 0 | 3 | 1 | 0 | 0 | 0 | 4 | 4 |
| after files with a top-level comprehension | 0 | 0 | 29 | 0 | 18 | 0 | 47 | 29 |
| after files with a top-level embedding | 3 | 35 | 6 | 2 | 3 | 277 | 326 | 323 |
| after files with a top-level let | 0 | 11 | 3 | 1 | 0 | 0 | 15 | 15 |
| before fields Q10 takes out | 6 | 913 | 1,821 | 6 | 297 | 7,219 | 10,262 | 9,965 |
| before files with a top-level attribute | 0 | 3 | 0 | 0 | 0 | 0 | 3 | 3 |
| before files with a top-level comprehension | 0 | 0 | 24 | 0 | 17 | 0 | 41 | 24 |
| before files with a top-level embedding | 3 | 35 | 7 | 2 | 2 | 277 | 326 | 324 |
| before files with a top-level let | 0 | 11 | 3 | 1 | 0 | 0 | 15 | 15 |
| chain differs, tokens equal: at file level | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 1 |
| chain differs, tokens equal: under a compared ancestor | 0 | 13 | 3 | 0 | 25 | 12 | 53 | 28 |
| chain differs, tokens equal: under a repeated or refused ancestor | 0 | 8 | 46 | 0 | 33 | 22 | 109 | 76 |

## K7 silent revisions

Revisions with no entry, by where the whole-file token streams differ.
The two `no entry` rows are the unusable and owner cases, apart.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| no entry: an unusable side (no-fingerprint) | 10 | 40 | 88 | 41 | 7 | 1 | 187 | 180 |
| no entry: owner differs (unknown-identity) | 0 | 0 | 0 | 0 | 4 | 3 | 7 | 3 |
| silent: comments or formatting only | 7 | 42 | 3 | 23 | 5 | 83 | 163 | 158 |
| silent: file-level constructs | 0 | 0 | 2 | 0 | 0 | 0 | 2 | 2 |
| silent: mixed: file-level constructs, package or imports, refused names only | 0 | 2 | 0 | 0 | 1 | 4 | 7 | 6 |
| silent: mixed: file-level constructs, package or imports, refused names only, repeats only | 0 | 0 | 3 | 0 | 0 | 1 | 4 | 4 |
| silent: mixed: file-level constructs, package or imports, repeats only | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 1 |
| silent: mixed: file-level constructs, refused names only | 0 | 2 | 1 | 0 | 0 | 28 | 31 | 31 |
| silent: mixed: file-level constructs, refused names only, repeats only | 1 | 0 | 7 | 1 | 3 | 0 | 12 | 9 |
| silent: mixed: file-level constructs, repeats only | 0 | 0 | 0 | 0 | 3 | 0 | 3 | 0 |
| silent: mixed: package or imports, refused names only | 0 | 1 | 3 | 0 | 0 | 92 | 96 | 96 |
| silent: mixed: package or imports, refused names only, repeats only | 0 | 0 | 2 | 0 | 1 | 5 | 8 | 7 |
| silent: mixed: package or imports, repeats only | 0 | 0 | 0 | 0 | 0 | 2 | 2 | 2 |
| silent: mixed: refused names only, repeats only | 0 | 4 | 29 | 2 | 4 | 4 | 43 | 39 |
| silent: package or imports | 0 | 13 | 5 | 0 | 2 | 2 | 22 | 20 |
| silent: refused names only | 0 | 45 | 42 | 4 | 1 | 110 | 202 | 201 |
| silent: repeats only | 2 | 0 | 14 | 1 | 4 | 0 | 21 | 17 |

## K8 owner

No revision renames a package clause. Seven add or remove one.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| package clause added or removed | 0 | 0 | 0 | 0 | 4 | 3 | 7 | 3 |

## K9 kinds (read from the reader)

Every kind the reader emits for the pool's sides, by reader dialect. The
synthesized test symbols are inside the field and definition counts
(K13). Nothing falls outside the four kinds.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| cue: CUEDefinition | 312 | 3,453 | 1,424 | 1,999 | 97 | 1,276 | 8,561 | 8,464 |
| cue: CUEField | 15,304 | 34,190 | 214,421 | 28,903 | 62,579 | 28,462 | 383,859 | 321,280 |
| cue: CUEImport | 46 | 951 | 1,178 | 29 | 260 | 2,236 | 4,700 | 4,440 |
| cue: CUEPackage | 128 | 518 | 608 | 424 | 476 | 931 | 3,085 | 2,609 |

## K10 whole files (read from the reader)

Reader whole-file withholds against the native cause. No side is
withheld whole by the reader while the native side parses it, so no
cause outside the LX-74b list arises. The reverse is a native gap: the
LX-74b lexer refuses 16 cue-lang/cue sides the reader reads (one vendored
schema under `cue.mod/pkg` that writes `#["working-directory"]`)
and one catalog side both refuse. Those sides are unmeasured in K2.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| native cr, reader whole | 0 | 0 | 0 | 0 | 3 | 0 | 3 | 0 |
| native eligible, reader not whole | 131 | 509 | 572 | 466 | 816 | 954 | 3,448 | 2,632 |
| native experiment, reader whole | 0 | 13 | 0 | 0 | 0 | 0 | 13 | 13 |
| native incomplete, reader whole | 0 | 4 | 36 | 0 | 6 | 0 | 46 | 40 |
| native lexer, reader not whole | 0 | 16 | 0 | 0 | 0 | 0 | 16 | 16 |
| native lexer, reader whole | 0 | 0 | 0 | 0 | 1 | 0 | 1 | 0 |
| native module, reader whole | 0 | 42 | 2 | 2 | 0 | 2 | 48 | 48 |
| native no-occurrence, reader not whole | 15 | 2 | 0 | 78 | 0 | 0 | 95 | 95 |

## K11 answered share

Over all native field endpoints on the cue revisions (401,865), as the
note defines it. The rows marked "generated skips apart" leave out the
132 generated sides (10,054 endpoints) and are a second reading. A
`changed` or equal pair answers two endpoints, an `added` or `removed`
entry one.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| W1, with equal pairs | 27.59 | 59.51 | 9.04 | 71.63 | 44.86 | 35.03 | 26.73 | 23.38 |
| W1, with equal pairs, generated skips apart | 27.59 | 59.51 | 9.46 | 71.63 | 44.86 | 35.03 | 27.42 | 24.10 |
| W1, without equal pairs | 5.31 | 4.45 | 1.09 | 5.32 | 6.37 | 5.69 | 3.05 | 2.44 |
| W1, without equal pairs, generated skips apart | 5.31 | 4.45 | 1.14 | 5.32 | 6.37 | 5.69 | 3.13 | 2.51 |
| with equal pairs | 27.54 | 46.96 | 6.64 | 71.44 | 40.82 | 33.85 | 23.47 | 20.27 |
| with equal pairs, generated skips apart | 27.54 | 46.96 | 6.94 | 71.44 | 40.82 | 33.85 | 24.07 | 20.89 |
| without equal pairs | 5.31 | 3.85 | 0.74 | 5.25 | 5.81 | 5.44 | 2.69 | 2.11 |
| without equal pairs, generated skips apart | 5.31 | 3.85 | 0.78 | 5.25 | 5.81 | 5.44 | 2.76 | 2.17 |

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| W1 answered with equal pairs | 4,215 | 22,403 | 20,428 | 21,861 | 28,096 | 10,417 | 107,420 | 79,324 |
| W1 answered without equal pairs | 811 | 1,675 | 2,466 | 1,625 | 3,988 | 1,693 | 12,258 | 8,270 |
| answered with equal pairs | 4,207 | 17,679 | 14,999 | 21,803 | 25,571 | 10,067 | 94,326 | 68,755 |
| answered without equal pairs | 811 | 1,451 | 1,675 | 1,601 | 3,639 | 1,619 | 10,796 | 7,157 |
| native field endpoints | 15,278 | 37,646 | 226,047 | 30,520 | 62,636 | 29,738 | 401,865 | 339,229 |
| native field endpoints outside generated skips | 15,278 | 37,646 | 215,993 | 30,520 | 62,636 | 29,738 | 391,811 | 329,175 |

## K12 names the rules rewrite or refuse by their written form

Stated from the rule's text, applied to the native names. No native
name or owner on the pool is rewritten by the URL userinfo rule. Eight
quoted labels start with `#` or `_`, all in dagger. No label has an
escape.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| quoted labels starting with # or _ | 0 | 0 | 0 | 0 | 0 | 8 | 8 | 8 |

## K13 testdata sides (symbols read from the reader)

A side Q2 refuses with the exemption is one with no exact field (91 of
the 105 hold no field at all) or with every field withheld.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| sides Q2 refuses with the exemption | 13 | 14 | 0 | 78 | 0 | 0 | 105 | 105 |
| sides Q2 refuses without the exemption | 55 | 20 | 0 | 162 | 0 | 0 | 237 | 237 |
| synthesized symbols | 338 | 6 | 0 | 382 | 0 | 0 | 726 | 726 |
| testdata sides | 58 | 42 | 0 | 174 | 4 | 0 | 278 | 274 |

## K14 struct-level `...T` and label expressions

Zero on every side the native lexer can scan: 3,785 sides, the usable
ones and every refused or skipped one (incomplete, module, cr,
experiment, no-occurrence, generated). The 17 sides the lexer refuses
are not scanned. A struct-level `...T` is any bracket opened in a struct
item that begins with `...`, so `...{b: int}`, `...close({b: int})`,
`...[{b: int}]` and `...#A & {b: int}` all count. The pinned CUE v0.16.1
formatter refuses a struct-level `...T` (`a: {...{b: int}}` reads
"missing ',' in struct literal"), so such a side is `incomplete`, and
those sides are scanned too. The D6 case of `a: {b: int}` against
`a: {...{b: int}}` leaves the second side unusable rather than reading
`removed a.b`. A field inside a label expression (`[{c: int}]: _`)
parses and is counted, and none occurs.

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| after fields inside a struct-level ...T or a label expression | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| before fields inside a struct-level ...T or a label expression | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| sides scanned: cr | 0 | 0 | 0 | 0 | 3 | 0 | 3 | 0 |
| sides scanned: experiment | 0 | 13 | 0 | 0 | 0 | 0 | 13 | 13 |
| sides scanned: generated | 0 | 0 | 132 | 0 | 0 | 0 | 132 | 132 |
| sides scanned: incomplete | 0 | 4 | 36 | 0 | 6 | 0 | 46 | 40 |
| sides scanned: module | 0 | 42 | 2 | 2 | 0 | 2 | 48 | 48 |
| sides scanned: no-occurrence | 15 | 2 | 0 | 78 | 0 | 0 | 95 | 95 |
| sides scanned: usable | 131 | 509 | 572 | 466 | 816 | 954 | 3,448 | 2,632 |
| sides the lexer cannot scan: lexer | 0 | 16 | 0 | 0 | 1 | 0 | 17 | 16 |

## For the architect

- K14 is zero on the 3,785 sides the lexer scans, refused and skipped
  sides included. The 17 lexer-refused sides are not scanned. A
  struct-level `...T` does not pass the pinned formatter at all.
- No K10 cause falls outside the LX-74b list. The reader never withholds
  whole a side the native side parses.
- K11 is the line that fails, and one cause carries it. Q5 counts by the
  reader's name, so fields of sibling list elements share a name
  (`l: [{name: a}, {name: b}]` gives `l.name` twice). List-element
  repeats take out 228,723 endpoints directly (56.9 percent of all
  401,865) and 4,902 more under them. NetMeta alone holds 177,834 of
  them. Arithmetic only, not a K: the answered endpoints over the
  endpoints outside list-element repeats and generated skips are 94,326
  of 163,088 (57.8 percent). W1 recovers 13,094 endpoints and leaves K11
  at 26.73 percent (27.42 with generated skips apart).
- K6 and Q10: 326 sides hold a top-level embedding, 277 of them in
  dagger, so Q10 takes out 10,262 before and 10,724 after fields. A
  top-level pattern constraint also makes a file level not plain under
  Q10 as written, since a pattern field is not an occurrence.
- K6 finds 53 equal-token names whose chain differs under a compared
  ancestor (the delta shows the ancestor `changed`), 109 under a
  repeated or refused ancestor and one at file level.
- K2 has a native tool gap: the LX-74b lexer refuses 16 cue-lang/cue
  sides (3,188 fields) the reader reads. They are unmeasured, for B3.
- The LX-74b frozen receipt was not available to check the subject pins
  against. They come from `calibration/corpus.d/cue.yaml`, corroborated
  by the file counts at the pins.

## Go or stop

LX-74h count: STOP. K4 reads 1,487 innermost `changed` pairs in 971 file
revisions (line 300 in 50, met). K11 reads 23.47 percent with equal pairs
(line 50 percent, not met), 2.69 percent without. Without kubevela the
figures are 918 in 596 and 20.27 percent. This is the count's reading
for the architect's ruling, not a ruling.

## Ruling

Ruling F139 accepts the count as delivered and reads it as STOP. The 50
percent line is not lowered and the row is not built. The list-element
arithmetic above stays arithmetic, not a second K11. K14 = 0 is
accepted. LX-74v, field identity inside list elements, is registered
with a sizing count.
