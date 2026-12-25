# LP2-138 the pack for TypeScript and JavaScript

Verdict: JavaScript FAIL at 8 KiB. TypeScript NOT GRADED, and its sample is under the bar at 8 KiB. `pack` refuses both as `unmeasured`. `packGradedLanguages` names `go` and `python`.

## Method

The method, the budgets, the baselines and the bar are those of `lp2-58b-pack-scripts.md`. The bar is met against aider with the given files credited.

- Subjects and pins: `calibration/oracles/lang-library/lp2-58b/subjects.json`. hono, zod and query for TypeScript. fastify, axios and mocha for JavaScript.
- TypeScript and JavaScript are graded apart. A TypeScript commit is judged on its `.ts`, `.tsx`, `.mts` and `.cts` files, a JavaScript commit on its `.js`, `.jsx`, `.mjs` and `.cjs` files.
- JavaScript: the first 50 counted commits of each project, 150 in all.
- TypeScript: a sample, the first 16 counted commits of each project, 48 in all. 150 do not fit the 20 minute limit on the busy machine used.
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

48 commits. This is not a grade. Plans over budget: 0. Byte-equal reruns were checked on 12 plans, unequal: 0. Calls over their time limit: 0.

| Subject | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|
| all | 8 KiB | 0.518 | 0.057 | 0.608 |
| all | 32 KiB | 0.642 | 0.087 | 0.638 |
| hono | 8 KiB | 0.703 | 0.107 | 0.701 |
| hono | 32 KiB | 0.794 | 0.138 | 0.732 |
| zod | 8 KiB | 0.314 | 0.022 | 0.655 |
| zod | 32 KiB | 0.423 | 0.043 | 0.676 |
| query | 8 KiB | 0.536 | 0.042 | 0.467 |
| query | 32 KiB | 0.709 | 0.080 | 0.506 |

At 8 KiB the sample is 0.090 under the bar. At 32 KiB it is 0.004 over it.

## Time

- One commit of hono took 43 s with the tool startup.
- `pack` is most of the time. One call took 4 s on axios, 5 s on hono, 8 s on zod and 21 s on query.
- One call on zod and one on query, outside the grade, said that the tree read was incomplete.

## To go on

- The compiler's answer and the finished rows are stored per commit in the `--out` folder. A run with `--limit 50` goes on from the sample.
- A faster tree read in `pack` is what makes 150 TypeScript commits fit.
