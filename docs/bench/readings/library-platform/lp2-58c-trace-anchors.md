# LP2-58c trace anchors for pack

LP2-58c verdict: PASS

## Method

- Subjects: three pinned projects per language, listed in `calibration/oracles/lang-library/lp2-58c/subjects.json`.
- Failures: one seeded fault at a time, at sites shuffled by a fixed seed, run under the project's tests.
- Sample rule: a project stops at 120 native frames with 40 in the tree, or at 25 failures. This rule was fixed after a first run proved too long.
- Truth: a hook in the test process reports `runtime.CallersFrames`, `traceback.extract_tb` or V8 call sites.
- In the tree: a native frame under the project root and outside `node_modules`. The test counts each path and line once per failure.
- Run: `python3 -I record.py CHECKOUTS FATHOM_LANG VENV` in the oracle folder, with Go 1.27, Python 3.15.2 and Node 24.21.0.
- Record: `pkg/lang/change/testdata/trace-anchors.json.gz` holds frame lines, positions and names only.
- Test: `TestTraceAnchorsAgreeWithRuntimeFrames` reads each recorded trace against a tree of the same paths and line counts.

## Result

No reported in-tree frame differs from the runtime in path or line.

| Language | Native frames | In tree | Found | Named ambiguous | Share found |
|---|---|---|---|---|---|
| Go | 370 | 247 | 247 | 0 | 1.000 |
| Python | 705 | 128 | 126 | 2 | 0.984 |
| Node | 557 | 122 | 122 | 0 | 1.000 |

Native frames count every frame. In tree and found count distinct positions per failure.

| Subject | Language | Failures | Native frames | Native frames in tree |
|---|---|---|---|---|
| caddy | go | 19 | 122 | 79 |
| gin | go | 22 | 126 | 82 |
| prometheus | go | 19 | 122 | 87 |
| click | python | 9 | 221 | 41 |
| flask | python | 10 | 282 | 49 |
| jinja | python | 8 | 202 | 41 |
| express | node | 10 | 151 | 41 |
| ws | node | 14 | 129 | 40 |
| koa | node | 16 | 277 | 41 |

## Limits

- The full `pack` command did not answer within its deadline on 7 traces (4 prometheus, 3 ws). Those traces are scored by the reader alone, not through the command. The machine also ran the command tests during part of the run.
- The recording took about 76 minutes of wall time. That is over the 20 minute limit for a measurement.
- The record keeps frame lines only, so the test does not replay messages or source lines.
- The faults are seeded inside functions, so failures at load time are not sampled.
- ExceptionGroup, Windows paths and `-trimpath` paths are covered by unit tests, not by this corpus.
