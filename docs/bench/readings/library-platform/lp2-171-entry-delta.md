# LP2-171: task and job deltas against libyaml

Bar, set by the row: 300 seeded edits over at least three pinned projects, seeded from libyaml node marks. Every
edited entry is listed, no other entry is listed, and each edit outside the entries gives the residual. **Met.**

Harness: `calibration/oracles/lang-library/lp2-171`. Projects and commits are in `subjects.json`. Sample rule: 100
edits per project, over its workflows and Taskfiles in the order of the SHA-256 of their path, one kind in turn.
152 edits fell on Taskfiles and 148 on workflows, in 164 files.

| Edit | Edits | Entry missed | Other entry listed | `outside-blocks` |
|---|---|---|---|---|
| change | 60 | 0 | 0 | 0 |
| add | 60 | 0 | 0 | 0 |
| remove | 60 | 0 | 0 | 0 |
| rename | 60 | 0 | 0 | 0 |
| outside | 60 | 0 | 0 | 60 |

13 edits also counted an unchanged entry as `merged-configuration`. That is unknown, not a listed entry.

Not covered: `tasks` or `jobs` written as a flow mapping, and files libyaml reads no entry in. `add` writes a
one-line entry and `change` appends a comment to one line.
