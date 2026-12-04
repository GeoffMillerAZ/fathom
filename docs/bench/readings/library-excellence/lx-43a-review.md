LX-43a verdict: MISS (B7 not reached: Go symbol_set has 7 yes values against a minimum of 30, dependency_edges has 0; B1, B2, B3, B8 and B9 PASS with zero mismatches)
Unknown share: 5,186 of 5,567 changed files (93.2%) read unknown in E4; only 381 Go files are compared against an oracle.
B8 holds by construction for those 5,186 files: each is listed in `unknown_files` with a reason and emits no symbol entry, so none can carry an uncounted change.

The exact core of `fathom-lang review` is built: sections E0, E1, E2, E4, E7, E8,
E9 and E10 of the LX-43 design note. Round 2 (an independent review of pull
request 428) re-read the pool after the fixes listed under "Round 2" below. E3 (syntax) is left out until the check verb
is on main, and E5 and E6 belong to LX-43b. The row LX-43 stays open. No holdout
was run; one is owed.

Count line, as committed before the build: LX-43a count: Go has 361 changed files read complete on both sides in the 484-pair pool, over the floor of 100; the exact core is built.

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

## What was built

`fathom-lang review [-old-label L] [-new-label L] OLD NEW` prints one JSON
document, `schema_version` 1, schema `fathom-lang schema review`. It is composed
in `pkg/lang/view` (`view.Review`) from the views on main, with thin verb wiring
in `cmd/fathom-lang/review.go`:

| Section | Source view | Coverage |
|---|---|---|
| E0 header | `treedelta` roots, door skips, source reads | every skipped or residual path with side and reason, `read-deadline`, `oversize` and the supervised read limits included; every failed dependency batch and resource read under `failures` with source and reason; trust list empty |
| E1 files | `treedelta` | added, removed, changed (mode-only and symlink changes included), moved, ambiguous groups, residuals |
| E2 changed files | door read per side, `fileclass` (LX-44, `internal/repofacts`) per side | dialect, `complete` and `file_class` per side; a symlink side is skipped `not-regular`. The fileclass fact passes through unchanged (undecided, and unknown with its reason); a side whose tree listing left a subtree unread reads unknown |
| E4 symbols | `delta` (LX-5a, LX-54 fingerprints) | Go only. Every other dialect reads `dialect-unmeasured` in `unknown_files`. Residuals are summed by reason at document scope. Equal fingerprints carry no entry (tokens-equal), never "unchanged" |
| E7 inputs | `inventory` per side | identity kind, path, entity, fact, occurrence; `weakened` from the checked-in order (image digest over tag over untagged, action commit over tag over branch); unknown or unranked (constraint) reads unknown. Rows only when every present side read complete; otherwise the path is in `inputs_unknown` with the side and reason |
| E8 resources | static resource read per side | attribute classes before and after, no values, no rank (D5). Rows only when every present side read complete and its resource read neither failed nor was incomplete; otherwise the path is in `resources_unknown` |
| E9 properties | the sections above | yes, no or unknown each; `new_syntax_error` reads unknown until E3 exists |

Moves are read on both paths. A move whose paths route to different dialects,
or whose sides carry symbols, inputs or resources, or that was not read complete,
counts as a change under its path identity (old path removed, new path added) for
E4, E7 and E8. Any other move leaves `symbol_set` and `external_inputs` unknown.

Files are read in a supervised child (`review -supervised-child`), as `links` and
`inventory` read theirs: the same `-max-memory` default, the same 30 s tree
deadline and the same tree file and byte limits. A file past a limit is skipped
with the limit's name, the limit is listed in `limits_hit`, and the verb exits 1.
A dependency batch that passes the tree deadline is listed under `failures` and its
limit in `limits_hit` too (round 3). An interrupted run skips its remaining reads as
`canceled`, sets `header.canceled` and exits 1, as `links` does (round 3).

Review's `complete` counts measured dependency readers only; dependency facts are
read only for measured dialects, in one batch per side. `dependency_edges` reads
yes only for identical trees in this bundle: an unchanged file's edges can change
when another file changes, and no reverse view is in this lane, so a non-empty
change never reads yes on edges.

Dockerfile image entities name their reference, so a re-pin reads as one input
removed and one added (external_inputs no), not as a weakened pin. A GitHub
Actions ref other than a commit has pin class unknown in the inventory view, so a
commit moved to a named ref reads weakened unknown.

## Bars

Fixed before the reading (issue 425 rulings). Read by the opt-in harness
`TestLX43ReviewPool` (`cmd/fathom-lang/review_oracle_test.go`) over every pool
pair, with `FATHOM_LX43_REPOS` naming bare clones outside the repository; each
pair is materialized from `git ls-tree` and `git cat-file` as the LX-42 harness
does, against git 2.43.0.

