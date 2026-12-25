# LP2-179: Taskfile order names in closure

`fathom-lang closure -kinds order` against `task --summary` of go-task 3.54.0. The script is
`calibration/oracles/lang-library/lp2-179/oracle.py`.

Subjects: every `Taskfile*.yml` and `Taskfile*.yaml`, in any letter case, of five projects. Each
project was read as a copy holding its tracked `.yml` and `.yaml` files. Each folder of go-task's
`testdata` was read as its own tree, as that project's tests read it, and the rest of go-task as one
tree. `task` saw a second copy with every `sh:` value replaced by a literal. No task was run.

| Repository | Commit | Files | Read complete | Edges equal to arcs | Native edges with no arc | Arcs with no native edge | Tasks `task` refused |
|---|---|---:|---:|---:|---:|---:|---:|
| anchore/syft | e6530cfb6c4f | 1 | 0 | 10 | 1 | 0 | 3 |
| arduino/arduino-cli | 9c8c41e71cb4 | 1 | 0 | 15 | 0 | 0 | 0 |
| arduino/arduino-lint | 0f7213c3375d | 1 | 0 | 38 | 0 | 0 | 0 |
| goreleaser/goreleaser | cf0a859384e8 | 1 | 0 | 1 | 0 | 0 | 0 |
| go-task/task | 8de77aa19d57 | 210 | 86 | 95 | 9 | 6 | 30 |

Bar: at least 100 native edges equal to the arcs on at least three projects. Met with 159.

No file that reads complete lacks a native edge or has an extra arc. The 86 complete files hold 43
of the equal edges, all in go-task's `testdata`. All 10 native edges with no arc and all 6 arcs with
no native edge are in files that read incomplete. An arc of a task that `task` refused to summarise
was not compared.

The four single-file projects have no complete file, so a complete answer is proven on go-task's
test files only.

Bar: 30 seeded dangling names each read incomplete. Met with 30 of 30, each with an
`order-unresolved` stop on the rewritten line, and `task --summary` listed each. Fixed rule: of the
equal edges whose line holds the name once, in folder, path and name order, every k-th of 152.

Not measured: a Taskfile outside the read tree that includes one inside it, and an includer whose
name the reader does not detect as a Taskfile.
