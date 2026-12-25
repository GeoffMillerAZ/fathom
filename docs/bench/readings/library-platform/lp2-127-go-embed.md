# LP2-127: go:embed globs and directories against go list

Measured by `TestGoEmbedPatterns` with Go 1.27.4. The oracle is `EmbedFiles`, `TestEmbedFiles` and `XTestEmbedFiles` of `go list -e -test`.

| Subject | Commit | go list files | Read | Missing | Extra |
|---|---|---|---|---|---|
| miniflux/v2 | 61f750bf457f | 91 | 91 | 0 | 0 |
| pocketbase/pocketbase | 9d281ccaba65 | 95 | 95 | 0 | 0 |
| pressly/goose | e1ba75a64828 | 5 | 5 | 0 | 0 |

The 90 seeded patterns agree. 107 embedded files are the same on both sides. 28 patterns are refused by both.

The projects need `FATHOM_EMBED_CORPUS` set to a folder. The test skips them without it.

Not measured: symbolic links, irregular files and `vendor` folders found inside a directory. The reader stops on them and the go command does not always do so. A build tag view and Windows are not measured.
