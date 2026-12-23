# LP2-60a reverse Go packages against go list

`main.go` grades `compose.ReverseGoPackages` on the Go pairs of
`../lx43-review/pool.tsv`. The pairs come from `cli`, `cobra` and `prometheus`.
`record.json` holds every pair as counts and folder names.

- Seeds are the added, modified and type-changed Go files of a pair, read
  together on the new tree.
- The native side runs `go list -e -deps -test` in every module, over every
  folder that holds a Go file, for linux, darwin and windows with cgo on and
  off, and takes the union. A package is matched by its folder.
- A test variant counts for the package under test. Seed folders are left out of
  both counts.
- An extra dependent is explained when the same walk over the files that some
  build uses does not reach it.

`-repos` holds one bare repository `NAME.git` per subject, with both commits of
each pair fetched at depth 1. `-scratch` holds the trees and a module cache. The
answer is read with `GOPROXY=off`. A module the cache lacks is fetched once
first. Run it from the repository root.

    go run ./calibration/oracles/lang-library/lp2-60a -repos DIR -scratch DIR -out FILE
