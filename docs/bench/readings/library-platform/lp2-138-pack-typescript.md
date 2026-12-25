# LP2-138 the pack for TypeScript and JavaScript

LP2-138 verdict: MISS

JavaScript misses at 8 KiB and TypeScript misses at both budgets. `pack` refuses both as `unmeasured`. `packGradedLanguages` names `go` and `python`.

## Method

The method, the budgets, the baselines and the bar are those of `lp2-58b-pack-scripts.md`. The bar is met against aider with the given files credited.

- Subjects and pins: `calibration/oracles/lang-library/lp2-58b/subjects.json`. hono, zod and query for TypeScript. fastify, axios and mocha for JavaScript.
- TypeScript and JavaScript are graded apart. A TypeScript commit is judged on its `.ts`, `.tsx`, `.mts` and `.cts` files, a JavaScript commit on its `.js`, `.jsx`, `.mjs` and `.cjs` files.
- JavaScript: the first 50 counted commits of each project, 150 in all.
- TypeScript: the first 50 counted commits of each project, 150 in all. A first run stopped at 48, and the stored run was finished with the same binary.
- The binary was built with `go build -overlay` so that it plans both languages.
- Runs: the command at the top of `record.py`, two commits at a time.
- Records: `record-javascript.json` and `record-typescript.json`.

## JavaScript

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

## TypeScript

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

## Time

- One commit of hono took 43 s with the tool startup.
- `pack` is most of the time. One call took 4 s on axios, 5 s on hono, 8 s on zod and 21 s on query.
- One call on zod and one on query, outside the grade, said that the tree read was incomplete.

## To go on

One more round is allowed. These 150 commits are development data for it, and its grade is taken on projects this reading did not use.
