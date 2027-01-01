LP2-56c verdict: PASS

# LP2-56c: the lockfile delta against npm query and cargo metadata

Bar: at least 100 commits per ecosystem from at least three projects, 500 changed npm packages, 300 changed Cargo
packages and 10 commits that change bytes and no package. Every row is native, no native change is missing, and the
equal commits have no rows.

Selection for the original run and the 2027-01-01 replay, written in `pins.json` before the run: per project the newest 40 first-parent commits at or before the
pinned head that change a lockfile, each compared with its first parent. No commit was dropped, added or made.

Grade: `calibration/oracles/lang-library/lp2-56c/`. `record.py` runs `npm query '*' --package-lock-only` (npm 11.19.0)
and `cargo metadata --locked --all-features` (cargo 1.100.1) on both sides. `grade.py` takes the difference of the two
lists, runs `treedelta -locks` twice on the same lockfiles and writes `record.json`.
The replay with the changes in `52fcabd6d` regenerated the native listings. All 280 commit and parent pairs
matched the pinned first-parent selection. The output ledger matched the checked-in
`record.json` byte for byte. The earlier report stated 114 fully graded Cargo commits.
The ledger and the replay both show 113.

## Replay counts

Added, removed and changed include every lockfile with native truth. The package floor
uses only fully graded commits. A commit with even one missing native list cannot earn
a commit, a package or an equal case toward the bar.

| Project | Commits | Graded | Added | Removed | Changed | Moved | Changes on fully graded commits | Equal commits |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| npm/cli | 40 | 40 | 31 | 147 | 134 | 20 | 312 | 0 |
| microsoft/playwright | 40 | 40 | 10 | 68 | 129 | 0 | 207 | 2 |
| open-telemetry/opentelemetry-js | 40 | 40 | 170 | 228 | 788 | 111 | 1186 | 2 |
| puppeteer/puppeteer | 40 | 40 | 48 | 1448 | 492 | 68 | 1988 | 2 |
| BurntSushi/ripgrep | 40 | 39 | 11 | 8 | 111 | 0 | 130 | 1 |
| nushell/nushell | 40 | 37 | 33 | 36 | 144 | 0 | 213 | 6 |
| astral-sh/uv | 40 | 37 | 0 | 7 | 318 | 0 | 52 | 10 |

npm reached 160 fully graded commits and 3,693 changed packages. Cargo reached 113 fully
graded commits and 395 changes. Including graded files in partially graded commits
brings Cargo to 668 changes. All 23 equal commits changed lockfile bytes and had no
change rows. The two runs of each command were byte-identical. No disagreement remained.

## What the replay checked

- The comparison matches npm entries by install path, then remaining copies by version,
  then across a single version change. It checks the exact set of source transitions by
  name and resulting version and counts integrity losses per npm package and version.
  There were 311 npm source changes and one Cargo source change.
- Eight Nushell commits kept the same package names and versions but changed the Git
  revision of `reedline`. All eight `commit_changed` rows matched Cargo's source IDs.
  The earlier count of 31 equal commits included these eight changes.
- Playwright removed a lockfile containing a named root with no written version at
  `a8c1a59f0afe`. The reader now reports its removal with `version_unknown: not-written`.
  Two present lockfiles still cannot establish a version change from an unwritten version.
- The offline grader rejects duplicate or short selections and requires at least three
  projects with graded commits per ecosystem. Its eight tests cover the population
  floors, repeated copies, moves, integrity losses, source classes and Git revisions.

## Limits of the comparison

Seven Cargo commits had at least one lockfile without a native listing. Cargo refused a
locked update for one ripgrep commit and three Nushell commits. It could not parse the
nested `uv-trampoline` manifest for three uv commits. No lockfile was refused by the reader.
The reader disclosed 160 npm entries as `uncompared`. The comparison found no omitted
native change. The selected npm histories contained no loss of integrity. Cargo metadata
provides no integrity field. Integrity losses remain fixture-tested.

## Reproduction

Use the pinned tool versions above with an isolated `CARGO_HOME`. `fetch` and the Cargo
recording need network access. Grading uses only the recorded native lists and local files.
The SHA-256 of the selection is
`fc665033e299f4429f58498f3a2d6ddef33fef72d59c42d25e13f9b52ecbff88`
over the lines `PROJECT COMMIT PARENT` with full hashes, single spaces and LF in pin
and selection order.

```sh
oracle=calibration/oracles/lang-library/lp2-56c
python3.13 -I -B -S "$oracle/record.py" fetch "$CORPUS"
python3.13 -I -B -S "$oracle/record.py" record "$CORPUS" "$CARGO"
python3.13 -I -B -S "$oracle/grade_test.py"
python3.13 -I -B -S "$oracle/grade.py" "$CORPUS" "$BINARY" "$CORPUS/replay.json"
cmp "$oracle/record.json" "$CORPUS/replay.json"
```
