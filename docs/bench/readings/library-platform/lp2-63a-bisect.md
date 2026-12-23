# LP2-63a: bisect over an ordered list of trees

Date: 2026-12-23. Predicate: `pinned`.

## Method

Each history is one workflow file or Dockerfile. Its steps are the first-parent commits that touched it, up to a pinned commit. The subjects and commits are in `calibration/oracles/lang-library/lp2-63a/subjects.json`. The native readers are `@actions/workflow-parser` 0.3.62 (GitHub) and BuildKit 0.33.1. `record.py` runs them on every original version of every file. The replayed text is reduced to what names an action or an image: `reduce.cjs` prunes each workflow and Dockerfiles keep their directives, `FROM` and `ARG` lines. `TestFindFlipsAgreesWithNativeHistory` replays the recorded versions offline and compares each flip by path, entity, name, occurrence, direction and both step numbers. A second run of `record.py` wrote byte-equal files.

## Result

| Measure | Bar | Measured |
|---|---|---|
| projects | 3 | 8 |
| histories | | 22 |
| steps | 1,000 | 1,649 |
| native flips graded | 40 | 189 |
| to pinned | 10 | 158 |
| to not pinned | 10 | 31 |
| histories with more than one flip | 10 | 18 |
| flips the tool and the parsers disagree on | 0 | 0 |
| masked flips answered by a window | all | 185 of 189 |

Extractions: 1,331. Reused by digest: 311. Most of the reuse comes from the reduction, so it does not measure reuse on whole files.

## Where the bar is not met

4 masked flips get no window. In each the new answer held for one step: the next step turns back or drops the site. With that step unreadable no other step holds evidence of the flip. The answer is an unknown span over the step. The test requires exactly that shape.

1 flip is not graded. GitHub's parser refuses some versions of one file whole, so it gives no answer there. The tool reads those versions. 35 of the file versions are refused.

A run before the reduction replayed the whole files and gave the same flip counts with no disagreement. That corpus is over the repository's file size limit and is not kept.

## Choices the row did not state

- The entity of a Dockerfile stage is its alias, else `stage[n]`. The fact entity of a stage with no alias holds the written ref, which a flip changes.
- `Dockerfile.dev` and `Dockerfile-alpine` are read as Dockerfiles. The reader alone leaves them unclassified.
- The histories were chosen by a text prefilter for files that flip. They do not measure how often a flip happens.

## Not proven

- The steps of a composite action are not read. A gap row says so.
- A flip that is undone inside an unknown span does not show. The span is listed.
- No subject has a FROM set by a build argument.
- The offline test does not read whole files, so it does not show that other content leaves the answers unchanged.
