# LX-40b A6 holdout reading

**Verdict: INCONCLUSIVE.** A6 graded 18 distinct complete seeds against the
pooled floor of 20. The three subjects contributed 11, 6 and 1. The native
comparison found zero missing and zero extra files across 180 graded seed
and configuration pairs. Native preflight supplied 99 candidates. The
other 81 were recorded as product-stopped or unlisted.

The operator ran one product process and one grade on LAND-174
`f1785f9e59630e7b93eee0efccfaeb86c546e4db`. The five platforms were Darwin
amd64 and arm64, Linux amd64 and arm64, and Windows amd64, each with cgo off
and on. All 30 native arms returned listings without package errors or
other refusals. Each subject supplied the same counts in all ten arms.

| Subject | Native-gradable seeds per arm | Product-complete and graded per arm | Product-stopped or unlisted per arm | Graded seed and arm pairs |
| --- | ---: | ---: | ---: | ---: |
| 1 | 47 | 11 | 36 | 110 |
| 2 | 50 | 6 | 44 | 60 |
| 3 | 2 | 1 | 1 | 10 |
| Pooled distinct seeds | 99 | 18 | 81 | 180 |

The grade recorded zero embed departures and met the floor of one graded
seed in each of two subjects. The pooled floor was short by two. The
three subjects are spent.

The F138-R8 audit matched every scoring predicate to its preregistered bar
or rule. [A6 predicate audit](lx-40b-a6-predicate-audit.md)

## Preflight supply

The development count completed 206 of 1,202 package seeds (17.1%).
At that yield, 99 candidates project to about 17 complete seeds. F140
requires the native candidate bound times the development yield to reach
twice the floor for bars that count product-complete items. The A6b
preflight therefore requires at least 240 native-gradable candidates
across at least three subjects. The grade still requires 20 distinct
graded complete seeds pooled and at least one in each of two subjects.
