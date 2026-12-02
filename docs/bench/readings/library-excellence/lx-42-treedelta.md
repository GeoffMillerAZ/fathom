LX-42 treedelta count: C1 80.25 percent decided, over the 20 percent floor (T18-R6); the file-level bundle is built.

## Count before build

Taken before any product code, by a throwaway script outside the repository that
materializes each pair from `git ls-tree -r -z` and `git cat-file --batch` (regular files with
their executable bit, symlinks as links, gitlinks as a directory holding a `.git` marker), walks
both roots without following a symlink and applies rules 1 to 9 of the design note with the
`fathom-lang` default budgets (16,384 entries, 4,096 files, 64 MiB, 2 MiB per file). The time
budget was not applied to the count; the walks took 59 seconds over 1,920 roots in all. The
script printed counts only and is not committed.

Pairs: the manifest [`calibration/oracles/git-diff/pairs.tsv`](../../../../calibration/oracles/git-diff/pairs.tsv),
registered before the count with its selection rule: 1,080 pairs, 40 from each of 27 repositories
(this repository's history and the 26 ring 1 repositories pinned in `calibration/corpus.yaml`).

| Count | Value | Floor | Result |
|---|---|---|---|
| C1 decided share of oracle A changed paths | 6,903 of 8,602 (80.25 percent) | 20 percent (T18-R6) | over |
| C2 pair supply | 27 repositories with 40 pairs each; 24 read, 3 refused on every pair | 5 repositories, at most 40 each (proposed) | over |
| C3 move supply (oracle B 1:1 renames, equal identity and exec bit, no unchanged holder, in read pairs) | 1 | 50 (proposed) | under: B3 not measured |
| C4 identical groups with k or m above 1 (read pairs) | 0 | 20 (proposed) | under: B4 not measured |
| C5 later bundles per family | not taken | 20 percent per family | out of this lane (file level only) |

Undecided paths by reason, oversize first:

| Reason | Paths | Share of undecided |
|---|---|---|
| oversize | 0 | 0 percent |
| refused root, `file-limit` (django, webpack and this repository: every root over 4,096 files) | 1,699 | 100 percent |
| nested-repo, name-invalid, vcs-metadata, ancestor residual | 0 | 0 percent |

Read pairs: 960, with 6,903 oracle A paths, over the B1 minimums of 200 pairs and 2,000 paths.
Oracle B found 10 exact renames in all 1,080 pairs; 9 fall in refused pairs.

Reported, no bar, in read pairs: symlink rows 0, gitlink rows 0, mode-only changes 0, identical
groups 0, invalid names 0, oversize files 0. These shapes are proven by fixtures only.
