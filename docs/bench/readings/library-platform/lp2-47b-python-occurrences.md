LP2-47b verdict: PASS

# Authored Python identifier ranges

The oracle is CPython 3.13.17 `tokenize` over the tracked `.py` files of the
three subjects pinned in `calibration/oracles/deps-python/pins.json`. A file is
native-readable when both `compile` and `tokenize` accept it. An occurrence is
a `NAME` token that is not in `keyword.kwlist`.

| Measure | Result | Bar |
|---|---:|---:|
| Native-readable files | 1,314 | at least 1,000 |
| Files read | 1,314 (1.000) | at least 0.95 |
| Files read with exactly the native ranges | 1,314 of 1,314 | all |
| Name ranges | 135,893 | |
| Names inside f-strings | 1,277 | at least 200 |

The comparison covers every name range of a file at once, so it covers every
distinct name in it. The staged input has SHA-256
`6c849414a12cb71f9c69db4a1090bff729f7a187e97841d2eb2674fd9d8a4a6b`.

The names come from a lexer in `internal/extractor`. The syntax check is that
lexer and the pinned tree-sitter grammar with added rules. It is not CPython's
parser, so the syntax-error skip is not complete. Forms known to be read and
refused by CPython include positional arguments after keyword arguments,
`del f()`, repeated parameter names, `try` with no handler, and `return`,
`break` or `await` outside their blocks. No refused file is in the pinned
subjects. Comment and string match counts have no native grade.

The capability table still reports Python occurrences as unmeasured. Its input
file was outside this change.

## Reproduce

Check out each subject at its pin into its own folder, outside this repository.

```sh
python3.13 -I calibration/oracles/lang-library/lp2-47b/native.py fastapi flask attrs > python.jsonl
FATHOM_LP247B_PY_INPUT="$PWD/python.jsonl" \
  go test -race -count=1 -v ./pkg/lang/view -run '^TestPythonOccurrencesAgreeWithTokenize$'
```
