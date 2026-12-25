# LP2-51a: the `occurs` claim against native token lists

Oracles: `go/scanner` for Go and CPython 3.13.17 `tokenize` for Python (`calibration/oracles/lang-library/lp2-51a/native.py`).
Each claim went through the built `fathom-lang cite` binary.

## Subjects

All `.go` files, or all tracked `.py` and `.pyi` files, at these commits.

| Language | Project | Commit | Files |
|---|---|---|---|
| Go | spf13/cobra | 40b5bc1437a564fc795d388b23835e84f54cd1d1 | 36 |
| Go | cli/cli | 45ffa3c668f7105e92089220d42aa64c9acbd11c | 737 |
| Go | gorilla/mux | b4617d0b9670ad14039b2739167fd35a60f557c5 | 16 |
| Python | fastapi/fastapi | 864b569cf8453654fc3bc2c64108c0f644e2918c | 1175 |
| Python | pallets/flask | 22d924701a6ae2e4cd01e9a15bbaf3946094af65 | 83 |
| Python | python-attrs/attrs | c8bb9bfaa2843e7844b5bb13bed4370b51feec4f | 66 |

## Sampling rule

Claims are drawn from the native lists of natively readable files with a PCG seed of (51, 1). Each project gives 250
true claims, 100 where the name is only in a comment or a string on the line, 100 one line off and 50 other false ones
(a missing file, a line past the end or a name from another file). Other files are not sampled.

## Result

| Language | Claims | True | Comment or string | One line off | Other false | Unknown | Wrong |
|---|---|---|---|---|---|---|---|
| Go | 1500 | 750 | 300 | 300 | 150 | 0 | 0 |
| Python | 1500 | 750 | 300 | 300 | 150 | 0 | 0 |

A wrong answer is a definite answer or a ground that differs from the native list. The first run had one wrong
ground: a comment or string word holding a superscript digit was split at the digit. The reader was fixed and the run
repeated on the same claims rule.

## Rerun

```sh
FATHOM_LP251A_GO=cobra:cli:mux FATHOM_LP251A_PY=fastapi:flask:attrs FATHOM_LP251A_PYTHON=python3.13 \
  go test ./pkg/lang/claim -run TestCiteOccurrenceAgreesWithNativeTokens -v -count=1
```

## Not measured

Python lines ended by a lone carriage return read unknown. A sparse checkout is found by
`info/sparse-checkout` of the enclosing git directory. Other partial trees, such as a folder copied in part, read as
whole.
