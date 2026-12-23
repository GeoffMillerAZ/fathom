# LP2-54c: TypeScript and JavaScript environment reads against the compiler's checker

LP2-54c verdict: PASS

## Bar

Set by the plan row. Against the TypeScript compiler's checker, over at least three pinned subjects with at least 100 native sites, 20 of them not literal: precision 1.000, recall 0.95, zero other sites classed literal. The counts are read as totals over the subjects.

## Method

`calibration/oracles/lang-library/lp2-54c/oracle.js` puts every script file of a subject into one program with `allowJs` and `@types/node`. An environment is what the checker resolves to the `env` property of Node's `Process` interface. The script reads the form, the span and the argument from the compiler's tree. `grade.py` in the same folder matches a site when the path, row and byte span are equal. Subjects are pinned in `subjects.json`. They were fetched into a temporary folder with no dependencies installed. TypeScript 5.9.3, `@types/node` 24.19.5 and node 26.12.0 on darwin/arm64. No subject was sampled.

```sh
NODE_PATH=TOOLS/node_modules node calibration/oracles/lang-library/lp2-54c/oracle.js SUBJECT_DIR > NATIVE.json
fathom-lang callkeys -table env -root SUBJECT_DIR > ENGINE.json
python3 -I calibration/oracles/lang-library/lp2-54c/grade.py ENGINE.json NATIVE.json
```

## Result

| Subject | Native | Not literal | Engine | Matched | False literal |
|---|---:|---:|---:|---:|---:|
| vitejs/vite | 90 | 6 | 90 | 90 | 0 |
| vitest-dev/vitest | 239 | 22 | 239 | 239 | 0 |
| netlify/cli | 230 | 102 | 230 | 230 | 0 |
| total | 559 | 130 | 559 | 559 | 0 |

Precision 1.000. Recall 1.000. No matched literal has a wrong key.

## Not judged

- The grammar reports a syntax error in some files that the compiler parses. They keep their sites and are also in `skipped`, so the command exits 1 on all three subjects. The totals do not show that no site was lost in another tree.
- Two files are not regular files and were not read.
- The fixtures cover aliases, imports from `node:process`, shadowed names and assignment targets. The subject totals do not show which of those forms occur.
- Reads through other functions or a settings library are not looked for. A name assigned from `process` or `process.env` is not followed. `import.meta.env` is not read.
