# LP2-132 edges into function tables

Subject: this repository at c10bacb90, exported with `git archive`. Both builds ingested the same tree into an empty store with `FATHOM_TENANCY_BUDGET=4GiB`. "Before" is that commit. "After" adds the change.

| | before | after |
|---|---|---|
| stored typed edges | 342332 | 342504 |
| edges written by the typed pass | 256810 | 256982 |
| ingest seconds, run 1 | 159 | 126 |
| ingest seconds, run 2 | 154 | 170 |

- 172 edges are new and none is gone. They start at 150 functions and end at 50 package variables.
- `cmdLinks` now reaches `linkJoiners` and `markdownLinks`. Before, `linkJoiners` had no edge in.
- The seconds show no cost that can be told apart from machine noise. Run 1 ran before then after, run 2 the other way round.

Not measured or covered:

- A table in a nested Go module that the root module reads gets no edge, because the root module is loaded first.
- A table filled only in `init`, or holding only function literals that refer to no function, gets no edge.
