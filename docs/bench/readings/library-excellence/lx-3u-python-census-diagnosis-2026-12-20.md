# F258 Python check census diagnosis, 2026-12-20

F258 verdict: MISS

F258 accepted the diagnosis of the [F256 census](lx-3u-python-census-2026-12-14.md).
The census covers Black, mypy, Scrapy and Pydantic at their four pinned commits.
Python `check` remains `partial` and LX-3u remains deferred.

| Accepted cases | Total | Stock diagnostic | Patched diagnostic | Both |
|---|---:|---:|---:|---:|
| Originals | 1,903 | 7 | 7 | 7 |
| Mutants | 3,533 | 35 | 14 | 14 |

Across the 16,801 kept cases, the patch added no diagnostic to an accepted
case. It cleared 21 of the 35 accepted mutants that stock diagnosed and
none of the seven accepted originals. The census stays a miss on three
bars fixed before the reading.

The same seven accepted originals and 14 accepted mutants carried stock
and patched diagnostics at the same positions. The following are likely
causes, by the lane's reading of four projects.

| Form | Cases | Files |
|---|---:|---:|
| A starred string in a bare tuple, as in `g = 1, *"ten"` | 5 | 1 |
| A default in a type parameter list, such as `T=int`, `*Ts = ...` or `**P = ...` | 4 | 2 |
| `*not c` and `*lambda: a` inside a subscript | 1 | 1 |
| A starred assignment target with a parenthesized operand, as in `*(a), (b) = 1, 2` or a multiline list target containing `*(rest)` | 6 | 2 |
| A column-one comment between an indented decorator and its indented method | 5 | 1 |

The foreman verified the counts and positions. Whether each form is one
grammar fault and whether the annotation patch reaches any of them remain
unproven until a repair clears the corresponding cases.

The set-apart Black file `profiling/dict_huge.py` is 1,118,824 bytes. One
in-process development read of the original with stock reader
`c154e0d31680a651539924f1c3196f8b8a8261b7` returned incomplete. Its Note
classified the failure as reaching the grammar module's 64 MiB WASM
linear-memory limit. The read did not measure peak memory. The calibration
door omits reader Notes, which left the two stopped stock attempts without
a reported cause.

The reader doors give no evidence about the patch on the nine set-apart
cases. The tree host found the original's patched tree equal to stock.
