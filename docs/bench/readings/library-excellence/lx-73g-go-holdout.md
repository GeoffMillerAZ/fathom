# LX-73g · Two Go kind-completeness holdouts

The first cohort recorded B3 INCONCLUSIVE at the instrument and B4 PASS.
Campaign A4 recorded B3 PASS and B4 FAIL as graded. Its three-subject
native preflight supplied 448 files against the separate pooled floor of
100 for each bar. One subject supplied 398 of the 448. The other two
supplied 30 and 20. The preflight's set bounds the marked files only
together with the never-selected tracked files: files every native arm
excludes through the build, with no package error in that arm. The
never-selected count, N3, holds them apart from grading supply (K641).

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

## Corrected re-reading (F138)

The architect accepted outcome (a) under F138-R1. The A4 verdicts do not
change: B3 PASS and B4 FAIL as graded, and the holdout pass tally stays at
11. The as-run grader is kept as
`calibration/oracles/dep-coverage/lx73g_a4_grade_asrun.py`, byte-identical
to the A4 grade digest `2c0f38127714`. Its B4 conjunction counted every
marked file outside the preflight set as unexpected. The corrected rule in
`lx73g_b4_correction.py` subtracts the never-selected files as well. A file
is never selected when every arm excludes it through the native build with
no package error. A file a listing omits for a package error goes to the
package-error count and stays unexpected. A never-selected marked file is
exempt only when every unknown comes from a G1 membership site, and it is
reported as its own N3 count. The move floor, zero other moves and
attribution are unchanged. Four synthetic controls read FAIL, FAIL, PASS
counted apart and FAIL. Only the third differs from the as-run grader,
which fails it. Three further controls isolate a clause each and read
FAIL: a file one arm selects whose unknowns are all membership sites, a
package error recorded the way the oracle records it, and an arm whose
package listing exited non-zero. Each turns red when its clause is
loosened.

| A4 B4 reading | Marked moves | Other changes | Unexpected marked | Never selected (N3) | Package error | Verdict |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| As run, graded once | 357 | 0 | 5 | not counted | not counted | FAIL as graded |
| Corrected development re-reading, spent subjects | 357 | 0 | 0 | 5 | 0 | never called a pass |

The independent operator filled the corrected row with one offline run of
only the corrected grader over the digest-verified retained A4 outputs
(F138-R4). No product or native process ran. The pooled output SHA-256 is
`e0ec352eaaa0ab43530cf5ec56855ce00f51c73402dfba9959fc68f9761a8580`. All
five never-selected marked files carry only membership-site unknowns, as
the five-case diagnosis found.

K643 (F138-R6). The sibling scan reads a target-named sibling that imports
"C" as membership, while G1 lists a sibling's import of "C" as an other
site. The opt-in `TestK643CgoTargetSiblingCount` read every tracked Go file
of the 22 LX-73g and LX-73c development and spent pins at the main head with
LX-73c: the nine LX-73g development pins, the ten other LX-40b pins and the
three A4 subjects. No target-named file imports "C", so 0 of 2,207 marked
files has such a sibling and no native grade applies. The marked counts at
that head, which LX-73c widened, are 1,141 on the development pins, 161 on
ebpf and tcell, and 357 on A4. A G1 fixture row
pins today's membership reading.
