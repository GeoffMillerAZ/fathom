# LP2-227: processor time of a Go closure on a large vendored tree

LP2-227 verdict: PASS

`fathom-lang closure daemon/create.go` in moby/moby at ca531e74, built from the commit before the row and from the row's own commit, two runs each on one machine, in turns.

| Build | user seconds, run 1 | user seconds, run 2 | wall seconds |
|---|---|---|---|
| before | 30.19 | 31.75 | 57, 60 |
| after | 17.27 | 17.57 | 45, 46 |

The row uses 56 percent of the user seconds, against a bar of 70. The two answers have 95,248 lines and differ in one, the digest of the program that wrote them.

The machine ran other builds at the same time. System time, about 32 s in each run, is not part of the bar and did not change with the row.
