LX-74v sizing: GO. V3(ii), K11 recomputed with the equal-count V1 endpoints admitted under index identity (Q1 to Q10 as frozen, Q5 relaxed for them, Q4 kept with an identified V1 endpoint above counting once, and the fields Q4 then admits under them), answers 204,317 of 401,865 native field endpoints (50.84 percent) with equal pairs (line: 50 percent, F139-R6), 3,384 over the 200,933 the line needs. Bounds: 201,111 (50.04 percent) without the fields under, 218,610 (54.40 percent) with Q4 dropped. Without the lists that hold a comprehension, let or `...` item, 201,652 (50.18 percent). This is the count's reading for the ruling, not a ruling.

# LX-74v sizing: CUE list-element identity on the LX-74h pool

The sizing count of ruling F139-R5 for LX-74v, field identity inside CUE
list elements. Test-only. It reads V1 to V5 on the LX-74h pool and
counter as frozen (F139-R5). The K1 to K14 definitions, the pool,
`chain.py` and `rules.py` are unchanged. V1 to V5 sit beside them.

## Instrument

- Inputs: the frozen LX-74h pool `92ccca80…`, native receipts
  `9f42da87…` and reader facts `3d92350a…`, checked by digest. Runtime
  digests match `runtime-artifacts.sha256`: `cue-v0.16.1` `e409bdc5…`,
  `native-lsp` `f784d761…`. The executables stay outside tracked files.
- The opt-in test `TestLX74vSizing` in
  `pkg/lang/cue/lx74v_sizing_test.go` reruns the frozen counter
  (`lx74h-count/count.py`) on those inputs and fails unless its
  `count.json` is byte-identical to the LX-74h count (`5c35083c…`). It
  then runs `calibration/oracles/lang-library/lx74v-sizing/v.py`.
- `v.py` takes K3's list-element repeats from the frozen instrument
  (`count.Natives`, `count.repeat_cause`, `rules.compare`). It recomputes
  per subject the list-element endpoints taken out directly (228,723),
  K11's answered endpoints (94,326 with equal pairs, 10,796 without) and
  the native field endpoints (401,865), and stops unless each equals the
  frozen `count.json`.
- `test_v.py` holds 23 fixtures for the index-path, count-equality,
  admission, Q4-refusal and alignment rules. Each new rule's fixture
  failed before the rule, and each of nine mutants of `v.py` (among them
  the own-side `written twice` branch, the skip of a path written twice
  on the other side, the import and package count, the unplaced index,
  the dynamic-item flag and the file-level index) fails at least one
  fixture. The LX-74h fixtures (`test_chain.py`, `test_rules.py`) still
  pass.
- Two full runs gave byte-identical `v.json` (`10dc920a69f1048b857d7048958b553d60218ab3afc3041b92ca229ca23d0e8a`) and `count.json`
  (`5c35083c…`), one from each frozen LX-74h run directory. git 2.54.0,
  go1.27.4, CPython 3.13.17, base `3ef5fcc38`.

The rules, as `v.py` states them:

- Index path. The written path (the language server's symbol path, as
  Q5 names it) with the element index joined after the label whose value
  holds the list: `l[0].name`, `a.b[1].n`, one index per level for nested
  lists (`m[1][0].n`, `l[0].m[1].n`). The index is the written item
  position from the chain rule's item counter: items end at a written
  comma, and a comprehension is one item. The pinned formatter refuses a
  newline alone between list items, so every usable side writes its
  commas.
- V1. A list-element endpoint whose indexed path is counted once on its
  side, among the indexed paths of every field there, the imports and the
  package symbol.
- Count equality (V2). A list is identified on a side by the indexed path
  of its own position. A list written in a let value, a comprehension
  clause, a call argument (`list.Concat([[…]])`) or an interpolation has
  no written path: it is not the value of the field it sits under. Its
  element count is its number of non-empty written items. A V1 endpoint
  is `equal` when, at every list that encloses it, the list is identified
  once on each side and the counts are equal. Otherwise the first
  enclosing list that fails, outermost first, names the class: `differs`
  (both present, counts differ), `absent` (no list at that path on the
  other side) or `unidentified` (no written path, or the path is written
  twice on a side).
- Admission (V3). K11 recomputed on the frozen counter: Q1 to Q10 kept,
  Q5 relaxed for the admitted V1 endpoints only. V1 endpoints pair across
  sides by indexed path. Equal tokens answer as an equal pair, differing
  tokens as `changed`, an indexed path absent from the other side as
  `added` or `removed`. An indexed path written twice on the other side
  answers nothing. Q4 holds for each admitted endpoint and its
  counterpart, with an admitted V1 endpoint above it counting once rather
  than repeated. The fields Q4 refused only because a list-element repeat
  sat above them are then answered by name when every such repeat above
  is an admitted V1 endpoint. V3(i) admits every V1 endpoint, V3(ii) the
  equal-count ones.
