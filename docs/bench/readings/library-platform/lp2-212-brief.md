# LP2-212: -brief on occurrences, find, pack and links

LP2-212 verdict: PASS

Two fixed cases from the plan row, one run each form, with no sampling. `links` ran on the miniflux tree.

| Case | Full bytes | Brief bytes | Ceiling |
|---|---|---|---|
| `django/django` at bb4be85f, `occurrences get_current_timezone` | 371362 | 5025 | 16384 |
| `miniflux/v2` at 09473722, `pack -budget 8192 -at internal/reader/handler/handler.go:206` | 51467 | 4028 | 16384 |

Django: the 13 file rows are byte equal. The counts per reason match: 4053 `unmeasured-dialect`, 3 `syntax-error`, 1 `vcs-metadata`.

Miniflux: the 8 span rows are byte equal. The omitted counts match: 78 header, 79 body, 4 referrer. All 4 referrers stay listed. The 1 `not-regular` unread row is counted. The row does not name the `-at` position. This one was picked by trying function positions until the full size and the 4 callers matched.

`links`: the link rows are equal and the counts per reason match. `links.json` went from 568376 to 558397 bytes, because the links are nearly all of it. `-brief` does not make this answer short.

Exit codes and error lines are equal in both forms of all three runs. `find` was not measured on a public corpus. The tests cover it on a generated tree of 2000 unread files.
