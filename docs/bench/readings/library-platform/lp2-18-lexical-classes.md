# LP2-18 lexical classes

Reading of `view.ReadLexicalSpans` against native scanners. Agreement means the whole list of spans is equal.

## Proof sample (TestLexicalSpansAgreeWithNativeScanners)

| Dialect | Sample | Oracle | Agreement |
|---|---|---|---|
| Go | every `.go` file of `pkg/lang` and `pkg/lang/view` | `go/scanner`, run in the test | 1.000 |
| Python | `pkg/lang/view/testdata/lexical/a.py` | `tokenize`, Python 3.15, recorded by `record.py` | 1.000 |
| TypeScript | `b.ts` and `c.tsx` in the same folder | TypeScript compiler, recorded by `record.js` | 1.000 |

## Wider sample, run once

Sample: every tracked `.py`, `.ts` and `.tsx` file under a `testdata` folder, without the proof fixtures. 156 files.

| Result | Python | TypeScript |
|---|---|---|
| Spans equal | 76 | 73 |
| Read unknown (`syntax-error`) | 1 | 2 |
| Spans differ | 0 | 0 |

The recorder could not run on 4 files, each a broken fixture. They are not counted in the table.
The unknown files are `pkg/lang/testdata/cohorts/python/template_string.py`, `pkg/lang/deps/testdata/tsjs/forms.ts` and
`internal/extractor/dialects/typescript/testdata/broken.ts`. An oracle that recovers from errors still classed them.

## Limits

- Go uses `go/scanner` for the spans and `go/parser` for syntax errors. The Go agreement checks the span assembly, not an independent lexer.
- `tokenize` leaves one brace of `{{` and `}}` out of an f-string middle token. `record.py` counts that brace as string.
- Character literals are class `string`. A regular expression literal and JSX text are class `code`.
- JavaScript and Markdown read unknown with `unadmitted-dialect`.
