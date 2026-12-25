# LP2-211: -brief on closure, affected and review

LP2-211 verdict: PASS

Two fixed cases from the plan row, one run each form, with no sampling.

| Case | Full bytes | Brief bytes | Ceiling |
|---|---|---|---|
| `django/django` at bb4be85f, `closure -reverse -depth 1 django/utils/timezone.py` | 4152139 | 40000 | 65536 |
| `miniflux/v2`, `review` of 6e31ad5 against its parent, two exported trees | 334056 | 12062 | 16384 |

Django: the 100 nodes and 100 arcs are equal in both forms. All 9 stop codes of the 5380 stoppers keep their counts. The 7109 input digests read as `input_count`.

Miniflux: the brief form has 24 symbol entries. A script over `go/parser` compares the top level declarations of both trees, with comments, and finds 24 added, removed or changed. The names and change kinds match one for one.

Not measured: `affected` on a public corpus. The tests cover its sets and counts on fixtures and on a generated tree of 500 stopped files.
