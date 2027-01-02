# Go unit membership against go list

LX-41 Go unit verdict: PARTIAL

## Question

Which package or test unit does a Go file belong to?

## Method

`TestRollupNativeGoList` copies each subject to a temporary folder, runs `rollup` on it and compares the members of
every Go package and test unit with `go list -e -json ./...`: package members with GoFiles and CgoFiles, test members
with TestGoFiles and XTestGoFiles. It also compares each import path, the files read as package documentation with
IgnoredGoFiles, and each module path. The run uses go1.27.4 on darwin/arm64 with no
module download.

Subjects, as published module versions: spf13/cobra v1.8.1, sirupsen/logrus v1.9.4, go-git/go-git v5.19.1,
stretchr/testify v1.11.1, helm.sh/helm v3.21.4 and golang.org/x/tools v0.51.0.

```sh
FATHOM_LX41_GO=GO FATHOM_LX41_SUBJECTS=DIR:DIR go test -v ./pkg/depgraph/compose -run '^TestRollupNativeGoList$'
```

## Result

All 282 graded directories agreed, and so did the module path of all 6 go.mod files. The row below counts the 341
directories the run looked at, so the 59 that were not graded are in the total.

| Measure | Agree | Total |
|---|---:|---:|
| Directories whose members agree | 282 | 341 |

## Not judged

- 58 directories hold a build line, a target suffix, a cgo import, a package clause conflict or an unread header. Their
  units read incomplete with that code and are not graded.
- 1 directory has no native answer.
- Directories under testdata or vendor, or under a name that starts with `_` or `.`, are no package to the Go tool
  either. They are neither graded nor in the total.
- This reading used no holdout. The [independent public comparison](lx-41-go-public.md) later graded another 454 directories and 14 modules.