- Bounds, not V3: `Q4 dropped` admits the V1 endpoints without Q4 (the
  first reading's headline), `Q4 kept, no fields under` leaves out the
  fields under them.

## V1 index paths

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| V1: indexed path unique on its side | 10,962 | 2,664 | 174,027 | 8,218 | 28,191 | 592 | 224,654 | 50,627 | 196,463 |
| after: V1 | 6,201 | 1,325 | 86,091 | 4,880 | 14,093 | 281 | 112,871 | 26,780 | 98,778 |
| after: list-element endpoints | 6,201 | 1,361 | 88,076 | 4,880 | 14,181 | 281 | 114,980 | 26,904 | 100,799 |
| before: V1 | 4,761 | 1,339 | 87,936 | 3,338 | 14,098 | 311 | 111,783 | 23,847 | 97,685 |
| before: list-element endpoints | 4,761 | 1,375 | 89,758 | 3,338 | 14,200 | 311 | 113,743 | 23,985 | 99,543 |
| list-element endpoints (K3, taken out directly) | 10,962 | 2,736 | 177,834 | 8,218 | 28,381 | 592 | 228,723 | 50,889 | 200,342 |
| not V1: index path written twice | 0 | 72 | 3,807 | 0 | 174 | 0 | 4,053 | 246 | 3,879 |
| not V1: no enclosing list | 0 | 0 | 0 | 0 | 16 | 0 | 16 | 16 | 0 |

V1: 224,654 of the 228,723 list-element endpoints (98.22 percent) get an
indexed path unique on their side. 4,053 keep an indexed path written
twice on their side (for example a disjunction inside one element, or
two lists under one written path). 16 catalog endpoints sit in no list,
and their written path repeats on their side.

## V2 element counts

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| V2 equal: an enclosing list holds a comprehension, let or ... item | 0 | 1,249 | 2,210 | 24 | 162 | 146 | 3,791 | 1,581 | 3,629 |
| V2: absent | 6 | 6 | 6,684 | 99 | 126 | 66 | 6,987 | 303 | 6,861 |
| V2: differs | 4,950 | 102 | 2,850 | 5,123 | 8,731 | 0 | 21,756 | 18,906 | 13,025 |
| V2: equal | 6,006 | 1,713 | 94,093 | 2,996 | 18,953 | 526 | 124,287 | 30,194 | 105,334 |
| V2: not in a list | 0 | 0 | 4 | 0 | 0 | 0 | 4 | 0 | 4 |
| V2: unidentified | 0 | 843 | 70,396 | 0 | 381 | 0 | 71,620 | 1,224 | 71,239 |
| V2: unidentified: let value, clause source, call argument or interpolation | 0 | 0 | 100 | 0 | 211 | 0 | 311 | 211 | 100 |
| V2: unidentified: no written path | 0 | 180 | 0 | 0 | 0 | 0 | 180 | 180 | 180 |
| V2: unidentified: written twice on its side | 0 | 655 | 68,354 | 0 | 168 | 0 | 69,177 | 823 | 69,009 |
| V2: unidentified: written twice on the other side | 0 | 8 | 1,942 | 0 | 2 | 0 | 1,952 | 10 | 1,950 |

Of the 224,654 V1 endpoints, 124,287 sit in lists whose element counts
are equal on both sides at every level, and 21,756 in a list whose count
differs. The other 78,611 sit in a list the other side does not
match: absent there (6,987), not identified (71,620) or no list at all
(4). Most of NetMeta's 70,396 unidentified sit under the list path
`panels`, written twice on a side in its dashboard files (one revision
writes `panels: [...#Panel]` beside `panels: [{…}]`). 311 sit in a list
written in a let value, a clause, a call argument or an interpolation,
for example `list.Concat` arguments. 3,791 of the equal endpoints sit in a
list that holds a comprehension, a let clause or `...`, where the written
count is not the evaluated count.

## V3 K11 recomputed

Over the note's full denominator of 401,865 native field endpoints. A
pair answers two endpoints, an `added` or `removed` entry one. Percent of
the native field endpoints:

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| K11 (LX-74h), with equal pairs | 27.54 | 46.96 | 6.64 | 71.44 | 40.82 | 33.85 | 23.47 | 45.12 | 20.27 |
| K11 (LX-74h), without equal pairs | 5.31 | 3.85 | 0.74 | 5.25 | 5.81 | 5.44 | 2.69 | 5.19 | 2.11 |
| V3(i) every V1 endpoint, with equal pairs | 59.26 | 53.61 | 47.48 | 83.58 | 88.51 | 35.32 | 56.74 | 68.64 | 50.87 |
| V3(i) every V1 endpoint, without equal pairs | 13.58 | 4.19 | 4.01 | 9.48 | 15.66 | 5.72 | 6.75 | 10.27 | 5.10 |
| V3(ii) equal-count V1 endpoints, with equal pairs | 40.14 | 51.56 | 44.24 | 73.04 | 73.44 | 35.22 | 50.84 | 59.33 | 46.67 |
| V3(ii) equal-count V1 endpoints, without equal pairs | 5.88 | 3.93 | 1.06 | 5.25 | 7.01 | 5.63 | 3.09 | 5.72 | 2.37 |
| bound: (i) Q4 dropped, no fields under, with equal pairs | 99.29 | 54.04 | 83.62 | 98.37 | 85.83 | 35.84 | 79.37 | 73.91 | 78.18 |
| bound: (i) Q4 dropped, no fields under, without equal pairs | 20.91 | 4.20 | 9.55 | 13.02 | 15.33 | 5.85 | 10.37 | 11.43 | 9.45 |
| bound: (i) Q4 kept, no fields under, with equal pairs | 59.09 | 53.03 | 47.01 | 83.44 | 84.60 | 35.22 | 55.78 | 67.07 | 50.46 |
| bound: (i) Q4 kept, no fields under, without equal pairs | 13.54 | 4.18 | 3.98 | 9.44 | 15.12 | 5.70 | 6.64 | 10.06 | 5.08 |
| bound: (ii) Q4 dropped, no fields under, with equal pairs | 66.85 | 51.51 | 48.26 | 81.25 | 71.08 | 35.62 | 54.40 | 62.29 | 51.32 |
| bound: (ii) Q4 dropped, no fields under, without equal pairs | 6.20 | 3.94 | 2.89 | 5.32 | 6.76 | 5.63 | 4.11 | 5.67 | 3.62 |
| bound: (ii) Q4 kept, no fields under, with equal pairs | 40.05 | 51.03 | 43.81 | 73.04 | 70.25 | 35.15 | 50.04 | 58.06 | 46.31 |
| bound: (ii) Q4 kept, no fields under, without equal pairs | 5.85 | 3.93 | 1.05 | 5.25 | 6.75 | 5.63 | 3.05 | 5.62 | 2.36 |
| sensitivity: V3(ii) without lists holding a comprehension, let or ... item, with equal pairs | 40.14 | 48.19 | 43.76 | 73.04 | 73.19 | 34.73 | 50.18 | 58.43 | 45.93 |
| sensitivity: V3(ii) without lists holding a comprehension, let or ... item, without equal pairs | 5.88 | 3.88 | 1.04 | 5.25 | 7.01 | 5.58 | 3.08 | 5.70 | 2.35 |

Answered endpoints:

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| K11 (LX-74h), with equal pairs | 4,207 | 17,679 | 14,999 | 21,803 | 25,571 | 10,067 | 94,326 | 79,327 | 68,755 |
| K11 (LX-74h), without equal pairs | 811 | 1,451 | 1,675 | 1,601 | 3,639 | 1,619 | 10,796 | 9,121 | 7,157 |
| V3(i) every V1 endpoint, with equal pairs | 9,054 | 20,182 | 107,329 | 25,510 | 55,441 | 10,502 | 228,018 | 120,689 | 172,577 |
| V3(i) every V1 endpoint, without equal pairs | 2,074 | 1,576 | 9,073 | 2,892 | 9,811 | 1,700 | 27,126 | 18,053 | 17,315 |
| V3(ii) equal-count V1 endpoints, with equal pairs | 6,133 | 19,411 | 100,009 | 22,291 | 45,998 | 10,475 | 204,317 | 104,308 | 158,319 |
| V3(ii) equal-count V1 endpoints, without equal pairs | 899 | 1,481 | 2,387 | 1,603 | 4,392 | 1,673 | 12,435 | 10,048 | 8,043 |
| bound: (i) Q4 dropped, no fields under, with equal pairs | 15,169 | 20,343 | 189,019 | 30,021 | 53,761 | 10,659 | 318,972 | 129,953 | 265,211 |
| bound: (i) Q4 dropped, no fields under, without equal pairs | 3,195 | 1,581 | 21,583 | 3,975 | 9,601 | 1,739 | 41,674 | 20,091 | 32,073 |
| bound: (i) Q4 kept, no fields under, with equal pairs | 9,028 | 19,965 | 106,254 | 25,466 | 52,990 | 10,475 | 224,178 | 117,924 | 171,188 |
| bound: (i) Q4 kept, no fields under, without equal pairs | 2,068 | 1,575 | 8,996 | 2,882 | 9,472 | 1,695 | 26,688 | 17,692 | 17,216 |
| bound: (ii) Q4 dropped, no fields under, with equal pairs | 10,213 | 19,392 | 109,090 | 24,799 | 44,523 | 10,593 | 218,610 | 109,520 | 174,087 |
| bound: (ii) Q4 dropped, no fields under, without equal pairs | 947 | 1,484 | 6,540 | 1,623 | 4,235 | 1,673 | 16,502 | 9,962 | 12,267 |
| bound: (ii) Q4 kept, no fields under, with equal pairs | 6,119 | 19,212 | 99,035 | 22,291 | 44,001 | 10,453 | 201,111 | 102,076 | 157,110 |
| bound: (ii) Q4 kept, no fields under, without equal pairs | 893 | 1,480 | 2,369 | 1,603 | 4,231 | 1,673 | 12,249 | 9,880 | 8,018 |
| sensitivity: V3(ii) without lists holding a comprehension, let or ... item, with equal pairs | 6,133 | 18,143 | 98,914 | 22,291 | 45,844 | 10,327 | 201,652 | 102,738 | 155,808 |
| sensitivity: V3(ii) without lists holding a comprehension, let or ... item, without equal pairs | 899 | 1,461 | 2,354 | 1,603 | 4,392 | 1,659 | 12,368 | 10,014 | 7,976 |

- V3(i), every V1 endpoint: 56.74 percent with equal pairs,
  6.75 without. Without NetMeta 68.64 and 10.27.
- V3(ii), equal-count V1 endpoints: 50.84 percent with equal pairs
  (204,317), 3.09 without. Without NetMeta 59.33 and
  5.72. NetMeta alone reads 44.24.
- Sensitivity: V3(ii) without the equal endpoints in a list that holds a
  comprehension, let or `...` item (and the fields under them) reads
  201,652 (50.18 percent), 719 over the line.

The bounds against V3(ii): Q4 dropped admits 17,499 endpoints that Q4
refuses, 218,610 in all (54.40 percent). Q4 kept without the
fields under answers 201,111 (50.04 percent). The fields under add
3,206. The 17,499, by the first Q4 condition they fail, followed up
the parents:

- file level not plain (Q10), where LX-74h refuses the field that holds
  the list: 11,725
- a parent that is a list-element repeat outside the admitted set:
  2,674
- a written path not one label under its parent's: 2,086
- a parent repeated by a reopened chain: 1,014

By subject and admission set:

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| all: file level not plain (Q10) | 6,141 | 0 | 5,253 | 4,555 | 576 | 180 | 16,705 | 11,452 | 16,129 |
| all: parent a list-element repeat outside the set | 0 | 0 | 2,858 | 0 | 0 | 0 | 2,858 | 0 | 2,858 |
| all: parent repeated: chain reopened | 0 | 18 | 70,379 | 0 | 54 | 4 | 70,455 | 76 | 70,401 |
| all: parent repeated: comprehension bodies | 0 | 0 | 880 | 0 | 48 | 0 | 928 | 48 | 880 |
| all: parent repeated: other | 0 | 0 | 0 | 0 | 93 | 0 | 93 | 93 | 0 |
| all: path not one label under its parent | 0 | 360 | 3,395 | 0 | 0 | 0 | 3,755 | 360 | 3,755 |
| equal-count: file level not plain (Q10) | 4,094 | 0 | 4,519 | 2,508 | 468 | 136 | 11,725 | 7,206 | 11,257 |
| equal-count: parent a list-element repeat outside the set | 0 | 0 | 2,674 | 0 | 0 | 0 | 2,674 | 0 | 2,674 |
| equal-count: parent repeated: chain reopened | 0 | 0 | 956 | 0 | 54 | 4 | 1,014 | 58 | 960 |
| equal-count: path not one label under its parent | 0 | 180 | 1,906 | 0 | 0 | 0 | 2,086 | 180 | 2,086 |
| static equal-count: file level not plain (Q10) | 4,094 | 0 | 4,495 | 2,484 | 432 | 136 | 11,641 | 7,146 | 11,209 |
| static equal-count: parent a list-element repeat outside the set | 0 | 0 | 2,674 | 0 | 0 | 0 | 2,674 | 0 | 2,674 |
| static equal-count: parent repeated: chain reopened | 0 | 0 | 956 | 0 | 54 | 0 | 1,010 | 54 | 956 |
| static equal-count: path not one label under its parent | 0 | 0 | 240 | 0 | 0 | 0 | 240 | 0 | 240 |

Admitted entries by admission set:

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| all, Q4 kept: added entries | 1,004 | 25 | 3,022 | 1,119 | 1,797 | 0 | 6,967 | 3,945 | 5,170 |
| all, Q4 kept: admitted endpoints with equal pairs | 4,821 | 2,286 | 91,255 | 3,663 | 27,419 | 408 | 129,852 | 38,597 | 102,433 |
| all, Q4 kept: admitted endpoints without equal pairs | 1,257 | 124 | 7,321 | 1,281 | 5,833 | 76 | 15,892 | 8,571 | 10,059 |
| all, Q4 kept: changed entries | 126 | 31 | 447 | 74 | 1,090 | 27 | 1,795 | 1,348 | 705 |
| all, Q4 kept: equal entries | 1,782 | 1,081 | 41,967 | 1,191 | 10,793 | 166 | 56,980 | 15,013 | 46,187 |
| all, Q4 kept: removed entries | 1 | 37 | 3,405 | 14 | 1,856 | 22 | 5,335 | 1,930 | 3,479 |
| all: added entries | 1,441 | 25 | 5,994 | 1,556 | 1,868 | 18 | 10,902 | 4,908 | 9,034 |
| all: admitted endpoints with equal pairs | 10,962 | 2,664 | 174,020 | 8,218 | 28,190 | 592 | 224,646 | 50,626 | 196,456 |
| all: admitted endpoints without equal pairs | 2,384 | 130 | 19,908 | 2,374 | 5,962 | 120 | 30,878 | 10,970 | 24,916 |
| all: changed entries | 471 | 33 | 3,040 | 402 | 1,110 | 27 | 5,083 | 2,043 | 3,973 |
| all: equal entries | 4,289 | 1,267 | 77,056 | 2,922 | 11,114 | 236 | 96,884 | 19,828 | 85,770 |
| all: removed entries | 1 | 39 | 7,834 | 14 | 1,874 | 48 | 9,810 | 1,976 | 7,936 |
| equal-count, Q4 kept: added entries | 0 | 2 | 8 | 0 | 1 | 0 | 11 | 3 | 10 |
| equal-count, Q4 kept: admitted endpoints with equal pairs | 1,912 | 1,533 | 84,036 | 488 | 18,430 | 386 | 106,785 | 22,749 | 88,355 |
| equal-count, Q4 kept: admitted endpoints without equal pairs | 82 | 29 | 694 | 2 | 592 | 54 | 1,453 | 759 | 861 |
| equal-count, Q4 kept: changed entries | 41 | 11 | 300 | 1 | 289 | 27 | 669 | 369 | 380 |
| equal-count, Q4 kept: equal entries | 915 | 752 | 41,671 | 243 | 8,919 | 166 | 52,666 | 10,995 | 43,747 |
| equal-count, Q4 kept: removed entries | 0 | 5 | 86 | 0 | 13 | 0 | 104 | 18 | 91 |
| equal-count: added entries | 0 | 2 | 80 | 0 | 1 | 0 | 83 | 3 | 82 |
| equal-count: admitted endpoints with equal pairs | 6,006 | 1,713 | 94,091 | 2,996 | 18,952 | 526 | 124,284 | 30,193 | 105,332 |
| equal-count: admitted endpoints without equal pairs | 136 | 33 | 4,865 | 22 | 596 | 54 | 5,706 | 841 | 5,110 |
| equal-count: changed entries | 68 | 13 | 2,337 | 11 | 291 | 27 | 2,747 | 410 | 2,456 |
| equal-count: equal entries | 2,935 | 840 | 44,613 | 1,487 | 9,178 | 236 | 59,289 | 14,676 | 50,111 |
| equal-count: removed entries | 0 | 5 | 111 | 0 | 13 | 0 | 129 | 18 | 116 |
| static equal-count, Q4 kept: added entries | 0 | 0 | 3 | 0 | 1 | 0 | 4 | 1 | 3 |
| static equal-count, Q4 kept: admitted endpoints with equal pairs | 1,912 | 464 | 83,516 | 488 | 18,304 | 244 | 104,928 | 21,412 | 86,624 |
| static equal-count, Q4 kept: admitted endpoints without equal pairs | 82 | 10 | 674 | 2 | 592 | 40 | 1,400 | 726 | 808 |
| static equal-count, Q4 kept: changed entries | 41 | 5 | 293 | 1 | 289 | 20 | 649 | 356 | 360 |
| static equal-count, Q4 kept: equal entries | 915 | 227 | 41,421 | 243 | 8,856 | 102 | 51,764 | 10,343 | 42,908 |
| static equal-count, Q4 kept: removed entries | 0 | 0 | 85 | 0 | 13 | 0 | 98 | 13 | 85 |
| static equal-count: added entries | 0 | 0 | 75 | 0 | 1 | 0 | 76 | 1 | 75 |
| static equal-count: admitted endpoints with equal pairs | 6,006 | 464 | 91,881 | 2,972 | 18,790 | 380 | 120,493 | 28,612 | 101,703 |
| static equal-count: admitted endpoints without equal pairs | 136 | 10 | 4,839 | 22 | 596 | 40 | 5,643 | 804 | 5,047 |
| static equal-count: changed entries | 68 | 5 | 2,327 | 11 | 291 | 20 | 2,722 | 395 | 2,431 |
| static equal-count: equal entries | 2,935 | 227 | 43,521 | 1,475 | 9,097 | 170 | 57,425 | 13,904 | 48,328 |
| static equal-count: removed entries | 0 | 0 | 110 | 0 | 13 | 0 | 123 | 13 | 110 |
| under: all, Q4 kept: added entries | 6 | 0 | 45 | 10 | 183 | 0 | 244 | 199 | 61 |
| under: all, Q4 kept: admitted endpoints with equal pairs | 26 | 217 | 1,075 | 44 | 2,451 | 27 | 3,840 | 2,765 | 1,389 |
| under: all, Q4 kept: admitted endpoints without equal pairs | 6 | 1 | 77 | 10 | 339 | 5 | 438 | 361 | 99 |
| under: all, Q4 kept: changed entries | 0 | 0 | 7 | 0 | 16 | 0 | 23 | 16 | 7 |
| under: all, Q4 kept: equal entries | 10 | 108 | 499 | 17 | 1,056 | 11 | 1,701 | 1,202 | 645 |
| under: all, Q4 kept: removed entries | 0 | 1 | 18 | 0 | 124 | 5 | 148 | 130 | 24 |
| under: equal-count, Q4 kept: added entries | 6 | 0 | 2 | 0 | 122 | 0 | 130 | 128 | 8 |
| under: equal-count, Q4 kept: admitted endpoints with equal pairs | 14 | 199 | 974 | 0 | 1,997 | 22 | 3,206 | 2,232 | 1,209 |
| under: equal-count, Q4 kept: admitted endpoints without equal pairs | 6 | 1 | 18 | 0 | 161 | 0 | 186 | 168 | 25 |
| under: equal-count, Q4 kept: changed entries | 0 | 0 | 7 | 0 | 13 | 0 | 20 | 13 | 7 |
| under: equal-count, Q4 kept: equal entries | 4 | 99 | 478 | 0 | 918 | 11 | 1,510 | 1,032 | 592 |
| under: equal-count, Q4 kept: removed entries | 0 | 1 | 2 | 0 | 13 | 0 | 16 | 14 | 3 |
| under: static equal-count, Q4 kept: added entries | 6 | 0 | 0 | 0 | 122 | 0 | 128 | 128 | 6 |
| under: static equal-count, Q4 kept: admitted endpoints with equal pairs | 14 | 0 | 399 | 0 | 1,969 | 16 | 2,398 | 1,999 | 429 |
| under: static equal-count, Q4 kept: admitted endpoints without equal pairs | 6 | 0 | 5 | 0 | 161 | 0 | 172 | 167 | 11 |
| under: static equal-count, Q4 kept: changed entries | 0 | 0 | 2 | 0 | 13 | 0 | 15 | 13 | 2 |
| under: static equal-count, Q4 kept: equal entries | 4 | 0 | 197 | 0 | 904 | 8 | 1,113 | 916 | 209 |
| under: static equal-count, Q4 kept: removed entries | 0 | 0 | 1 | 0 | 13 | 0 | 14 | 13 | 1 |

## V4 index pairing on unequal counts

Population: the revisions holding a V1 endpoint whose enclosing list is
identified on both sides with different element counts (93
revisions, 136 lists). Seed 7474: `random.Random(7474).sample` over
the revision ids sorted, 30 drawn. For each such list the native
comparison is the token stream of each written element, aligned by
`difflib.SequenceMatcher` (no autojunk). A list reads `shift` when the
alignment matches an element as equal at a different index, so index
pairing reports it changed. It reads `no element kept equal` when the
alignment keeps no element equal: every element was rewritten, so there
is nothing a shift could be measured on, and index pairing calls each
paired element `changed`. Otherwise it reads `index pairing names it`:
every element the alignment keeps equal sits at its own index, and index
pairing's `changed`, `added` and `removed` fall on the elements the
alignment touches. A revision is `mixed` when its lists differ.
"Shifted" counts the elements matched equal at another index, "index
changed" the positions index pairing reports changed.

| Revision (commit:path) | Subject | Class | Lists: before -> after elements, class, shifted, index changed |
| --- | --- | --- | --- |
| `a5851cabc3e3:addons/cert-manager/template.cue` | catalog | index pairing names it | `output.spec.components` 3 -> 5, index pairing names it, 0, 0 |
| `96d9b2606cb9:addons/fluxcd/resources/components/source-controller.cue` | catalog | index pairing names it | `sourceController.properties.ports` 1 -> 2, index pairing names it, 0, 0 |
| `3fec7c3b0f15:addons/grafana/resources/common.cue` | catalog | shift | `commonPolicies` 3 -> 4, shift, 1, 2 |
| `3fec7c3b0f15:addons/kube-state-metrics/resources/common.cue` | catalog | shift | `commonPolicies` 2 -> 4, shift, 1, 1 |
| `3fec7c3b0f15:addons/node-exporter/resources/common.cue` | catalog | shift | `commonPolicies` 2 -> 4, shift, 1, 1 |
| `8eb1e0857521:experimental/addons/backstage/resources/vela-adapt.cue` | catalog | index pairing names it | `adaptor.traits` 1 -> 2, index pairing names it, 0, 0 |
| `3e635ca7f4e1:addons/grafana/template.cue` | catalog | mixed | `output.spec.policies` 7 -> 3, no element kept equal, 0, 3; `output.spec.workflow.steps` 6 -> 3, shift, 2, 3 |
| `d4d632523aeb:addons/loki/template.cue` | catalog | mixed | `output.spec.workflow.steps` 4 -> 5, shift, 1, 2; `output.spec.workflow.steps[2].outputs` 2 -> 3, index pairing names it, 0, 0; `output.spec.workflow.steps[3].inputs` 2 -> 1, no element kept equal, 0, 1 |
| `d4d632523aeb:addons/prometheus-server/template.cue` | catalog | shift | `output.spec.workflow.steps` 3 -> 5, shift, 1, 1 |
| `3e7001cb55ff:addons/loki/resources/agent-vector.cue` | catalog | index pairing names it | `vector.properties.volumeMounts.configMap` 2 -> 1, index pairing names it, 0, 0 |
| `9196c149d24e:addons/grafana/resources/grafana.cue` | catalog | shift | `grafana.traits` 4 -> 3, shift, 3, 3 |
| `9196c149d24e:addons/prometheus-server/resources/prometheus-server.cue` | catalog | index pairing names it | `prometheusServer._traits` 7 -> 6, index pairing names it, 0, 0 |
| `dac001d0ecd2:addons/velaux/resources/apiserver.cue` | catalog | index pairing names it | `apiserver.traits` 1 -> 2, index pairing names it, 0, 0 |
| `e834a18758d6:internal/ci/github/trybot.cue` | cue | shift | `workflows.trybot.jobs.test.steps` 15 -> 14, shift, 10, 10 |
| `f4a2424e7e4f:internal/ci/github/trybot.cue` | cue | shift | `workflows.trybot.jobs.test.steps` 13 -> 14, shift, 10, 10 |
| `ffdf382de7a0:internal/ci/github/trybot.cue` | cue | shift | `workflows.trybot.jobs.test.steps` 11 -> 12, shift, 1, 1 |
| `d1d924412e31:third_party/app-kit/appkit/catalog/catalog.cue` | fathom | shift | `entries` 35 -> 54, shift, 17, 21 |
| `313df03ccdf4:schema/plan/testdata/valid.cue` | fathom | index pairing names it | `plan.tasks` 5 -> 8, index pairing names it, 0, 0 |
| `ff1f0f1f158b:schema/plan/testdata/valid.cue` | fathom | index pairing names it | `plan.tasks` 4 -> 5, index pairing names it, 0, 0 |
| `5983251d065b:schema/plan/testdata/valid.cue` | fathom | index pairing names it | `plan.tasks` 2 -> 4, index pairing names it, 0, 0 |
| `40f6a308917c:third_party/app-kit/appkit/catalog/catalog.cue` | kit | shift | `entries` 35 -> 54, shift, 17, 21 |
| `7297afa510c1:deploy/dashboards/base.cue` | netmeta | index pairing names it | `_infoPanels` 4 -> 6, index pairing names it, 0, 0 |
| `8f430eb2e84e:deploy/single-node/defs.cue` | netmeta | shift | `k8s_list` 10 -> 11, shift, 2, 2 |
| `ed4246acd7f1:deploy/single-node/k8s/grafana/grafana.cue` | netmeta | shift | `StatefulSet.grafana.spec.template.spec.containers[0].env` 13 -> 14, shift, 11, 11 |
| `0bb6c4dd2247:deploy/single-node/k8s/clickhouse/files.cue` | netmeta | index pairing names it | `_files.SamplerConfig.cfg.structure` 3 -> 4, index pairing names it, 0, 0 |
| `305280625aa7:deploy/dashboards/netmeta/dashboards.cue` | netmeta | shift | `dashboards.[T=string].templating.list` 13 -> 16, shift, 4, 4 |
| `23e697d96cf7:deploy/dashboards/netmeta/dashboards.cue` | netmeta | shift | `dashboards.[T=string].templating.list` 10 -> 12, shift, 1, 1 |
| `4676a923cf08:deploy/dashboards/netmeta/dashboards.cue` | netmeta | index pairing names it | `dashboards.[T=string].templating.list` 2 -> 10, index pairing names it, 0, 1 |
| `3e89e36f8db5:deploy/dashboards/netmeta/NetMeta_Relations.cue` | netmeta | shift | `dashboards.Traffic Relations.templating.list` 9 -> 10, shift, 6, 9 |
| `13c958181096:deploy/single-node/goflow/deployment.cue` | netmeta | no element kept equal | `k8s.deployments.goflow.spec.template.spec.containers[0].ports` 4 -> 3, no element kept equal, 0, 3 |

Sample revisions: 12 `index pairing names it`, 15 `shift`, 1 `no element kept equal`, 2 `mixed`. Lists: 13 `index pairing names it`, 17 `shift`, 3 `no element kept equal`, of 33. The population by subject:

| Measure | kit | cue | netmeta | fathom | catalog | dagger | pooled | pooled without netmeta | pooled without kubevela |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| lists: index pairing names it | 10 | 1 | 9 | 6 | 21 | 0 | 47 | 38 | 26 |
| lists: no element kept equal | 4 | 1 | 2 | 1 | 28 | 0 | 36 | 34 | 8 |
| lists: shift | 4 | 8 | 19 | 4 | 18 | 0 | 53 | 34 | 35 |
| revisions: index pairing names it | 0 | 1 | 7 | 6 | 16 | 0 | 30 | 23 | 14 |
| revisions: mixed | 2 | 0 | 3 | 1 | 7 | 0 | 13 | 10 | 6 |
| revisions: no element kept equal | 1 | 1 | 1 | 0 | 8 | 0 | 11 | 10 | 3 |
| revisions: shift | 2 | 8 | 13 | 3 | 13 | 0 | 39 | 26 | 26 |
| unequal-count lists | 18 | 10 | 30 | 11 | 67 | 0 | 136 | 106 | 69 |
| unequal-count revisions | 5 | 10 | 24 | 10 | 44 | 0 | 93 | 69 | 49 |

## V5 the pinned tooling's path for a field in a list element

Fixtures, run in their own directory (paths below read `FIXTURES`):

`f1.cue`:

```cue
package p

l: [{name: "a", port: 1}, {name: "b", port: 2}]
m: [[{n: 1}], [{n: 2}, {n: 3}]]
x: l[1].name
y: m[1][1].n
```

`f2.cue`:

```cue
package p

l: [{name: "a"}, {name: "b"}]
l: [_, {name: "c"}]
m: [[{n: 1}], [{n: 2}, {n: 3}]]
m: [_, [_, {n: 4}]]
```

`cue export --out json f1.cue` (exit 0):

```text
{
    "l": [
        {
            "name": "a",
            "port": 1
        },
        {
            "name": "b",
            "port": 2
        }
    ],
    "m": [
        [
            {
                "n": 1
            }
        ],
        [
            {
                "n": 2
            },
            {
                "n": 3
            }
        ]
    ],
    "x": "b",
    "y": 3
}
```

`cue export -e l[1].name f1.cue` (exit 0):

```text
"b"
```

`cue export -e m[1][1].n f1.cue` (exit 0):

```text
3
```

`cue def f1.cue` (exit 0):

```text
package p

l: [{
	name: "a"
	port: 1
}, {
	name: "b"
	port: 2
}]
m: [[{
	n: 1
}], [{
	n: 2
}, {
	n: 3
}]]
x: l[1].name
y: m[1][1].n
```

`cue eval f1.cue` (exit 0):

```text
l: [{
    name: "a"
    port: 1
}, {
    name: "b"
    port: 2
}]
m: [[{
    n: 1
}], [{
    n: 2
}, {
    n: 3
}]]
x: "b"
y: 3
```

`cue export --out json f2.cue` (exit 1):

```text
l.1.name: conflicting values "c" and "b":
    ./f2.cue:3:25
    ./f2.cue:4:15
m.1.1.n: conflicting values 4 and 3:
    ./f2.cue:5:28
    ./f2.cue:6:16
```

`cue vet -c f2.cue` (exit 1):

```text
l.1.name: conflicting values "c" and "b":
    ./f2.cue:3:25
    ./f2.cue:4:15
m.1.1.n: conflicting values 4 and 3:
    ./f2.cue:5:28
    ./f2.cue:6:16
```

Native receipt (`native-lsp`, the pool's source of names), `f1.cue`, names with selection starts:

```text
l @2:0
  name @2:5
  port @2:16
  name @2:27
  port @2:38
m @3:0
  n @3:6
  n @3:16
  n @3:24
x @4:0
y @5:0
```

`cue lsp` `textDocument/documentSymbol`, `f1.cue`, names with selection starts:

```text
l @2:0
  name @2:5
  port @2:16
  name @2:27
  port @2:38
m @3:0
  n @3:6
  n @3:16
  n @3:24
x @4:0
y @5:0
```

`cue lsp` `textDocument/hover` at second `name` label (l element 1) (2:27):

```json
null
```

`cue lsp` `textDocument/hover` at `n` label in m[1][1] (3:24):

```json
null
```

`cue lsp` `textDocument/hover` at `name` in `x: l[1].name` (4:8):

```json
null
```

`cue lsp` `textDocument/definition` at `name` in `x: l[1].name` (4:8):

```json
[{"range": {"end": {"character": 31, "line": 2}, "start": {"character": 27, "line": 2}}, "uri": "file:///FIXTURES/f1.cue"}]
```

`cue lsp` `textDocument/definition` at `n` in `y: m[1][1].n` (5:11):

```json
[{"range": {"end": {"character": 25, "line": 3}, "start": {"character": 24, "line": 3}}, "uri": "file:///FIXTURES/f1.cue"}]
```

`cue lsp` `textDocument/references` at second `name` label (l element 1) (2:27):

```json
[{"range": {"end": {"character": 31, "line": 2}, "start": {"character": 27, "line": 2}}, "uri": "file:///FIXTURES/f1.cue"}, {"range": {"end": {"character": 12, "line": 4}, "start": {"character": 8, "line": 4}}, "uri": "file:///FIXTURES/f1.cue"}]
```

The pinned tooling has no symbol path with an index. The language server
nests every element's field under the list's field with the bare name
(`l > name` twice, `m > n` three times), and the native receipts the pool
used are the same tree. Hover gives nothing on these fields. Definition
resolves an indexed reference (`l[1].name`, `m[1][1].n`) to the label in
the right element, and references from that label find the reference.
The CLI writes a list element's path with numeric segments
(`l.1.name`, `m.1.1.n`) in its errors and selects with `-e 'l[1].name'`.

## For the architect

- The stop line reads on V3(ii) as the full recompute: 204,317
  (50.84 percent), GO by 3,384 endpoints. Both bounds and the
  sensitivity row also sit at or over half: Q4 kept without the fields
  under 50.04, without dynamic lists 50.18, Q4 dropped 54.40. The
  margin is thin: under one percent of the pool.
- NetMeta carries the count: 174,027 of the 224,654 V1 endpoints. Without
  it V3(ii) reads 59.33 percent, alone 44.24. Without the
  kubevela subjects it reads 46.67.
- V2's `equal` is a written count. 3,791 equal endpoints sit in a list
  with a comprehension, a let clause or `...`.
- V4: in the sample, 12 revisions read `index pairing names it`,
  15 `shift`, 1 `no element kept equal` and 2 mixed. Over the whole
  population, 30, 39, 11 and 13 (47, 53 and 36 of
  136 lists).
- The 78,611 V1 endpoints that V2 can match on neither count class are
  admitted by V3(i) and not by V3(ii).

## Go or stop

LX-74v sizing: GO. V3(ii) reads 204,317 of 401,865 (50.84 percent) with
equal pairs on the full pool (line 50 percent, met), 3.09 percent
without. Without NetMeta it reads 59.33 percent. This is the count's
reading for the architect's ruling, not a ruling.

## Ruling

Ruling F149 accepts the count and reads the F139-R6 line as met, by 0.84
points. The line is not raised after the reading. Without the kubevela
subjects the count reads 46.67 percent, the largest subject alone 44.24
percent, and without equal pairs 3.09 percent, so most answered
endpoints are fields the delta can state as unchanged. Identity by
index is admitted only for lists with an equal written element count at
every level, and lists holding a comprehension, a let or `...` are
withheld. Under those rules the count reads 201,652 of 401,865 (50.18
percent), the definition a build must reproduce exactly. No reader name
changes. A note follows grounding.
