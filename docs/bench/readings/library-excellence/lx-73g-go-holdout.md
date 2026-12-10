# LX-73g · Two Go kind-completeness holdouts

The first cohort recorded B3 INCONCLUSIVE at the instrument and B4 PASS.
Campaign A4 recorded B3 PASS and B4 FAIL as graded. Its three-subject
native preflight supplied an upper bound of 448 files against the separate
pooled floor of 100 for each bar. One subject supplied 398 of the 448.
The other two supplied 30 and 20.

| Holdout | Tracked Go files | Marked files | Distinct files in raw B3 comparisons | Raw B3 file-arm pairs | B4 unverified to clean | Other verdict changes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| First cohort | 516 | 149 | 149 | 1,360 | 149 | 0 |
| A4 | 1,108 | 357 | 352 | 3,306 | 357 | 0 |

## First cohort

The sole product invocation ran on LAND-168
7f762483412f419f402d3f950b7ab48f9d1001fe. The scope-only boundaries
control moved 149 verdicts from unverified to clean on marked files.
The native preflight's separate B3 and B4 upper bounds were each 170.

The raw B3 grade had 486 missing and 486 extra import edges over 436
file-arm comparisons and 53 distinct files. The operator's module cache
sat under the checkout, so the oracle mistook external dependencies for
tree directories. The native edge comparison was inconclusive. Both subjects are spent. F121
repaired the instrument and added checks for the effective native cache
paths. The first cohort's one-shot outcome remains on record.

## Campaign A4

The sole product invocation ran on LAND-171
164a23636457dda1d3c361322d32f37245bfad3d and was graded once. All
30 native arms completed. B3 compared 352 distinct marked files across
3,306 file and arm pairs with zero missing and zero wrong import or embed
edges. The native embed-attribution gap covered one file in ten arms.

B4 moved all 357 marked verdicts from unverified to clean, with zero
other changes. The grader also flagged five marked files outside the
frozen native candidate population. That condition made the frozen B4
grade FAIL.

## Five-case diagnosis

Lane cap checked all five files against the written source and the ten
native configurations. Native selected none of the 50 file and arm
pairs. All 45 unknown emissions came from membership sites, all five
marks followed G1–G3, and all 19 written import edges matched their
source. Lane cap submitted outcome (a) under F135-R3 for architect review.
Lane cap's submission attributes the discrepancy to the grader counting
the five files as unexpected. It reads N3 as counting these files apart
from native grading supply and B4 as retaining their boundary evidence.

The A4 as-graded result above is the frozen campaign record. The source
diagnosis is independent of that grade. The three A4 subjects are spent
and eligible for Go development work.
