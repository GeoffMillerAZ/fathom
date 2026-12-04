LX-43a count: Go has 361 changed files read complete on both sides in the 484-pair pool, over the floor of 100; the exact core is built.

## Count before build

Taken before any product code by a throwaway counter outside the repository. It
materializes each pair with `git read-tree` and `git checkout-index` into scratch
directories, lists changed paths with `git diff --no-renames --name-status`
(git 2.43.0), reads every changed path on both sides with the `pkg/lang` door,
reads dependency facts of measured dialects with `pkg/lang/deps` (batched per side),
and runs `view.Delta` and `view.Inventory` over the two snapshots. The counter
printed counts only and is not committed.

Pool (ruling D4): [`calibration/oracles/lang-library/lx43-review/pool.tsv`](../../../../calibration/oracles/lang-library/lx43-review/pool.tsv),
registered before the count with its rule in its header: the rows of the LX-42
manifest `calibration/oracles/git-diff/pairs.tsv` outside the three repositories
the LX-42 reading recorded as refused on every pair (django, webpack, this
repository), that change at least one ring 1 file by extension. 484 of 960 rows
qualify, from 24 repositories; nothing is sampled. The file's SHA-256 is
`76ac10a343dc459312617aa8e47a1fbea02072873f95c6b4095a894c410e22f6`.

### C1, per language (door dialect of the changed path)

"Read complete" means the door read both sides with no skip and no incomplete
flag. "Deps complete" is review's own flag: no unknown and a measured reader on
both sides. Changed files are git rows A, D, M and T; the last three columns count
modified rows (both sides present).

| Language | Pairs | Changed files | With a reader | Modified | Read complete both sides | Deps complete both sides |
|---|---:|---:|---:|---:|---:|---:|
| go | 84 | 381 | 381 | 361 | **361** | 0 (reader unmeasured) |
| java | 43 | 948 | 948 | 916 | 916 | 0 (reader unmeasured) |
| cpp | 48 | 489 | 489 | 484 | 484 | 0 |
| c | 63 | 106 | 106 | 104 | 104 | 0 |
| csharp | 44 | 201 | 201 | 170 | 170 | 0 |
| rust | 56 | 150 | 150 | 126 | 126 | 0 |
| typescript | 69 | 181 | 181 | 159 | 159 | 12 |
| javascript | 58 | 2,218 | 2,218 | 123 | 123 | 21 |
| python | 22 | 89 | 89 | 54 | 54 | 0 |
| markdown | 71 | 343 | 343 | 337 | 337 | 0 |
| other dialects (19) | | 196 | 196 | 179 | 179 | 0 |
| no dialect | 89 | 261 | 0 | 238 | 0 | 0 |

Gate (issue ruling): build when one language has at least 100 changed files read
complete on both sides, so the B3 minimum can be met. Go has 361; B3 also needs a
pinned native span oracle, which only Go has (the LX-5 native node replay). Java,
C, C++, C# and Rust clear the file count but have no fingerprint or oracle, so
their symbols read unknown (`dialect-unmeasured`).

### C5, changed inventory entries per family

| Family | Changed entries | Entries seen in changed files |
|---|---:|---:|
| github-actions-use | 30 | 1,168 |
| image | 3 | 69 |
| terraform-module, terraform-provider, helm-chart | 0 | 0 |
| resources (any tool) | 0 changed, 0 files with resources | |

Families with zero changes ship their order table tested by fixtures only.

### C6, changed symbols with a fingerprint

Go only, over modified files read complete on both sides: 107 added, 30 removed,
619 token-changed; 4,497 before and 4,527 after symbol occurrences sit in residuals
(no fingerprint, or F46 context). Every other dialect carries no fingerprint, so
all its symbols are residual.
