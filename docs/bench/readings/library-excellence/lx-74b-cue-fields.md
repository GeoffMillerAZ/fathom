LX-74b development verdict: PASS

# LX-74b CUE field spans and fingerprints

T61 and note version 3 govern the build. The optional CUE library
door reads one source span and two fingerprints for each admitted
field or definition. The span starts at the written label or
leading alias and ends after the value or last attribute. The
signature takes the tokens before the colon and the body takes the
tokens after it. Both drop comments and normalize separators.
Interpolated string segments retain their written bytes. This fact
has no context value and makes no claim about unification or
reference resolution.

## Native development pool

The CUE v0.16.1 language server supplied the names and start
anchors. An independent lexer supplied the node ends, both token
streams, and UTF-8 byte coordinates. Pinned CUE formatting validated
the native edits. The frozen source receipt SHA-256 is
`f4a4312950eb22b9b9e527b408524543c5fe2d9f8a31e2a9ca1ef495e5de40e2`.
The kit cohort contains distinct CUE blobs from both sides of the
23 kit pin commits.

| Subject | Files | Native symbols | Admitted symbols | Files with admitted symbols |
| --- | ---: | ---: | ---: | ---: |
| CUE | 16 | 511 | 391 | 13 |
| NetMeta | 86 | 20,580 | 20,580 | 34 |
| Fathom | 65 | 1,967 | 1,967 | 45 |
| Kit pins | 544 | 23,290 | 23,290 | 431 |
| Total | 711 | 46,348 | 46,228 | 523 |

The first K2 pass found 1,058 apparent product-only symbols. It
counted 1,037 synthesized test symbols. The remaining 21 fields
belong to five module files where the language server returned no
symbols. T61 C8 withholds each of those files and retains their five
inputs as controls. The independent lexer and SDK token check
agreed on the count pool. The native formatter rewrote tokens in
10 files, which were outside the equal-format pair supply. The
language server's end was one byte into the final bottom token on
66 fields. Those ends were kept as a separate comparison column.

## Development bars

| Bar | Result |
| --- | --- |
| A1 | 46,228 exact spans in 523 contributing files, including 23,290 kit symbols. Both directions and all byte coordinates matched. |
| A2 | All admitted body and signature hashes matched the hashes of independently derived streams. 300 equal pairs, 350 unequal pairs and 65 extra equal pairs for shape coverage matched. |
| A3 | 80 each of leaf changes, optional markers, inserted comments, reindentation and fields inserted into structs. Every affected and unaffected admitted field matched across both documents. |
| A4 | 624 natural package or import files, five natural module files, and 10 seeds each for incomplete reads, BOM, CR and `@experiment`. All required symbols withheld. |
| A5 | Both directions matched for each graded shape below. Each graded shape had at least 10 A2 edit sites. |
| A6 | 711 incumbent SDK documents match after stripping only the newly added fields. Direct ExtractDoc bytes match for all 711 CUE inputs and all eight Timoni fixture inputs. Existing extractor and CLI output goldens pass. The five schema descriptions and their golden and published copies agree. |
| A7 | All 20 corruptions rejected, including a shifted end in a bottom token, a doubled interpolation parenthesis, false values on withheld symbols and swapped values after sorting. |
| A8 | 46,228 of 46,348 native symbols admitted (99.74%). All 51 generated skips were predicted. Two natural `@experiment` files withheld 120 native symbols. The kit cohort admitted 100%. |

A2 used seed 7474 for the five equal kinds and five of the near-miss
kinds. Seed 7461 supplied the two remaining strata. The attribute
stratum had five natural witnesses and 45 seeds. Removing a comma
from a one-line list had one eligible natural witness out of nine
candidates and 49 seeds. Four trailing-comma candidates and one
operator supplement were rejected by the native formatter. A3 used
seed 746103 and all 400 registered mutations passed.

The first reading counted the same edit more than once when it
changed both an ancestor and a descendant. Its frozen manifest
remains the first receipt. FIX 1 retains the first witness at each
source edit site, then supplies the missing sites from the same
pinned population and seed. Source identity and exact edit offsets
are counted independently of the field anchor. The repaired
manifest was frozen before the reader replay. The grader rejected
a control with 50 symbols but only 49 source sites.

| Near-miss stratum | First distinct sites | Repaired distinct sites | Repaired distinct symbols |
| --- | ---: | ---: | ---: |
| Number respelling | 30 | 50 | 50 |
| Operator change | 37 | 50 | 50 |
| One string byte changed | 31 | 50 | 50 |
| Nested optional marker | 50 | 50 | 50 |
| Identifier quoted | 50 | 50 | 50 |
| Attribute changed | 50 | 50 | 50 |
| List comma removed | 50 | 50 | 50 |

The independent formatter accepted the two natural experiment files,
all five natural module files, and all BOM, CR and experiment
controls. It rejected all 10 incomplete controls. The emitted
withhold reason is `no-exact-node` for every incumbent symbol in
each of those files. The development grader counted 2,087 withheld
symbol records across the pool.

## Natural shape coverage

A5 groups frozen witnesses by source identity and the physical edit
site. Multiple field anchors at one site count once per shape. A
formatter rewrite counts once for each shape it exercises in that
source. The first table counted 13 chain grades as sites. They
represent 11 physical sites. Every graded shape meets the same
10-site floor. A constructed ancestor duplicate with 10 grades
and nine sites fails that floor. The corrected counts use the
same graded product receipts.

| Shape | Native admitted spans | A2 grades | Distinct A2 sites | Grade |
| --- | ---: | ---: | ---: | --- |
| alias | 7 | 1 | 1 | Below 30 |
| attribute | 9 | 5 | 5 | Below 30 |
| bottom-end | 66 | 11 | 11 | Matched |
| chain | 2,421 | 13 | 11 | Matched |
| comprehension | 459 | 15 | 15 | Matched |
| embed | 4,104 | 15 | 15 | Matched |
| interpolation | 248 | 31 | 27 | Matched |
| let-value | 15 | 3 | 3 | Below 30 |
| list | 28,442 | 112 | 111 | Matched |
| multiline-string | 655 | 41 | 34 | Matched |
| optional | 937 | 42 | 42 | Matched |
| postfix-alias | 15 | 1 | 1 | Below 30 |
| quoted | 5,347 | 32 | 32 | Matched |
| raw-string | 125 | 11 | 11 | Matched |
| required | 1,233 | 178 | 140 | Matched |
| under-aliased-label | 62 | 11 | 11 | Matched |
| under-dynamic | 32 | 17 | 17 | Matched |
| under-pattern | 212 | 21 | 21 | Matched |
| value/list | 4,531 | 52 | 52 | Matched |
| value/other-expression | 6,306 | 190 | 169 | Matched |
| value/scalar | 26,989 | 261 | 232 | Matched |
| value/struct | 8,402 | 212 | 205 | Matched |

The independent operator owns the native holdout preflight and the
reader run. LX-74b remains open pending that reading.
