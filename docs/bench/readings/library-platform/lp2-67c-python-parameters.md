LP2-67c MISSED the bar again: 542 of 608 unforced native breakages found (0.891), the bar is at least 0.95.
Two reported changes are not in griffe.

# Python parameter changes

`delta -parameters` against the breakage check of griffe 2.5.0. The first
reading MISSED: 487 of 548 native breakages found (0.889). Its subjects were
replaced.

The second reading uses nine packages: anyio, attrs, celery, flask, jinja2,
marshmallow, pydantic, redis and textual. The rule was fixed before the grade.
It takes the last 40 final releases of each package that have a `py3-none-any`
wheel, or all of them when there are fewer, and pairs each with the next in
version order. That is 332 pairs, pinned with their SHA-256 in
`calibration/oracles/lang-library/lp2-67c/releases.tsv`. No package and no pair
was dropped.

| Measure | Result | Bar |
|---|---:|---:|
| Native parameter breakages | 1108 | at least 300 |
| Removed | 130 | at least 40 |
| Newly required (97 added, 7 changed) | 104 | at least 40 |
| Moved | 628 | at least 40 |
| Forced to unknown by the overload and decorator rules | 500 of 1108 | counted |
| Native ones found, of the unforced | 542 of 608 (0.891) | at least 0.95 |
| Reported changes of a griffe kind that griffe reports | 542 of 544 | all |

The forced share is 496 by the decorator rule and 4 by the overload rule.

The 66 unforced misses:

| Reason | Breakages |
|---|---:|
| dataclass with no written `__init__` | 31 |
| across two files or two names | 20 |
| rebound | 11 |
| decorator changed between the releases | 4 |

Finding every dataclass case would give 573 of 608 (0.942), still below the bar.
The comparison reads files at one path in both releases. The misses across
files or names are not reported as unknown. All other misses read unknown.

## The two reports griffe does not make

Both are a `*args` parameter that became a named parameter of the same name, in
anyio 3.7.1 to 4.0.0 and in flask 1.1.4 to 2.0.0. The command reports a changed
kind that is not compatible, because a call with two or more such arguments now
fails. griffe 2.5.0 treats this change as compatible. The command was not
changed to agree.

## Changes after the first grade of these pins

The first grade of the new pins had five reports that griffe does not make.
Three were wrong: a `u` string prefix and a trailing comma in a tuple read as a
changed default. Both are fixed and the same pins were graded again. The found
count did not change.

Changes that griffe has no kind for are not graded: added optional parameters,
made optional, annotation changes, removals that `*args` or `**kwargs` accepts
and compatible kind changes. 174 changed functions were not compared by griffe,
which treats them as private or does not reach them. The test log lists them.

The recorded input has SHA-256
`91c4f5d4b742c817488539090a53c26cdf77bf9fc32b9086766a2a1aca628f9d`.

The command is experimental. The conformance test fails on this input, as the
bar is not met.

## Reproduce

Install griffe 2.5.0 in a virtual environment. Use an empty temporary folder
outside this repository for the releases.

```sh
python -I calibration/oracles/lang-library/lp2-67c/native.py \
  calibration/oracles/lang-library/lp2-67c/releases.tsv "$CORPUS" > griffe.jsonl
FATHOM_LP267C_INPUT="$PWD/griffe.jsonl" FATHOM_LP267C_CORPUS="$CORPUS" \
  go test -count=1 -v ./pkg/lang/view -run '^TestPythonParameterChangesAgreeWithGriffe$'
```
