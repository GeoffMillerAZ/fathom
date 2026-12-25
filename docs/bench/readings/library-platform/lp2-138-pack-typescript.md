# LP2-138 the pack for TypeScript and JavaScript

LP2-138 verdict: PASS

TypeScript and JavaScript both meet the bar at 8 KiB and at 32 KiB on projects the first round did not use. `packGradedLanguages` names `go`, `python`, `typescript` and `javascript`.

## Why declarations were left out

Measured at 8 KiB on the first 50 commits of zod and mocha, which are development data.

1. A syntax error dropped the whole file. The parser rejects something in zod's three `schemas.ts` files, so they gave no declaration and their anchors were unheld. In zod, 0.57 of all needed declarations had no candidate at all, against a total missing share of 0.65. Fix: use the declarations the parser still finds and report the file as a `stop` with reason `syntax`.
2. Large anchors left no room for headers. In mocha, needed declarations of a few dozen bytes in the changed files did not fit. Fix: an anchor that would take the pack past half the budget waits for the headers.
3. Doc comments made headers large. Fix: a named declaration's header starts after them. Decorators stay.

| Project at 8 KiB | Before | After fix 1 | After all |
|---|---|---|---|
| mocha, 50 commits | 0.534 | not run | 0.902 |
| zod, first 20 commits | not run | 0.602 | 0.867 |
| zod, 50 commits | 0.355 | 0.694 | not run |

The mocha and zod figures after all fixes come from a build before a last change that keeps decorators in headers.

## Grade on new projects

- Subjects and pins: `calibration/oracles/lang-library/lp2-138/subjects.json`. vue, trpc and redux-toolkit (MIT) for TypeScript. express, preact and eslint (MIT) and videojs (Apache-2.0) for JavaScript.
- The first six were chosen before any run on them. videojs was added after express had run, because express has only 9 counted commits in its whole history. It was chosen before any run on it and pinned at v8.24.2, since its main branch is now a TypeScript rewrite.
- Commits: the first 50 counted of each project, except express with all 9. Same budgets, baselines and bar as the first round. Two commits at a time.
- Records: `record-typescript.json` and `record-javascript.json` in `lp2-138`.
- Plans over budget: 0. Byte-equal reruns were checked on 62 plans, unequal: 0. Skipped for a time limit: 0.

| Subject | Commits | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|---|
| TypeScript | 150 | 8 KiB | 0.826 | 0.113 | 0.525 |
| TypeScript | 150 | 32 KiB | 0.877 | 0.175 | 0.587 |
| vue | 50 | 8 KiB | 0.921 | 0.134 | 0.478 |
| vue | 50 | 32 KiB | 0.937 | 0.182 | 0.527 |
| trpc | 50 | 8 KiB | 0.782 | 0.109 | 0.555 |
| trpc | 50 | 32 KiB | 0.792 | 0.162 | 0.608 |
| redux-toolkit | 50 | 8 KiB | 0.774 | 0.095 | 0.542 |
| redux-toolkit | 50 | 32 KiB | 0.902 | 0.180 | 0.626 |
| JavaScript | 159 | 8 KiB | 0.823 | 0.120 | 0.586 |
| JavaScript | 159 | 32 KiB | 0.827 | 0.214 | 0.680 |
| JavaScript without express | 150 | 8 KiB | 0.815 | 0.110 | 0.563 |
| JavaScript without express | 150 | 32 KiB | 0.819 | 0.207 | 0.660 |
| express | 9 | 8 KiB | 0.963 | 0.287 | 0.963 |
| express | 9 | 32 KiB | 0.963 | 0.324 | 1.000 |
| preact | 50 | 8 KiB | 0.935 | 0.112 | 0.484 |
| preact | 50 | 32 KiB | 0.935 | 0.178 | 0.550 |
| eslint | 50 | 8 KiB | 0.766 | 0.082 | 0.765 |
| eslint | 50 | 32 KiB | 0.775 | 0.174 | 0.857 |
| videojs | 50 | 8 KiB | 0.744 | 0.136 | 0.439 |
| videojs | 50 | 32 KiB | 0.747 | 0.270 | 0.574 |

On videojs aider first returned an empty map for all 50 commits, with the message that it disabled the map. The figures above are from a second aider run without the `docs/legacy-docs` folder of generated scripts, which makes the baseline stronger. The pack was not run again. Those rows of `record-javascript.json` have no map digest.

