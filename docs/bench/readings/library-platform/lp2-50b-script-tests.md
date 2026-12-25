# LP2-50b: TypeScript and JavaScript test conservation in review

Measured 2026-12-24. `readScriptTestConservation` against each project's own Jest or Vitest for the tests listed, and the TypeScript compiler's parser for skips, assertions and bodies.

## Corpus

540 commits of five projects.

| Project | Language | Runner | Pinned at | Sampled | Test files the runner could not load |
|---|---|---|---|---|---|
| honojs/hono | TypeScript | Vitest | `4e045df87f25` | 140 | 115 |
| vuejs/core | TypeScript | Vitest | `cb2be66e9512` | 155 | 188 |
| webpack/webpack-dev-server | JavaScript | Jest | `7ce415a6b11f` | 119 | 433 |
| webpack-contrib/css-loader | JavaScript | Jest | `be04ec290ee5` | 68 | 232 |
| webpack/webpack-cli | JavaScript | Jest | `2e3781a5fa9b` | 58 | 408 |

A load failure is counted once per file and commit. It includes files of a test directory that hold no test, such as fixtures. A file that failed to load on either side is not scored. Old commits run against the pinned install, with the extra packages `pins.json` names.

A commit is sampled by three rules over its diff of the test files, each newest first:

1. A title gains or loses `.skip`, `.todo` or an `x` prefix.
2. A removed line has `it(`, `test(` or `expect(`, up to 70 commits per project (100 for the two TypeScript projects).
3. A changed file loses more `expect(` lines than it gains, up to 30 more.

The second limit for the TypeScript projects and the third rule were added after a first scoring fell short of the counts in lost assertions.

## Agreement

Each commit is read forward and in reverse. Counts are tests. Counted holds the reverse reading to at most the forward one.

| Class | TypeScript counted | JavaScript counted | Counted | Bar | Agree | Extra | Missed | Precision | Recall |
|---|---|---|---|---|---|---|---|---|---|
| removed | 800 | 596 | 1396 | 60 | 1468 | 0 | 59 | 1.000 | 0.961 |
| added skips | 168 | 18 | 186 | 30 | 207 | 0 | 0 | 1.000 | 1.000 |
| lost assertions | 38 | 66 | 104 | 60 | 125 | 0 | 0 | 1.000 | 1.000 |
| moved or renamed | 338 | 233 | 571 | 60 | 571 | 0 | 19 | 1.000 | 0.968 |

Every class holds at least 15 in each language. Every miss has an `unknown` entry on its file.

Most of the TypeScript added skips come from a few vuejs/core commits that turned whole parser suites off and on.

## What the counts leave out

The row's tests are `test` and `it` calls with a literal title. A runner also lists tests that a table, a template title or a shared helper makes. The reading records 2455 changes to such tests as `generated`. They count in no class and in neither precision nor recall. The corpus test still requires an `unknown` entry for each one's file.

The skips, assertions and bodies are the TypeScript parser's reading, not the runner's. Skips are not taken from the runner because a Jest run under a name filter reports every test as pending.

The reader was changed while the corpus was being scored, so this corpus is a development set and not a holdout. The faults found were calls to imported helpers, a callee chosen by a condition, a test declared under an `if`, broken fixtures and the unread entry that stays on both sides. Two faults were in the recorder.

## Reproducing

`calibration/oracles/lang-library/lp2-50b/pins.json` names each clone and its install. Put the clones and `typescript` 5 (under `tool/`) in `DIR`.

```
node calibration/oracles/lang-library/lp2-50b/record.mjs DIR
FATHOM_LP250B_CORPUS=DIR go test ./pkg/lang/view -run TestScriptTestConservationAgreesWithRunners -v -timeout 19m
```

The recorder saves each commit and each runner list, so a second start goes on from there. Scoring took about 10 minutes. A first recording from nothing was not timed and may take longer than 20 minutes. Without the variable the test reads only `pkg/lang/view/testdata/scripttests`, whose lists are written by hand. `truth.tsv` holds each commit's counts and a digest of the oracle's lists. `misses.tsv` names the oracle findings the reader does not list, by path and title digest. The test requires the two together to match the digest, so an extra or a new miss fails it. After a change that moves the misses, `FATHOM_LP250B_UPDATE=1` writes `misses.tsv` again from the recorder's `records.jsonl`.

## Limits

- A test file is one named `*.test.*` or `*.spec.*`, or under `__tests__`, `test`, `tests`, `spec` or `specs`. Another file that writes tests reads `collection-rules`. Jest and Vitest configs are not read.
- A removed test is listed in a group with unread entries only when those entries were all there before. A table held in a variable can gain the removed title with its text unchanged.
- A skip made inside a test body, such as `ctx.skip()`, is not read.
- `.only` skips every other test of its file, as both runners do, not only its siblings.
- A lost assertion inside a helper function is not counted.
- A move is decided by equal body tokens. A test with an empty body reads removed.
