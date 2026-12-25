# LP2-58b the pack for Python and TypeScript

LP2-58b verdict: Python PASS. TypeScript and JavaScript NOT GRADED, so `pack` refuses them as `unmeasured`. LP2-138 ran them later, see `lp2-138-pack-typescript.md`.

## Method

- Subjects and pins: `calibration/oracles/lang-library/lp2-58b/subjects.json`.
- Commits: walked back from each pin, single parent only, the first 50 with at least three needed declarations.
- Needed: what scip-python 0.6.6 resolves from the changed declarations to a module-level declaration or method in the tree and outside them.
- Diff: non-test source files that were added or changed, renames off.
- Score: the share of needed declarations whose name line the output holds, averaged over commits.
- Baseline: aider-chat 0.86.2 with scipy 1.18.1 and numpy 2.3.5, a token counted as a byte, the changed files as chat files.
- Run: the command at the top of `record.py`. `record.json` holds counts, sizes and a digest of each map.

## Python

150 commits. Plans over budget: 0. Byte-equal reruns were checked on 28 plans, unequal: 0.

| Subject | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|
| all | 8 KiB | 0.823 | 0.194 | 0.637 |
| all | 32 KiB | 0.919 | 0.360 | 0.802 |
| flask | 8 KiB | 0.792 | 0.138 | 0.487 |
| flask | 32 KiB | 0.945 | 0.280 | 0.629 |
| jinja | 8 KiB | 0.804 | 0.179 | 0.744 |
| jinja | 32 KiB | 0.864 | 0.348 | 0.913 |
| requests | 8 KiB | 0.874 | 0.266 | 0.680 |
| requests | 32 KiB | 0.948 | 0.451 | 0.865 |

The last column also credits aider with every needed declaration in a given file, at no bytes. The bar is the mean over all commits and is met against that column. jinja at 32 KiB is under it.

## TypeScript

The run was stopped early. These partial means are not a grade.

| Subject | Commits | Budget | Pack | aider with the given files credited |
|---|---|---|---|---|
| hono | 19 | 8 KiB | 0.731 | 0.675 |
| hono | 19 | 32 KiB | 0.808 | 0.705 |
| zod | 10 | 8 KiB | 0.329 | 0.681 |
| zod | 10 | 32 KiB | 0.489 | 0.704 |
| query | 4 | 8 KiB | 0.562 | 0.627 |
| query | 4 | 32 KiB | 0.719 | 0.658 |

- The name reader of LP2-47c refuses a whole file on any grammar recovery. That includes the main schema files of zod, so some packs there are empty.
- One pack run on query took 18 s with an anchor that reads no script file. The existing tree read is the cost. 150 commits do not fit the 20 minute limit.
- To grade: speed up the tree read or pick smaller trees by a rule written first, then set `packAdmitsScript`.

## Limits

- The Python run took about 30 minutes with three processes, over the 20 minute limit.
- The 3 trial commits of flask are the first 3 of its 50.
- The record was made before two later fixes: the script stop list, and the reading of `from` and dotted `import` statements. The final build gives the same spans as the recorded build on all 150 commits at both budgets.
- Needed leaves out instance attributes, class attributes, parameters and locals.