At 32 KiB, eslint and express are under aider with the given files credited, by 0.082 and 0.037. The bar is on the language mean.

## Go and Python

10 commits per subject, the first of each, compared with `lp2-58a/record.json` and `lp2-58b/record.json`.

| Language | Commits | Pack at 8 KiB, now and recorded | Pack at 32 KiB, now and recorded |
|---|---|---|---|
| Go | 30 | 0.683 and 0.678 | 0.918 and 0.908 |
| Python | 30 | 0.815 and 0.817 | 0.918 and 0.918 |

Some commits differ from the records. A binary built from the tree without this change gave the same pack counts and pack bytes as the changed one on all 60 commits, so the differences are older than this change.

## Not measured

- The first round's six projects were not all run again with the final code.
- The construct the parser rejects in zod was not found.

## First reading (MISS)

JavaScript misses at 8 KiB and TypeScript misses at both budgets. `pack` refuses both as `unmeasured`. `packGradedLanguages` names `go` and `python`.

### Method

The method, the budgets, the baselines and the bar are those of `lp2-58b-pack-scripts.md`. The bar is met against aider with the given files credited.

- Subjects and pins: `calibration/oracles/lang-library/lp2-58b/subjects.json`. hono, zod and query for TypeScript. fastify, axios and mocha for JavaScript.
- TypeScript and JavaScript are graded apart. A TypeScript commit is judged on its `.ts`, `.tsx`, `.mts` and `.cts` files, a JavaScript commit on its `.js`, `.jsx`, `.mjs` and `.cjs` files.
- JavaScript: the first 50 counted commits of each project, 150 in all.
- TypeScript: the first 50 counted commits of each project, 150 in all. A first run stopped at 48, and the stored run was finished with the same binary.
- The binary was built with `go build -overlay` so that it plans both languages.
- Runs: the command at the top of `record.py`, two commits at a time.
- Records: `record-javascript.json` and `record-typescript.json`.

### JavaScript

150 commits. Plans over budget: 0. Byte-equal reruns were checked on 30 plans, unequal: 0. Calls over their time limit: 0.

| Subject | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|
| all | 8 KiB | 0.678 | 0.111 | 0.717 |
| all | 32 KiB | 0.849 | 0.219 | 0.825 |
| fastify | 8 KiB | 0.787 | 0.056 | 0.647 |
| fastify | 32 KiB | 0.860 | 0.152 | 0.743 |
| axios | 8 KiB | 0.714 | 0.145 | 0.708 |
| axios | 32 KiB | 0.857 | 0.290 | 0.854 |
| mocha | 8 KiB | 0.534 | 0.134 | 0.795 |
| mocha | 32 KiB | 0.831 | 0.217 | 0.878 |

At 8 KiB the pack is 0.039 under the bar. At 32 KiB it is 0.024 over it. It is over 0.50 at both.

### TypeScript

150 commits. Plans over budget: 0. Byte-equal reruns were checked on 30 plans, unequal: 0. One commit of query was passed over because the `pack` call failed.

| Subject | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|
| all | 8 KiB | 0.522 | 0.088 | 0.611 |
| all | 32 KiB | 0.620 | 0.140 | 0.663 |
| hono | 8 KiB | 0.738 | 0.121 | 0.702 |
| hono | 32 KiB | 0.778 | 0.137 | 0.719 |
| zod | 8 KiB | 0.355 | 0.066 | 0.651 |
| zod | 32 KiB | 0.409 | 0.094 | 0.679 |
| query | 8 KiB | 0.475 | 0.077 | 0.482 |
| query | 32 KiB | 0.672 | 0.188 | 0.592 |

At 8 KiB the pack is 0.089 under the bar, at 32 KiB 0.043 under it. zod holds most of the gap: there the pack leaves out declarations of the changed files themselves.

### Time

- One commit of hono took 43 s with the tool startup.
- `pack` is most of the time. One call took 4 s on axios, 5 s on hono, 8 s on zod and 21 s on query.
- One call on zod and one on query, outside the grade, said that the tree read was incomplete.

### To go on

One more round is allowed. These 150 commits are development data for it, and its grade is taken on projects this reading did not use.
