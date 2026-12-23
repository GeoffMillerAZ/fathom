LP2-60a verdict: PASS

# LP2-60a: which Go packages a change to a Go file can reach

`closure -reverse -go-packages` reads complete on 84 of the 84 Go pairs, 45 of
them with five or more dependents. No answer misses a native dependent.

## Method

The subjects are the Go pairs of `calibration/oracles/lang-library/lx43-review/pool.tsv`.
The native side is the union of `go list -e -deps -test` over six builds, linux,
darwin and windows with cgo on and off, in every module of the tree and over
every folder that holds a Go file. Go 1.27.4 was used.
`calibration/oracles/lang-library/lp2-60a` holds the grader, its commands and
`record.json` with every pair.

## Result

| Subject | Pairs | Complete | Five or more dependents | Native dependents | Reader dependents | Missed |
|---|---:|---:|---:|---:|---:|---:|
| cli | 34 | 34 | 25 | 815 | 820 | 0 |
| cobra | 25 | 25 | 0 | 19 | 19 | 0 |
| prometheus | 25 | 25 | 20 | 377 | 384 | 0 |
| all | 84 | 84 | 45 | 1211 | 1223 | 0 |

| Bar | Wanted | Read | |
|---|---:|---:|---|
| Pairs that read complete | 42 | 84 | met |
| Of those, five or more dependents | 30 | 45 | met |
| Complete answers that miss a native dependent | 0 | 0 | met |
| Extra dependents not explained by a file no build uses | 0 | 0 | met |

The 12 extra dependents are in five pairs. None is reached when the walk keeps
only files that some listed build uses. The `test_only` flag agrees with
`go list` on every pair, under the same limit to files a build uses.

Thirteen complete pairs have no native dependent, so they prove little.

## Controls

- A reader that drops every arc makes the grader report 19 missed dependents on
  the 25 `cobra` pairs.
- `TestReverseGoPackagesAgreeWithGoList` compares a hand-written tree with
  `go list` offline, over the same six builds. It fails when tagged files are
  skipped and when a test arc carries the change on.

## Departure from the row

The row asks for `GOPROXY=off`. With an empty module cache `go list` cannot load
the module graph of `cobra` at all. The grader fetches absent modules into a
scratch cache first, then reads the answer with `GOPROXY=off`. This also lets the
native side see external modules that import back into the tree.

## Limits

- No stop fired on the pool. Replace, workspace, vendor and unread files are
  proven by fixtures only.
- The pool has three Go repositories, and none uses a workspace, a vendor folder
  with Go files or a replace that names a tree folder.
- The answer does not detect an external module that imports back into the tree.
  The usage text states this. The pool has no such case that the reader missed.
- A module path whose first element has no dot always reads incomplete, because
  the standard library may own the name.
- Go files read or embedded as data are outside the claim.
- `library-excellence.md#LX-40e` stays open. The file graph of the default
  `closure -reverse` is unchanged.
