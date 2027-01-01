# Which lane results transfer to language coverage?

The 2026-12-24 decision in 0298a5f03 avoided a duplicate runner. Its 53 rows
are useful delivery evidence. They do not settle LBU-9's cost or quality bar.

## Recount

At d435237ef the original row list is unspecified. For a reproducible comparison
take the first 53 distinct LP2 READY events from both worker logs starting at
19:00 UTC on Dec 24 (local noon). Join each to the ledger by host, lane, row and
attempt start. Count the first implementation grade in that attempt, excluding
review and merge turns from rung comparisons. All 53 reported commits are
ancestors of d435237ef. The first ended at 21:18:26 UTC and the last at
02:51:21 UTC on Dec 25. There were 62 distinct starts and nine BLOCKED events
in the same window. This sample selects for completion.

| Measure | Plan report | Reconstruction |
|---|---:|---:|
| First grade passed | 35 | 34 |
| Avoided deep implementation | 48 | 49 |
| Finished on starting implementation rung | unspecified | 50 |
| Review reported required changes | unspecified | 41, including 26 first passes |
| Median model time | 22 min | 1,335 s |
| Median start to READY | unspecified | 2,232 s |
| Median output tokens | 36–39k by machine | 36,442 pooled |

Extending to the decision commit timestamp adds one passing row. The
membership of the historical sample remains unknown. A first grade measures
the command suite before review. A review finding is not a confirmed defect.
These were platform rows without the five replay, four reader and one resolver
strata. Neither time measures replay cost to integrated proof. The old runner
recorded totals before publication, treated unreadable review as no mandatory
findings and did not require fresh review of the repaired diff. Keep the useful
grading commands. Require a readable, current review and independent replay
before counting verified cells. Keep raw operational records private.

## What already exists

Although LBU-2 through LBU-4 are refused, indexbench dispatches cell-next,
cell-brief and cell-grade. Fourteen recipes exist. The grader checks a proven
cell's evidence or level loop. It cannot graduate a missing cohort. LBU-5,
LBU-6 and LP2-196/197 supply the loader, declared versions, recorded compiler
control and downstream support flag. LP2-197 explicitly keeps file coverage
separate. A level, a fact, a view and a version have different denominators.

The Agentic Kit branch at 0f816a8c already supplies explicit model selection
and caller-driven escalation (llmclient), capability and lineage checks
(model-catalog), CLI and API transports, replay, split-work reports, budget
accounting, eval-gate and review records. Coordination remains plan-only
(I20, 0074). The agentic-engineering designs distinguish evidence from effect
authority. The engineering runtime at fb0a641b adds candidate checkpoints,
reservations and review. Its route admits only low, medium or high and its
flat package scope does not cover this repository. A candidate cannot attest
acceptance. Do not fork these foundations or auto-merge the runtime.
