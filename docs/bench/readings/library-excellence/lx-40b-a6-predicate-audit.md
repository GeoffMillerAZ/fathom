# LX-40b A6 predicate audit

F138-R8 checked the frozen public grader for the independent product run on
LAND-174 `f1785f9e59630e7b93eee0efccfaeb86c546e4db`. The audit verified all 27
public source checksums, including grader `a6.py` at SHA-256
`779b641d6c9dc5341c1b5559939b6bd7e7dd4bf6a25c146c000b4242bb901ec6` and its
public source manifest at
`a1d62a61884fa2e69edf397a4fd215f5b16c96fe12bfff6bdf80e7b3465533a9`.
The check used public source and synthetic inputs and spent no subject.
F140 accepted the audit.

| Predicate | Implementation | Preregistered basis |
| --- | --- | --- |
| Input seeds consist of listed unconditional packages with an in-module import. Their member files are roots. | `native_seeds.go`, `a6.py:169–179,272–278` | C3, holdout scope, F125-R4 |
| Grade product-complete seeds. Count walks out of an embed target separately. | `a6_product_test.go:125–142`, `a6.py:475–478,524–527,536–544` | C3, C6 |
| Grade each comparable configuration against native same-module package and file closure. Package errors and unavailable truth withhold the grade. | `original/native.py:111–153`, `a6.py:204–223,518–532` | B2, C6 |
| A graded seed and arm require zero missing and zero extra files. | `a6.py:529–532,638–645` | B2, C6 |
| The pool needs at least 20 distinct graded complete seeds. | `a6.py:523,528,638–640` | F125-R4 |
| At least two subjects must supply a graded complete seed each. | `a6.py:638–640` | Holdout scope, F125-R4 |
| Below either floor the verdict is INCONCLUSIVE with observed mismatches still counted. When both floors are met, any mismatch fails and zero passes. | `a6.py:502–506,638–645` | Holdout scope, F125-R4, B2, C6 |
| Before A6 product execution, the native supply bound had to permit both floors. | `a6.py:102–106,239–248,260–262` | A6 holdout preflight, F125-R4 |

The grader checks the frozen plan, seed registry and pins, the exclusive
run marker and successful product exit, paired native and product
digests, receipt counts, and unique output and exclusion membership. The
observer checks the frozen snapshot and its stop accounting. These checks
refuse an invalid instrument run before grading. The seed-key check uses
the full registered input seed set. A complete input without comparable
native truth stays outside B2.

The frozen controls passed. A separate synthetic check graded 20
distinct complete seeds across two subjects, counted a mismatch in a
second configuration, and kept a product-complete seed without comparable
native truth outside the grade. It also kept the measured mismatch
visible below the supply floor. [A6 aggregate reading](lx-40b-a6-holdout.md)
