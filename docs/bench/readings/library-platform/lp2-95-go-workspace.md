# LP2-95 Go workspace imports

Oracle: `go list -e -deps -test -json ./...` in each used module, with `GOWORK` set to the file and then `off`, go1.27.4 on darwin/arm64.
The reader ran on each file with the workspace and again with `go.work` hidden.

Sample rule: every `.go` file under the used modules, outside `testdata`, sorted by path, every k-th one so that at most 400 are read.

Rerun: `go run ./calibration/oracles/lang-library/lp2-95 <checkout> <out.json>`

| Project | Commit | Licence | Files read / all | Imports |
|---|---|---|---|---|
| prometheus/prometheus | a9f5f406aa6be5115dd2ef721a17ce57c5b49c45 | Apache-2.0 | 395 / 790 | 3826 |
| googleapis/google-api-go-client | e0f566e061fdf8ff5063e01b4aee31e142d91ab1 | BSD-3-Clause | 274 / 820 | 4286 |
| kubernetes-sigs/kustomize | 5fcaa5b4464acc074e681066098c42adbfb3ef99 | Apache-2.0 | 397 / 793 | 1786 |

Definite and right, with and without `go.work`:

| Project | With | Without | Wrong definite | Regressions | Not checked |
|---|---|---|---|---|---|
| prometheus | 3767 | 3767 | 0 | 0 | 1 |
| google-api-go-client | 4158 | 4158 | 0 | 0 | 0 |
| kustomize | 1431 | 1431 | 0 | 0 | 1 |

Right means the same target and version as `go list`.
A regression is an import that is right without `go.work`, is not definite with it, and has the same Go target both ways.
Not checked means `go list` did not report the import because build constraints exclude the file.

## Limits

- A dependency's own `go.mod` can raise a version above every used module's requirement. The reader does not read it. A later pin in a used `go.sum` or `go.work.sum` keeps the import unknown, but the graph need not leave one. No wrong version showed in this sample.
- A checksum file that is present and cannot be read or parsed keeps every external import unknown.
- The three projects have no workspace `replace`, `godebug` or vendor directory in use. Those stay refused.