| Bar | Minimum | Reading | Result |
|---|---|---|---|
| B1 changed paths equal `git diff --name-status --no-renames` | all pool pairs | 484 pairs, 5,567 paths, 0 mismatches, 0 refused pairs | PASS |
| B2 constructed moves and ambiguous groups | 20 and 20 | 20 moves read moved, 20 groups (2:2, 1:2, 2:1, unchanged holder) read not moved; 0 false moves (`TestReviewB2ConstructedMoves`) | PASS |
| B3 E4 against the LX-5 native span oracle, files read complete on both sides | 100 files, 10 per ring 1 dialect with a pinned oracle (Go only) | 381 Go file revisions: 174 added, 77 removed, 619 changed entries, 8,368 tokens-equal pairs; 0 missing, 0 invalid, 0 residual or population mismatches | PASS |
| B7 zero false yes in E9 | 30 yes per pinned property per language, and 50 fixtures | false yes 0. symbol_set: 7 Go yes, all on pairs the native grader confirms. dependency_edges: 0 yes. signature_text and external_inputs: 50 hand-labelled fixtures (`TestReviewB7LabelledFixtures`), 0 false yes, 0 wrong definite answers, 2 withheld as unknown | MISS: not reached for symbol_set (7 of 30) and dependency_edges (0 of 30) |
| B8 every native change not emitted is counted | all pool pairs | 5,567 changed files: 381 compared, 5,186 counted unknown with a reason (by construction, see line 3), 0 uncounted; native missing entries 0 | PASS |
| B9 each section equals its source view | all pool pairs and fixtures | 484 pairs: E1 equals `treedelta`; for every changed path, E2 dialect and completeness equal a fresh door read of each side, E4 equals `delta`, E7 equals the diff of a fresh `view.Inventory` read of each side and E8 the diff of a fresh `iac.ReadFile` of each side; 0 mismatches. `TestReviewB9CatchesWrongSections` shows a wrong E2, E7 or E8 row fails the check. Moved paths are not in B9's domain (the pool has no move) | PASS |

E9 over the pool:

| Property | yes | no | unknown |
|---|---:|---:|---:|
| symbol_set | 7 | 42 | 435 |
| signature_text | 9 | 18 | 457 |
| dependency_edges | 0 | 7 | 477 |
| new_syntax_error | 0 | 0 | 484 |
| external_inputs | 339 | 6 | 139 |

Round 2 re-read, against the same pool and the same bare clones fetched again
outside the repository: `inputs` 33 rows, `inputs_unknown` 499 and
`resources_unknown` 499 paths, `failures` none, resources 0. File classes over
present sides of changed paths: undecided 8,250, test 89, generated 2, unknown 483.
The pool holds no move. One more pair reads `dependency_edges` no than in round 1
(main moved between the reads); a `no` is not graded by any bar of this lane.
The B3 input and reading are byte-identical to round 1.

Unknown file reasons in E4: `dialect-unmeasured` 4,925, `unclassified` 234,
`generated` 24, `binary` 3. Symbol residuals (both sides): `no-fingerprint` 8,791,
`const-group-context` 176, `file-context` 139, `attached-directive` 16. Limits hit:
`oversize` on 61 pairs, all on unchanged paths or disclosed in E0.

Determinism: `TestReviewDeterministic` reads the same pair twice from two
different root paths and requires byte-identical output.

Stream digests: the B3 input (Go revisions) SHA-256
`075899d1f6227d6f59f54efd8cd2051b810191b478eee0d8b79a052f7804d14f`, the B3 reading
`a5ed66ded9585c6c417781ff83e1bc28c2dd919ff73282de53d41448540b2589`.

## Replay

```sh
# bare clones of the pool repositories, outside the repository, in $REPOS
cd cmd/fathom-lang
FATHOM_LX43_REPOS="$REPOS" FATHOM_LX43_OUT="$SCRATCH/grade.json" \
  FATHOM_LX43_REVISIONS="$SCRATCH/revisions.jsonl" go test -run '^TestLX43ReviewPool$' -timeout 3h .
go build -o "$SCRATCH/lx5-delta" ../../calibration/oracles/lang-library/lx5-delta
"$SCRATCH/lx5-delta" < "$SCRATCH/revisions.jsonl" > "$SCRATCH/b3.jsonl"
```

## Owed

- A holdout, not run here.
- B7 minimums: 30 yes values per pinned property per language need a pool with
  more Go pairs whose changed files are all fingerprinted without residual, and a
  reverse view (LX-43b) before `dependency_edges` can say yes on a non-empty change.
- E3 when the check verb is on main.
- A grade of `dependency_edges` no values against the native oracles.
- Moved paths in B9 on a pool that holds moves.

## Round 2

Fixes after an independent review of pull request 428, each with a failing test
first: moves read on both paths (`TestReviewMovesAreRead`,
`TestReviewMovedFilesAreRead`); a skipped, unreadable or incomplete side is
unknown, never absent (`TestReviewUnreadSideIsNotAbsent`,
`TestReviewBinaryOldSideIsNotAbsent`); failed dependency and resource reads in E0
(`TestReviewDepsFailureInHeader`, `TestReviewResourceFailureInHeader`); the file
class per side (`TestReviewFileClassPerSide`); B9 over E2, E7 and E8
(`TestReviewB9CatchesWrongSections`); supervised reads with limits
(`TestReviewSupervisedLimits`); and the review view's needs in the capability
matrix (`TestCapabilitiesReviewNeedsWhatItComposes`): go, dockerfile and
github-actions read unmeasured, no dialect reads proven or partial.
