LP2-208 verdict: PASS

`fathom-lang occurrences -of PATH#NAME` against `go/types` of the standard library.

| Project | Commit | Declarations | References | Extra | Missed | Unknown | Ranges in unchecked files |
|---|---|---|---|---|---|---|---|
| miniflux/v2 | 09473722554f9996a22b9abbcea1ad75f68c2e52 | 2891 | 14095 | 0 | 0 | 51 | 13 |
| spf13/cobra | 7e347144575b042e329f09a3d14110197f6d293a | 513 | 3577 | 0 | 0 | 8 | 6 |
| go-chi/chi | 7a71d40988a63728d8a700c0667325ed29fd3933 | 416 | 2048 | 0 | 0 | 29 | 42 |

Unknown is 88 of 19720 references, 0.0045, under the 0.05 bound. All 88 are `composite-key`.

`CreateFeed` in miniflux/v2: the name search gives 32 code ranges. `-of internal/reader/handler/handler.go#CreateFeed` gives 5, which are the declaration and the 4 calls of `handler.CreateFeed`. Both runs exit 1 there because one `testdata` entry is a symlink, which the summary names.

Method: every package level func, type, var and const of every module, `init` and `_` left out, with no sampling. The host build with test files was type checked against the export data of its imports, with 0 type errors. A second run gave byte equal rows. One run took under 3 minutes in one process.

Not proven: ranges in the unchecked column are in files the host build did not load, so `go/types` says nothing about them. Other build targets were not checked. The `dot-import`, `syntax-error` and `no-module-path` reasons are covered by fixtures only.

```sh
go run ./calibration/oracles/lang-library/lp2-208 -out rows.jsonl miniflux cobra chi
```
