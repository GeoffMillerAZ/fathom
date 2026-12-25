# Python signatures without comment text

This reading covers the Python cases of LP2-91. The oracle is `ast` and `tokenize` of
CPython 3.15.2 over the `.py` files of the three subjects pinned in
`calibration/oracles/deps-python/pins.json`. A signature agrees when it equals
the header's tokens with comments left out, or a prefix of them when the
signature was cut at its length limit.

| Measure | Result |
|---|---:|
| Files read by `ast` | 1,314 of 1,314 |
| Defs and classes with a symbol | 8,144 of 8,144 |
| Symbols that start at their first decorator | 8,144 of 8,144 |
| Def signatures that agree | 6,418 of 6,418 |

A class carries no signature. With the comment step taken out, the signature
comparison fails on these subjects.

## Reproduce

Check out each subject at its pin into one folder, outside this repository.

```sh
FATHOM_LP291_PY_DIR="$SUBJECTS" \
  go test -count=1 -v ./internal/extractor -run '^TestPythonSignaturesHoldNoComment$'
```

The escaped names in `occurrences` are held to TypeScript 6.0.3 when
`FATHOM_TYPESCRIPT` names its package folder.

```sh
FATHOM_TYPESCRIPT="$TS_PACKAGE" \
  go test -count=1 -v ./pkg/lang/view -run '^TestTypeScriptAgreesOnEscapedNameOccurrences$'
```

The object literal methods, decorator ranges and moved JavaScript functions are
held to the same compiler.

```sh
FATHOM_TYPESCRIPT="$TS_PACKAGE" \
  go test -count=1 -v ./internal/extractor ./pkg/lang/view -run 'TypeScriptAgrees'
```
