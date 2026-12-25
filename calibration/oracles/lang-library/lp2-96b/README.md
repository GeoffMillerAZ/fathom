# LP2-96b affected for embedded files and builds against go list

`main.go` grades `compose.GoReading.Affected`, the engine of
`fathom-lang affected`, on whole trees. `record.json` holds the counts.

- The native side runs `go list -e -test -deps -json ./...` once in each module,
  with the module's own `go.work`, for the host build. A test package is missed
  when its test binary links the package of the changed file and the answer does
  not list a test file of its folder.
- The sample rule is every package of the tree. The changed file is its first
  non-test Go file by name, or its first test file when it has no other. Each
  package with an embed also gives its first embedded file. These `embed` cases
  are left out of the medians.
- The tree is read once. Each case is one query in process.

`-work` keeps the `go list` output and every finished case, so a second start
goes on from there. Use an empty folder after the code changes. Run it from the
repository root.

    go run ./calibration/oracles/lang-library/lp2-96b -tree NAME=DIR -work DIR -out FILE

The public trees are `etcd-io/etcd` at tag `v3.6.0` and `gohugoio/hugo` at tag
`v0.140.0`, both Apache-2.0, fetched at depth 1 into a scratch folder.
