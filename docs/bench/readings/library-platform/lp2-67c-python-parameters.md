LP2-67c MISSED the bar: 487 of 548 native breakages found (0.889), the bar is at least 0.95.

# Python parameter changes

`delta -parameters` against the breakage check of griffe 2.5.0 on every
consecutive pair of the releases in
`calibration/oracles/lang-library/lp2-67c/releases.tsv`: seven packages
(click, fastapi, httpx, pytest, rich, starlette, typer) and 213 pairs.

| Measure | Result | Bar |
|---|---:|---:|
| Native parameter breakages | 548 | at least 300 |
| Removed | 175 | at least 40 |
| Newly required (56 added, 5 changed) | 61 | at least 40 |
| Moved | 93 | at least 40 |
| Reported changes of a griffe kind that griffe reports | 487 of 487 | all |
| Native ones found | 487 of 548 (0.889) | at least 0.95 |
| Missed and read unknown | 59 | the rest |
| Missed across two files or two names | 2 | |

The bar on found breakages is not met. Every miss inside one file pair reads
unknown, by rules the row sets:

| Reason | Breakages |
|---|---:|
| decorator outside the four | 27 |
| overload | 23 |
| dataclass with no written `__init__` | 9 |

Even with the dataclass cases found the share would stay below 0.95. No release
pair was dropped to move it.

The comparison reads files at one path in both releases. The two misses across
files or names are not reported as unknown.

Changes that griffe has no kind for are not graded: added optional parameters,
made optional, annotation changes, removals that `*args` or `**kwargs` accepts
and compatible kind changes. 83 changed functions were not compared by griffe,
which treats them as private or does not reach them. The test log lists them.

The recorded input has SHA-256
`ce73529d3e85170620f9f907a5c42e44e43dafb4b4a8019f0bd24d6c96895c56`.

The command is experimental. The conformance test fails on any wrong answer and
when the share drops under 487 of 548. That is a regression floor, not the bar.

## Reproduce

Install griffe 2.5.0 in a virtual environment. Use an empty temporary folder
outside this repository for the releases.

```sh
python -I calibration/oracles/lang-library/lp2-67c/native.py \
  calibration/oracles/lang-library/lp2-67c/releases.tsv "$CORPUS" > griffe.jsonl
FATHOM_LP267C_INPUT="$PWD/griffe.jsonl" FATHOM_LP267C_CORPUS="$CORPUS" \
  go test -count=1 -v ./pkg/lang/view -run '^TestPythonParameterChangesAgreeWithGriffe$'
```
