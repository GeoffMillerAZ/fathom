# LP2-54a: Go environment reads against go/types

LP2-54a verdict: PASS

## Bar

Set by the plan row. Against `go/types` over at least three pinned subjects with at least 100 native sites, 20 of them not literal: precision 1.000, recall 0.95, zero other sites classed literal.

## Method

`calibration/oracles/lang-library/lp2-54a/oracle.go` loads every package and test package of one subject with `go/packages`. Each use of `os.Getenv`, `os.LookupEnv` or `os.Environ` is a native site. A site matches when the file, row and byte span are equal. A literal site must also have the native literal key. Subjects are pinned in `subjects.json` beside the program. They were fetched into a temporary folder. Toolchain go1.27.4 on darwin/arm64 with `CGO_ENABLED=0`.

```sh
CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54a/oracle.go SUBJECT_DIR
```

## Result

| Subject | Native | Not literal | Engine | Matched | False literal |
|---|---:|---:|---:|---:|---:|
| cli/cli | 98 | 12 | 98 | 98 | 0 |
| helm/helm | 43 | 18 | 43 | 43 | 0 |
| rclone/rclone | 42 | 16 | 42 | 42 | 0 |
| total | 183 | 46 | 183 | 183 | 0 |

Precision 1.000. Recall 1.000. No type errors.

## Not judged

- The engine reports 113 more sites in files that the type checker did not load on this build: 87 in cli, 12 in helm and 14 in rclone. They have no native verdict.
- The engine did not read one rclone file over the per-file byte limit and five helm paths that are not regular files.
- The subjects have no withheld or unresolved site. The unit tests cover those classes, aliases, dot imports and shadowed names. The subject totals do not show which of those forms occur.
- Recall is over the three table callees. Environment reads through other functions are not looked for.
