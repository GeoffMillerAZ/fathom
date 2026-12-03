LX-42 treedelta file level: B1, B2, B5 and B6 PASS; B3 and B4 not measured (supply under minimum); the row stays open.

Count line, as committed before the build: LX-42 treedelta count: C1 80.25 percent decided, over the 20 percent floor (T18-R6); the file-level bundle is built.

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

Reported, no bar, among the oracle A rows of read pairs: symlink rows 0, gitlink rows 0, mode-only changes 0, identical
groups 0, invalid names 0, oversize files 0. These shapes are proven by fixtures only.

## Bars

Read by the opt-in harness `TestLX42TreeDeltaOracle` (`cmd/fathom-lang/treedelta_oracle_test.go`) over
every pair of the manifest, against git 2.43.0, with `FATHOM_LX42_REPOS` naming full-history bare clones
outside the repository. Each pair is materialized from `git ls-tree` and `git cat-file --batch` with an
Lstat assert per entry, then read in process with the `fathom-lang` default budgets. The harness ran on
commit `d3a44996`; the later rule 9 tightening (`7bb4a900`) changes a move only beside a residual other
than an oversize file, and the read pairs hold none.

| Bar | Minimum | Reading | Result |
|---|---|---|---|
| B1 agreement with oracle A, both directions | 200 pairs, 2,000 paths | 960 read pairs, 6,903 paths: 6,903 matched, 0 residual, 0 disagreements, 0 claims without an oracle row | PASS |
| B2 path coverage against `git ls-tree -r` with `--list-unchanged` | 200 pairs | 1,920 roots, 2,215,277 paths: 0 unexplained, 0 listed twice, 0 listed but absent | PASS |
| B3 moves against oracle B exact renames | 50 renames | supply 1; our moves 1, of which 1 is an oracle B rename (precision 1 of 1, recall 1 of 1) | not measured |
| B4 identical groups with k or m above 1 | 20 groups | 0 | not measured |
| B5 determinism: one worker in manifest order against four workers in seeded shuffled order, fresh materialization | all pairs | 1,080 pairs, 0 output digest mismatches | PASS |
| B6 fixtures | each | all pass (list below) | PASS |
| B7 pin weakening | later bundles | not in this lane; UNMET for constraint, which has no exact class (`pkg/lang/view/inventory.go`, LX-NOTE-43 R8) | UNMET |

Refused pairs: 120 (django and webpack on `inventory-limit`, this repository on `file-limit`); they are not
decided and count toward no bar. The count script named all three `file-limit` because it checks files
while walking; the verb lists the whole inventory first. Residuals named in read pairs: 365 `oversize`, all
on unchanged paths. Read time per pair, both roots: median 69 ms, 95th percentile 325 ms, maximum 572 ms
(recorded, not gated).

B6 fixtures (`cmd/fathom-lang/treedelta_test.go`, each kind asserted with Lstat before the read): mode-only
change, file to symlink, symlink target edit, gitlink with a `.git` marker, rename with edit, rename with
chmod, plain rename, exact copy of an unchanged file, a copy beside a rename (unchanged holder), identical
group 2 by 2, bracket, brace, parenthesis and hash names, control-character name, oversize file, both-sides
path with one side oversize, nested repository, root file budget refusal, symlink root, missing root, CRLF
and export-ignore attributes with bytes unchanged. The 1 by 2, 2 by 1, 2 by 2 and holder group shapes and
a rename beside a nested repository are in `pkg/lang/view/treedelta_test.go`.

No holdout was run; one is owed. B3 and B4 stay open until a pair pool with at least 50 exact renames and
20 identical groups is registered before grading.
