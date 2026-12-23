LP2-45b verdict: PASS

# LP2-45b: symbol moves on seeded and real history

Date: 2026-12-23. The bar is met on both sets: no false `moved`, no native move missed.

## The first run failed

The first frozen run, built at `ebd521d7a`, found none of the 166 native moves in attrs.
`pkg/lang/view/lineage.go` counted a `.pyi` stub as a Python holder.
The reader does not read `.pyi`, so every Python symbol in such a tree was `unknown` with `unread-file`.

A stub declares and never defines.
It now never counts as a holder, unless it failed to read for a reason other than its size.
The seeds, commit list and native moves did not change.
The labels were read again and frozen again later, see the last section.

attrs was read again, with fathom built from `bc425474f` plus this fix.
The other four subjects keep their rows from the first run.
None of them has a `.pyi` file at any first-parent commit, so the fix cannot change their rows.
They were not read again with the newer build, because a full run takes hours on a loaded machine.

## Method

The recount in `calibration/oracles/lang-library/lp2-45b` reads Go with `go/ast` and Python with CPython `ast` and `tokenize`.
It reads no fathom output.
`record.json.gz` holds what `fathom-lang treedelta -symbols` said.
A commit where it named no symbol and no path has no row, unless the commit is labelled.
Both history files hold the count and digest of every commit list, and the grade fails when they differ.
The `record` step saves each commit under the binary's digest, so a second start goes on from there.

## Frozen before the first fathom run

| What | SHA-256 |
|---|---|
| Seeded corpus (seeds 45201 and 45202) | `fa7ab10ccf4c5ba16d153af8e1b2ce28d4f86b1e62e522bd7f9b9f9f50aff477` |
| `seeded-native.json.gz` | `d952e83f0aa4f8701d8a3ed31c8266028f4772f28b658ac2857485b1d6aafa7f` |
| `subjects.json` | `63ff36638c0a3770358da2accff0f5dbcdd56dbcd03cd457f559fc12e9c20e48` |
| Commit list and native moves, one row for every commit | `28e474c0ab814b23a3c6155306331b63c99a8b54e68623a3cc25c15ad7d102eb` |
| First labels, as proposed by the script | `5bdeace4e1fccbc849c015b6a7fcba950548211b974f49cb411e88ffeceb6cba` |

The labels in use were frozen after that run.
The text inside `labels.json.gz` has the digest `b6e30d7f841f6e45d6c9914f788a4f8536d13c89cf7774d8abc49227a44017c1`.

The files were packed after the last run to keep them small.
`native.json.gz` now leaves out the commits without a native move. Its digest is `a1f6df9151124783b1d2e32d423863938101751aad632c904bfa393d3d5e7675`.
The `freeze` step puts those commits back from the clones and gives the digest in the table again.

## Seeded

| Language | Cases | Decoys | Native moves | Found | False |
|---|---|---|---|---|---|
| Go | 360 | 160 | 333 | 333 | 0 |
| Python | 360 | 160 | 374 | 374 | 0 |

## Real

| Subject | Language | Commits | Native moves | Found | False | Missed |
|---|---|---|---|---|---|---|
| cli | Go | 1600 | 500 | 500 | 0 | 0 |
| prometheus | Go | 600 | 104 | 104 | 0 | 0 |
| fastapi | Python | 200 | 59 | 59 | 0 | 0 |
| flask | Python | 200 | 98 | 98 | 0 | 0 |
| attrs | Python | 200 | 166 | 166 | 0 | 0 |

Pins are in `subjects.json`.
Each Go subject has more than 200 commits so that Go has at least 50 native moves in each.

Unknown symbols by reason:

| Subject | `no-equal-tokens` | `no-fingerprint` | `tie` | `no-body` | `unread-file` |
|---|---|---|---|---|---|
| cli | 1499 | 946 | 54 | 8 | 0 |
| prometheus | 325 | 177 | 17 | 0 | 0 |
| fastapi | 38 | 18 | 5 | 0 | 0 |
| flask | 85 | 67 | 24 | 0 | 0 |
| attrs | 19 | 329 | 52 | 0 | 0 |

No subject has an unread path.

## Labelled refactor commits

52 commits and 854 labelled moves. This sets no bar.

`labels.py` proposes rows from `git show --color-moved`.
The labeller is an AI agent, not a person.
It read all 876 proposed rows against the old and the new text of each declaration. In 778 rows the two texts are equal apart from indentation.
It kept 854 rows and refused 22:

- 13 Go declarations whose body went elsewhere or was written anew, so only the name is kept.
- 1 Go test helper that shares its name with a new function.
- 8 Python `def` lines that are examples inside a docstring.

The refused rows are listed in `labels.py`.

This reading came after the first fathom run, so the labels are not blind.
The first labels were frozen before that run, but only three refusals in them were read by hand.
The labeller read no fathom output for the rows while it judged them, but it knew the totals below and had seen the fathom rows of one commit, `112552fec126`.
Fathom had found none of the 22 refused rows, so refusing them raises the recall. Both counts are given.

| Labels | Language | Labelled | Found | `no-equal-tokens` | `tie` | `unread-file` | Not listed |
|---|---|---|---|---|---|---|---|
| Read by hand | Go | 647 | 544 | 77 | 26 | 0 | 0 |
| Read by hand | Python | 207 | 174 | 32 | 1 | 0 | 0 |
| First, as proposed | Go | 661 | 544 | 91 | 26 | 0 | 0 |
| First, as proposed | Python | 215 | 174 | 32 | 1 | 0 | 8 |

A move that the script did not propose, such as one with a new name, is not labelled. The recall does not count it.
