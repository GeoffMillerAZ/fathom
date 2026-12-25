# LP2-128: the missing link status

`fathom-lang links -max-entries 200000 -max-files 50000 -max-bytes 1GiB -deadline 5m` over four
repositories at pinned commits, each a fresh checkout. Every `missing` answer was checked with
`calibration/oracles/lang-library/lp2-128/check.py` (`git ls-tree`, `git check-ignore`, submodules).

| Repository | Commit | Files read | Links | Missing | False | Wall |
|---|---|---:|---:|---:|---:|---:|
| this repository | 3541f9ae1 | 15508 | 2803 | 122 | 0 | 117 s |
| go-task/task | 8de77aa19d57 | 1061 | 623 | 3 | 0 | 4 s |
| traefik/traefik | b66bd2d9997f | 2541 | 1807 | 0 | 0 | 10 s |
| kubernetes-sigs/kustomize | 5fcaa5b4464a | 1494 | 502 | 38 | 0 | 3 s |

By family: this repository has 97 markdown, 11 Compose, 11 Kustomize and 3 Terraform. go-task has 3
Taskfile. kustomize has 38 markdown.

Read by hand:

- The non-markdown answers of this repository are dangling paths in test fixtures.
- Its markdown answers are dead relative links in documents, fixtures and the vendored kit mirrors,
  which do not copy every target.
- go-task's three are two includes with `optional: false` of a file that is not there and one include
  of a directory that is not there.
- kustomize's answers are dead relative links, many of them reference style. One destination is a URL
  with a stray backtick, which a renderer reads as a relative path.

The first run found one false class. A workflow under a nested `.github` directory in a fixture had
its local paths resolved from the repository root. Those are now `unknown`.

Not measured: references the gate holds back as `unknown` were not audited, so recall is not claimed.
traefik states nothing as missing. Each run exits 1 because some files are skipped as unreadable.

These counts were taken before tree reads began to skip ignored and dependency folders, and were
not measured again. `-include-ignored` walks those folders.
