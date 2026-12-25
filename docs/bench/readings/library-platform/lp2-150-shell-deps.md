# LP2-150: shell source dependencies

Date: 2026-12-24. Reader: `pkg/lang/deps`, dialect `bash`.

## Agreement with bash

`TestShellDepsAgreeWithBash` seeds more than 40 scripts and runs each in bash 5 from the root and from its own directory.
It records what each file sourced with `bash -x` and `PS4`.
Every edge is a file bash sourced.
Every sourced file is an edge or its script reads incomplete.
Both hold at 1.000 on the seeded tree.
This covers the written forms in that tree and no others.

## Public projects

Selection rule: every tracked file ending in `.sh` or `.bash` is read.
Scripts with no extension and `.bats` files are not read by `deps`.
No script of these projects was run.

| Project | License | Commit | Scripts | Complete |
|---|---|---|---|---|
| rbenv/rbenv | MIT | 305403b95d9676f60218904ea7bdd33694ba366e | 3 | 3 |
| bats-core/bats-core | MIT | 76427d91811320feb57b36edb6107ef6791af692 | 54 | 45 |
| nvm-sh/nvm | MIT | c8b5c2ece5bd683d94467b208a48e4462e4ba5b3 | 8 | 5 |
| Bash-it/bash-it | MIT | 45c1e76bb259d74c30c0168bf29b8e8801b3e2b9 | 342 | 236 |

The `deps` evidence is 289/407 complete scripts.

A complete script often loads nothing. The four trees give one dependency edge, because they name most libraries through variables.

## Link sites

These are the `bash` rows of `fathom-lang links` on the same commits, both `sources` and `runs`.
Links also reads shebang scripts, so it covers more files than `deps`.
A resolved site is one the reader linked. No native tool graded it.
An ungraded site is a candidate.

| Scope | Resolved | Sites | Unknown | Ungraded | Disagreed |
|---|---|---|---|---|---|
| Whole link sites | 496 | 1245 | 545 | 204 | 0 |
