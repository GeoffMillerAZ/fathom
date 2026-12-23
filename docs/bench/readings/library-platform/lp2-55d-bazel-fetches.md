# LP2-55d verdict: PASS

# What a Bazel workspace downloads

`fathom-lang extract` was compared with the syntax tree of the `buildtools`
parser on 13 public projects at pinned commits. It read 6,450 Starlark files.

| Measure | Result | Bar |
|---|---:|---:|
| Native calls | 633 | at least 150 |
| Inside a `.bzl` file | 463 | at least 60 |
| With no integrity | 16 | at least 15 |
| With a computed integrity | 17 | at least 15 |
| Native calls listed | 633 (1.000) | all |
| Integrity classes that agree | 633 (1.000) | all definite ones |
| Read as pinned and not shown pinned | 0 | 0 |
| Reported calls that are not native | 0 | 0 |
| Names that differ | 0 | 0 |

9 native calls read unknown on both sides. Each has `**kwargs` and no written
digest.

## Projects added

The first seven projects had too few calls with no integrity or with a computed
one. Six were added before the grade.

## Generated files

`extract` skips a generated file. This reader still reads a generated Starlark
file, because generated files declare downloads. The first run missed one call
there.

## Own functions

A file that defines its own function under a rule's name calls that function.
Its calls are not listed. The first grade listed 32 such calls in both readers.

## Limits

- The oracle and the reader share the rule list, the test for a wrapper call such
  as `maybe` and the order of the classes. Agreement shows that the two parsers
  see the same calls. It does not show that the list is complete.
- A macro that wraps a rule under its own name is not a native call and is not
  listed.
- A rule renamed in another file is not followed.
- 3 files have a grammar error and say so. `buildtools` shows no call in them
  that is missed.
- `pkg/lang` does not carry these facts. They are added by `fathom-lang`
  `extract` and `facts`.
- The secret filter of `pkg/lang` does not run on the literal name.

## Oracle

`calibration/oracles/lang-library/lp2-55d` holds the program and `subjects.json`
with each project and commit. Check each one out under its subject name in one
folder, then run it from the oracle folder:

    go run . -bin FATHOM_LANG -corpus DIR -v

Two runs gave byte-equal output, SHA-256
`7e90476302a9c9fe560130d4563ec6bc62a55c5fc57384053d3d4fe860b6bd0b`.
