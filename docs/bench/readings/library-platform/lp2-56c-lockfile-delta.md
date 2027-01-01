LP2-56c verdict: PASS

# LP2-56c: the lockfile delta against npm query and cargo metadata

Bar: at least 100 commits per ecosystem from at least three projects, 500 changed npm packages, 300 changed Cargo
packages and 10 commits that change bytes and no package. Every row is native, no native change is missing, and the
equal commits have no rows.

Selection, written in `pins.json` before the run: per project the newest 40 first-parent commits at or before the
pinned head that change a lockfile, each compared with its first parent. No commit was dropped, added or made.

Grade: `calibration/oracles/lang-library/lp2-56c/`. `record.py` runs `npm query '*' --package-lock-only` (npm 11.19.0)
and `cargo metadata --locked --all-features` (cargo 1.100.1) on both sides. `grade.py` takes the difference of the two
lists, runs `treedelta -locks` twice on the same lockfiles and writes `record.json`.

| Project | Commits | Graded | Added | Removed | Changed | Moved | Graded with no package |
|---|---|---|---|---|---|---|---|
| npm/cli | 40 | 40 | 31 | 147 | 134 | 20 | 0 |
| microsoft/playwright | 40 | 40 | 10 | 68 | 129 | 0 | 2 |
| open-telemetry/opentelemetry-js | 40 | 40 | 170 | 228 | 788 | 111 | 2 |
| puppeteer/puppeteer | 40 | 40 | 48 | 1448 | 492 | 68 | 2 |
| BurntSushi/ripgrep | 40 | 39 | 11 | 8 | 111 | 0 | 1 |
| nushell/nushell | 40 | 37 | 33 | 36 | 144 | 0 | 14 |
| astral-sh/uv | 40 | 37 | 0 | 7 | 318 | 0 | 10 |

npm: 160 commits and 3,693 changed packages. Cargo: 120 commits, 114 graded, and 668 changed packages. 31 commits
change bytes and no package, and none of them has a row of any kind. No failure.

## Limits of the comparison

- Six Cargo commits are not graded because cargo gave no list for one of their lockfiles: it would not use the
  lockfile under `--locked`, or it could not read the manifest. No lockfile was refused by the reader.
- 100 npm entries of puppeteer are left out as `not-a-version` and said so in `uncompared`. No native change was
  missing with them left out.
- A source row is checked for its two classes being native for the name, not for the entry. Of the 312 rows, 311 go
  from unknown to registry (287 puppeteer, 24 npm/cli) and one from git to registry (nushell).
- No commit removes an integrity field, and cargo metadata has no integrity to compare. That row is held by the
  fixtures only.
- The native lists were recorded with network access for cargo. The grade step is offline and needs that corpus.

## Grader revision on 2027-01-01

The original table predates the stricter comparison. The grader now matches npm entries by install path and
pairs remaining copies by version, then across a single version change. It checks the exact set of source
transitions by name and resulting version, and the number of npm integrity losses per name and resulting version.
Identical source transitions for the same package and version share one output row. Cargo metadata provides no
integrity field.

Four offline tests in `grade_test.py` cover an unrelated unsigned copy, repeated losses, moved copies and a Cargo
version change. The historical native lists were unavailable for this replay. The counts above describe the
original run only. A fresh grade on the pinned corpus is still needed for the stricter comparison.

A separate offline smoke test on 2027-01-01 compared `npm query '*' --package-lock-only` (11.19.1) with two
runs of `treedelta -locks` at `daa8b236f`. For one synthetic npm dependency both reported a transition from
1.0.0 to 1.1.0, registry to Git and one loss of integrity. The two CLI runs were byte-identical.
This fixture contributes no commits to the corpus count.
