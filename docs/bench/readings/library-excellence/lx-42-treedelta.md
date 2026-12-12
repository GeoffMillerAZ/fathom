LX-42 treedelta file level. F206 primary B1–B5 PASS on 712 pairs. B4 is unmeasured without the five registered coverage repositories (17 of 20 groups). B6 fixtures passed. LX-42 stays open.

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

B3 and B4 reflect the [F206 product reading](#f206-product-reading). Other figures in this table
come from the original 1,080-pair reading.

The original pool was read by the opt-in harness `TestLX42TreeDeltaOracle` (`cmd/fathom-lang/treedelta_oracle_test.go`) over
every pair of the manifest, against git 2.43.0, with `FATHOM_LX42_REPOS` naming full-history bare clones
outside the repository. Each pair is materialized from `git ls-tree` and `git cat-file --batch` with an
Lstat assert per entry, then read in process with the `fathom-lang` default budgets. The harness ran on
commit `d3a44996`; the later rule 9 tightening (`7bb4a900`) changes a move only beside a residual other
than an oversize file, and the read pairs hold none.

| Bar | Minimum | Reading | Result |
|---|---|---|---|
| B1 agreement with oracle A, both directions | 200 pairs, 2,000 paths | 960 read pairs, 6,903 paths: 6,903 matched, 0 residual, 0 disagreements, 0 claims without an oracle row | PASS |
| B2 path coverage against `git ls-tree -r` with `--list-unchanged` | 200 pairs | 1,920 roots, 2,215,277 paths: 0 unexplained, 0 listed twice, 0 listed but absent | PASS |
| B3 moves against oracle B exact renames | 50 renames | F206 capped renames 224 primary and 178 without the five, zero disagreements | PASS in both pools |
| B4 identical groups with k or m above 1 | 20 groups | F206 capped groups 22 primary and 17 without the five, zero disagreements | PASS primary, not measured without the five |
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

The original pool measured neither B3 nor B4. Its one graded rename matched in both directions,
and it supplied zero graded groups. That reading included no holdout.

## Addendum. F202 Git supply and the F205 comparison pool

The Git count and the pool fixed supply before F206 graded B3 and B4.
The archived delivery hashes below identify the count
as run. The [retained count instruments](../../../../calibration/oracles/git-diff/f205/README.md)
make the optional local Git object store configurable.

### F202 Git-only population and supply

**4,126 C3 renames against 50 and 71 C4 groups against 20** across 39,478 count-budget-proxy pairs. Both supply floors met. The architect fixes pair and repository caps before grading. Walked 44,594 pairs across 27 repository pins. Supply only.

### Population and identity

Source manifest is `calibration/oracles/git-diff/pairs.tsv` as read from public `86c999e871ab522e07cb46f8b8d54ce35071251e`. For each pin, peel an annotated tag to its commit and take nonempty one-parent pairs on the first-parent chain newest first. Stop at 2,000, or the history root. All 27 first-40 lists equal the manifest pair for pair. Each accepted pair has a nonempty raw Git delta.

C3 uses oracle B exact renames (`git diff -M100% --name-status -z OLD NEW`). The identity has one added and one removed path, matching blob ID and Git mode, and no unchanged holder at the same path in both roots. C4 groups modes and blob IDs among added and removed paths with at least one member on each side and more than one on either side. Invalid path names and VCS metadata are outside ordinary candidates. Regular blobs above 2 MiB have unknown product identity and do not contribute to either floor.

The count-budget proxy passes when each root is within 16,384 visited entries and 4,096 file or symlink entries. The Git tree walk applies the file-level inventory rules for excluded names and gitlinks. The proxy ignores aggregate bytes and time, so it is an upper bound on budget-admitted supply. No product verb, dependency truth or grading ran.

### All Git pairs

| Repository | Pairs | Pairs with C3 | C3 renames | C3 max per pair | Pairs with C4 | C4 groups | C4 max per pair |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fathom | 1,766 | 2 | 7 | 6 | 0 | 0 | 0 |
| fastapi | 2,000 | 3 | 3 | 1 | 0 | 0 | 0 |
| flask | 1,251 | 4 | 21 | 17 | 1 | 5 | 5 |
| django | 2,000 | 3 | 3 | 1 | 1 | 1 | 1 |
| express | 2,000 | 8 | 12 | 5 | 0 | 0 | 0 |
| axios | 1,178 | 9 | 10 | 2 | 0 | 0 | 0 |
| webpack | 2,000 | 37 | 235 | 47 | 16 | 35 | 6 |
| lodash | 2,000 | 6 | 13 | 7 | 0 | 0 | 0 |
| nest | 1,608 | 11 | 133 | 67 | 4 | 22 | 17 |
| zod | 1,802 | 10 | 947 | 240 | 0 | 0 | 0 |
| typeorm | 2,000 | 14 | 938 | 900 | 2 | 2 | 1 |
| cobra | 805 | 4 | 9 | 6 | 0 | 0 | 0 |
| cli | 661 | 2 | 3 | 2 | 0 | 0 | 0 |
| prometheus | 2,000 | 11 | 45 | 23 | 1 | 2 | 2 |
| guava | 2,000 | 4 | 16 | 13 | 1 | 1 | 1 |
| retrofit | 343 | 2 | 6 | 5 | 0 | 0 | 0 |
| curl | 2,000 | 1 | 16 | 16 | 0 | 0 | 0 |
| libuv | 2,000 | 3 | 15 | 13 | 0 | 0 | 0 |
| sqlite | 2,000 | 5 | 8 | 3 | 0 | 0 | 0 |
| json | 1,661 | 23 | 962 | 793 | 3 | 31 | 20 |
| fmt | 2,000 | 5 | 7 | 2 | 0 | 0 | 0 |
| newtonsoft.json | 1,430 | 12 | 192 | 101 | 1 | 1 | 1 |
| polly | 1,997 | 17 | 609 | 290 | 1 | 1 | 1 |
| serilog | 678 | 8 | 16 | 6 | 0 | 0 | 0 |
| ripgrep | 1,910 | 4 | 99 | 92 | 1 | 3 | 3 |
| tokio | 2,000 | 11 | 32 | 14 | 1 | 2 | 2 |
| clap | 1,504 | 2 | 8 | 5 | 1 | 1 | 1 |
| **Pooled** | 44,594 | 221 | 4,365 | 900 | 34 | 107 | 20 |

### Pairs passing the count-budget proxy

| Repository | Pairs | Pairs with C3 | C3 renames | C3 max per pair | Pairs with C4 | C4 groups | C4 max per pair |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fathom | 650 | 1 | 6 | 6 | 0 | 0 | 0 |
| fastapi | 2,000 | 3 | 3 | 1 | 0 | 0 | 0 |
| flask | 1,251 | 4 | 21 | 17 | 1 | 5 | 5 |
| django | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| express | 2,000 | 8 | 12 | 5 | 0 | 0 | 0 |
| axios | 1,178 | 9 | 10 | 2 | 0 | 0 | 0 |
| webpack | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| lodash | 2,000 | 6 | 13 | 7 | 0 | 0 | 0 |
| nest | 1,608 | 11 | 133 | 67 | 4 | 22 | 17 |
| zod | 1,802 | 10 | 947 | 240 | 0 | 0 | 0 |
| typeorm | 2,000 | 14 | 938 | 900 | 2 | 2 | 1 |
| cobra | 805 | 4 | 9 | 6 | 0 | 0 | 0 |
| cli | 661 | 2 | 3 | 2 | 0 | 0 | 0 |
| prometheus | 2,000 | 11 | 45 | 23 | 1 | 2 | 2 |
| guava | 2,000 | 4 | 16 | 13 | 1 | 1 | 1 |
| retrofit | 343 | 2 | 6 | 5 | 0 | 0 | 0 |
| curl | 2,000 | 1 | 16 | 16 | 0 | 0 | 0 |
| libuv | 2,000 | 3 | 15 | 13 | 0 | 0 | 0 |
| sqlite | 2,000 | 5 | 8 | 3 | 0 | 0 | 0 |
| json | 1,661 | 23 | 962 | 793 | 3 | 31 | 20 |
| fmt | 2,000 | 5 | 7 | 2 | 0 | 0 | 0 |
| newtonsoft.json | 1,430 | 12 | 192 | 101 | 1 | 1 | 1 |
| polly | 1,997 | 17 | 609 | 290 | 1 | 1 | 1 |
| serilog | 678 | 8 | 16 | 6 | 0 | 0 | 0 |
| ripgrep | 1,910 | 4 | 99 | 92 | 1 | 3 | 3 |
| tokio | 2,000 | 11 | 32 | 14 | 1 | 2 | 2 |
| clap | 1,504 | 2 | 8 | 5 | 1 | 1 | 1 |
| **Pooled** | 39,478 | 180 | 4,126 | 900 | 17 | 71 | 20 |

### Withholding and oversize

The submodule or VCS-directory stratum has 1,965 pairs (153 C3 renames and 22 C4 groups) overall, and 817 pairs (18 C3 renames and 5 C4 groups) inside the proxy. A submodule or VCS-directory withholding condition prevents the product from asserting moves. C3 here still records the Git oracle supply for those pairs.

Inside the proxy, 5 additional pairs have another hidden inventory entry with 0 C3 renames. The proxy stratum clear of these inventory conditions has 38,656 pairs, 4,108 C3 renames and 66 C4 groups.

| Repository | Flagged pairs | Flagged C3 | Flagged C4 | Proxy flagged pairs | Proxy flagged C3 | Proxy flagged C4 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| fathom | 1 | 0 | 0 | 1 | 0 | 0 |
| flask | 816 | 18 | 5 | 816 | 18 | 5 |
| webpack | 1,148 | 135 | 17 | 0 | 0 | 0 |

Blobs over 2 MiB leave 2 C3 and 0 C4 candidate identities unknown overall. The proxy includes 2 C3 and 0 C4 unknown identities. Size was checked on every candidate identity. Unrelated blobs have no size claim in this census.

- json a8f711a2f18e C3, 2,251,051 bytes, proxy pass. `{"removed": ["benchmarks/files/nativejson-benchmark/canada.json"], "added": ["benchmarks/data/nativejson-benchmark/canada.json"]}`
- json a8f711a2f18e C3, 55,554,625 bytes, proxy pass. `{"removed": ["benchmarks/files/jeopardy/jeopardy.json"], "added": ["benchmarks/data/jeopardy/jeopardy.json"]}`

### Commands and verification

Git `git version 2.54.0 (Apple Git-157)`. Scratch folder `repo/workspace/tmp/f202-g7/`. Acquired exact pins with `python3 acquire.py` via shallow blob-free fetches (`git fetch --no-tags --no-recurse-submodules --depth=2400 --filter=blob:none origin PIN:refs/g7/pin`). Fathom reused local Git objects. Clap needed a blob-free depth of 8,000 to reach the first-parent root. The other pins reached the cap or a genuine root at the initial depth. Used candidate-object fetches with no negotiation only where an exact candidate's size required it.

Ran `python3 run_all.py --control`, `python3 fixture_control.py` and `python3 run_all.py`. Git operations were first-parent log, no-renames raw diff, exact rename diff, tree-object batch listing and candidate blob-size lookup. The archived 1,080-pair control reproduced 10 exact renames overall, 960 proxy-passing pairs, one C3 rename and zero C4 groups inside the proxy. The synthetic control passed unchanged-holder and executable-bit exclusions, 1-to-2 groups, the oversize unknown and gitlink/VCS withholding. Report totals were rederived from every pair row. The independent inventory check used `python3 check_proxy.py`. PASS independent git ls-tree -r -t comparison on 108 roots from clear pairs.

Three recoveries preceded the complete pass. The pin ref was moved outside `refs/heads/` so annotated tags could be preserved and peeled. Candidate-only fetches used explicit wants with no negotiation after a shallow-filter fetch failed. The tree reader canonicalized raw octal modes when a historical directory used a leading zero. Original baselines were rerun.

| Bound input or evidence | SHA-256 |
| --- | --- |
| `pairs.tsv` | `232f67b8256433006abb3f401ee722529c078cb59d91bcf0c52b980887c95573` |
| `acquire.py` | `1b2d522f74c770f6a83af13288238afaa3cc136196e4d92d3a18841c91c939fb` |
| `count.py` | `29cd818fab076cebde01ce14ca198e35063aa5ecafaeb34a378323c76740d94c` |
| `run_all.py` | `5f85ee2acc4346329a16e1daa26ad598cbf59de18c698ab96dbd10f4f6245537` |
| `fixture_control.py` | `36b35d388172be8955ef8a37a277397081b4cbfe63fbbc1e79d579107c2fd503` |
| `controls-r2.log` | `af7bf521bd67ac1cffedb0c34717545030758cf44c6e619e242eeddbba106d56` |
| `count-r2.log` | `284b3ef926141bc52ed4bd7f22ac6797bb731bae5b9d672da7c1b060ba103db1` |
| `check_proxy.py` | `7c55febff8cbcd7149f53db4ba43fb0f685b5df8e7518b89053fce85c1063269` |
| `check-proxy.log` | `a03a5cbe2d7fe38e7ea2ebe1ae753eaefe555cecc89bba3e64c14dc53edfef15` |
| `report.py` | `6257c236c0974876fba79426d2bdc8b2133be3b030c47ca550caa26e5da1633a` |
| `evidence.sha256` | `03a4dbeca319eb283d966b09ea1759ab2356b958456fcb6df80a894cba3282dd` |

### F205 capped pool

**Capped B3 supply is 224 against 50. Capped B4 supply is 22 against 20.** Without the five registered coverage repositories, the counts are 178 and 17. On that alternative B4 would remain unmeasured for want of supply. These are Git-only supply figures before product refusals.

### Pair file

The new [pair list](../../../../calibration/oracles/git-diff/f205-pairs.tsv) SHA-256 is `28658a854cb7deffe53d477442749bebe6590ee7dd2120232cd0c659ea3999da`. It is derived from the independently reviewed G7 rows in original repository and first-parent order. Every positive clear pair and every positive flagged pair inside the proxy enters. Up to the first 20 zero-supply pairs enter per repository and per stratum. Flagged pairs are used to check withholding and contribute no supply to the clear pool's floors. Both oversize rename identities from G7 are in one selected clear positive pair and stay outside the B3 set.

| Pool | Clear positive | Clear control | Flagged positive | Flagged control | Total | Repositories |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| R4 with the five | 184 | 500 | 2 | 26 | 712 | 25 |
| R4 without the five | 144 | 420 | 2 | 21 | 587 | 21 |

The registered `calibration/oracles/git-diff/pairs.tsv` is unchanged at SHA-256 `232f67b8256433006abb3f401ee722529c078cb59d91bcf0c52b980887c95573`. The G7 receipt manifest hash is `03a4dbeca319eb283d966b09ea1759ab2356b958456fcb6df80a894cba3282dd`. Repeating `python3 pool.py ../f202-g7 F205-LX-42-pairs.tsv capped.json` from `workspace/tmp/f205-lx42/` produced the identical pair file. The selector first verified the G7 manifest and each of its 27 pair receipts.

| Rule | With the five | Without the five |
| --- | ---: | ---: |
| B3, at most 5 per pair and 12 per repository | 224 | 178 |
| B4, at most 2 per pair and 5 per repository | 22 | 17 |
| B4 sensitivity, 2 per pair and 4 per repository | 20 | 16 |
| B4 sensitivity, 2 per pair and 3 per repository | 18 | 15 |
| B4 sensitivity, 1 per pair and 5 per repository | 16 | 12 |

The chosen B4 caps leave a margin of two. The count proxy covers entries and files. Actual refusals can reduce the capped supply.

### Five-line harness plan

1. At `cmd/fathom-lang/treedelta_oracle_test.go:54` and `:87`, add an explicit opt-in F205 manifest path and reader for its header, strata, counts and digest. Preserve the historical default and require exact pins and pair order.
2. At `:126`, `:203` and `:361`, derive expected C3 and C4 from both Git trees and the two native diffs before comparing product output. Use literal path, mode, blob identity and size, and check the result against the pair receipt. Exclude oversize identities and mark flagged B3 expectations empty.
3. At `:244` and `:373`, compare exact move sets in both directions, then compare C4-shaped groups by exact removed and added members and reject any moved group member. Report refused pairs and oversize identities by class, with zero floor credit for refusals.
4. At `:65` and `:81`, keep the fresh shuffled second read for B5, fail on a single R3 disagreement, and compute capped minima only after refusal once the sets agree. The 712 selected pairs cost 1,424 pair reads and 2,848 root materializations, or 1,174 reads and 2,348 roots without the five. Applying the archived median and p95 gives roughly 1.6 to 7.7 minutes of product read time for the full pool. Clone hydration, materialization and grading are additional.
5. At `:139` and `:247`, hydrate the required pinned blobs before grading and measure compressed storage plus the largest old/new pair's full materialized bytes and entry overhead. Materialization precedes the 64 MiB per-root product budget. One retained pair alone has two copies of a 55,554,625-byte blob. The proxy supplies no upper disk bound. Preflight against 45 GiB and retain one pair's temporary roots at a time.

Line references are on public `2cc52e076`. The foreman's review records two constraints for the harness ruling. Check a flagged result for moves before the refusal return at lines 268–272. Preserve the multiplicity of each independently derived identity in the comparison, or reject duplicates before building sets. No LX-42 product run or grade occurred.

| Bound instrument | SHA-256 |
| --- | --- |
| `pool.py` | `8afd68942cbf95b3e0a9f683a814e79070b502b9cc4fa82da2d12613f33ffab2` |
| `capped.json` | `32a04a10ae2f7d04e1b314195692586a876f40e84ef82035d5acd234a8ed3419` |

## F206 product reading

The foreman independently recounted both ledgers on 2026-12-12 and accepted the primary B1–B5
results. The registered primary pool has 712 pairs across 25 repositories. Removing Django,
Express, Axios, Nest and Zod gives the 587-pair sensitivity across 21 repositories. Under F206-R5f
that sensitivity supplies the reading if the owner excludes those five under F197-R8.

| Bar | Floor | Primary | Without the five |
| --- | --- | --- | --- |
| B1, both directions | 200 pairs, 2,000 paths | PASS, 18,002 native paths, 17,991 matched, 11 accounted residuals | PASS, 14,574 native paths, 14,565 matched, 9 accounted residuals |
| B2, tree path coverage | 200 pairs | PASS, 1,621,444 paths | PASS, 1,450,877 paths |
| B3, exact renames | 50 capped renames | PASS, 224 | PASS, 178 |
| B4, exact identical-content groups | 20 capped groups | PASS, 22 | Not measured, 17 |
| B5, fresh shuffled second read | All pairs | PASS, 712 pairs | PASS, 587 pairs |

Both pools have zero disagreements, refusals, clear pairs with hidden moves, product claims
without an oracle-A row, B2 extra, unexplained or duplicate paths, output byte differences,
and time-budget differences. All 28 flagged pairs in the primary pool and all 23 in the
sensitivity were checked for prohibited moves. The same two oversize native identities received
no credit in either pool. B3 caps are 5 per pair and 12 per repository. B4 caps are 2 per pair and
5 per repository. The first pass supplies B1–B4. B5 compares each first output to a fresh read in
a fixed shuffled order. LX-42 stays open for the later layers.

### Run and controls

The pair registry landed first at `699162e7f397e06a5e1b5d9f8d360c909c3ab568`. The foreman accepted
exact clean harness `5f112af7bc01c7a6fecff4e3fd46b11935db588b` and its race-tested controls before
accepting the preregistration. Eight stub outputs each failed on their named check while B1 and
B2 passed. These controls cover a move in a control pair, a move in a flagged pair, a move in a
refused flagged pair, a group member reported as a move, a missing group member, an extra group
member, an omitted rename and a repeated record. The 1-to-2, 2-to-1, 2-to-2 and unchanged-holder
group shapes each passed. See `TestLX42F206Oracle` and `treedelta_f206_controls_test.go` in
`cmd/fathom-lang`, and the [run instructions](../../../../calibration/oracles/git-diff/f206/README.md).

Git was `2.54.0 (Apple Git-157)`. The sole corpus invocation used `GOMAXPROCS=4` and
`go test -p 2 -race -count=1 -timeout 60m ./cmd/fathom-lang -run '^TestLX42F206Oracle$' -v`
under the lane lock, with one pair's roots held at a time. The hydration and disk receipts
reached foreman intake before the call. The in-lock launch check found 124,280,033,280 bytes free
on the filesystem shared by the Git object stores and temporary roots, with 105,491,648,512 bytes
projected free after the largest pair. The foreman posted the independent preflight check during
the active invocation. The call ran 11:28:30Z to 11:57:49Z, exited 0 and recorded 712 pairs in each
pass. The race test took 1,754.22 seconds. Raw receipts remain in lane custody.

| Bound input or receipt | SHA-256 |
| --- | --- |
| `f205-pairs.tsv` | `28658a854cb7deffe53d477442749bebe6590ee7dd2120232cd0c659ea3999da` |
| Preregistration | `b766243c3c73a2ef61ae717304b81ff15597e6c22fdad2130748dd98a03f9525` |
| Disk preflight | `0db29885b7a1ca17d9d32f5a2f759bf955b7b1d93d34f58c18eb002144710bad` |
| Hydration log | `24a896084990b70456a2ecbf4012689668a2670b45da173cb2742bc49a364a90` |
| Product start | `9c4760a0e8e1a6cc701e3c73fe9b7febff9009fa81841ef54dd775e0671c8ebb` |
| Product exit | `f8d011c1d69efbbdb36fad1f288bc2491224649d3c430cfb1fdde71a97b2dea2` |
| Product log | `9eebf9adcebf8b0584328f5982b46aad3548e0787ba6e7d4c16906193d8ab8cb` |
| Start ledger | `dc9411c8b899fb00e38dd6a287156bb0d92a0cb3c30fcb6883d6f3805f61da51` |
| First ledger | `76377e9dfe6e415727df65f1843c0ad62ee0136e21c3862c569dca32f135c4ea` |
| Shuffled ledger | `faa3bd6c253677030a39d9314e7e8307ba4fa762ba8a7dcc1228cd968f096dfa` |
| Run summary | `a1416a6cbe75c8a4a452dad81f9349c0791eac3e8d0fbc3f78400a11970ed9d3` |
