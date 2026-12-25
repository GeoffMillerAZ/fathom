LP2-204 verdict: MISS

# LP2-204: every name a JavaScript or TypeScript declaration binds

66 of 31,608 module-level names are not listed in files that read complete. The bar is zero. All 66 are in files
that report syntax errors. Such a file carries `syntax_errors` and does not read incomplete. 63 of the names are
in six Flow files and 3 are in two other files. No name is unlisted in a file without a
reported syntax error. The reader was not changed for this.

## The construct

| Kind of name | Unlisted |
|---|---|
| variable, plain | 25 |
| variable, from a pattern | 19 |
| type alias | 11 |
| function | 6 |
| interface | 4 |
| class | 1 |

The files are Flow sources with a `.js` extension, plus two files the pinned grammar does not parse cleanly. An
older rule keeps a flagged file out of `incomplete` and reports the errors apart. Its tests pin that, so this row
did not change it.

## Binding forms

`TestScriptBindingFormsAgreeWithCompiler` generates every pattern form nested to depth three, under `const`,
`let`, `var`, `export` and `declare`, for `.js`, `.mjs`, `.cjs`, `.jsx`, `.ts` and `.tsx`. It compares the names
with the TypeScript 5.9.3 compiler's: 0 missing, 0 extra. The compiler comparison needs `FATHOM_TYPESCRIPT` and
is skipped without it. The comparison with the generator's own list always runs.

These forms are not listed. The file reads incomplete and gives the reason.

- A `var` in a block or a loop head at module level.
- A namespace name.
- A declaration the grammar reads as an expression: `using` in TypeScript, and a `let` cut off by a comment.
- A pattern part of a kind the reader does not know.

## Projects and selection

| Project | Pinned commit | Licence |
|---|---|---|
| gatsbyjs/gatsby | `40e8760a6142a3df321399acfe2ee09cd1057308` | MIT |
| mui/material-ui | `41c2e3b51515f294832352295505549336ad2cd7` | MIT |
| remix-run/remix | `28ad6c994d52a862484341a0626d96fe1bef71fc` | MIT |
| nodejs/undici | `1c13124331979e1f251e0cf05026863b556a8784` | MIT |

`pins3.txt` was written before any run on them. None is in `pins.txt`, `pins2.txt` or the reserved list. No
project file is in this repository.

Per project: the tracked `.js`, `.mjs`, `.cjs`, `.jsx`, `.ts` and `.tsx` files in the order of the SHA-1 of their
path, at most 2,500. The compiler's names are those of the top-level statements and of every module-level `var`.
Imports are not counted.

| Count | Value |
|---|---|
| Files | 8,019 |
| Files that read incomplete | 40 |
| Names | 31,608 |
| Names from patterns | 4,946 |
| Names from nested patterns | 24 |
| Names listed | 31,494 |
| Names in files that read incomplete | 864 |
| Names unlisted, syntax errors reported | 66 |
| Names unlisted, no error reported | 0 |

The counts of names include those in incomplete files.

## The LP2-29 grade

The grader ran at 20 pairs per project and extension, not 40, to keep within the time limit on a busy machine.

| Count, both directions | Value |
|---|---|
| Pairs, runs | 167, 334 |
| Added, removed, changed entries | 83, 83, 208 |
| Native differences: added, removed, changed | 115, 115, 312 |
| Reported: added, removed, changed | 78, 78, 194 |
| Unknown: added, removed, changed | 37, 37, 118 |
| Disagreements | 0 |
| Changed entries confirmed by written context only | 10 |
| Runs the native parser did not parse, not compared | 48 |
| Runs withheld for the whole document | 2 |

## Earlier runs on these projects

The projects were graded more than once. All runs are listed.

1. A names run found 66 unlisted names in flagged files. An LP2-29 run at 40 pairs was cut off by a session limit
   after 216 pairs. Those 432 runs held 0 disagreements and no total was made.
2. A review then found that a `var` in a block or a loop head was neither listed nor reported. The reader changed:
   such a file now reads incomplete. The change did not come from the run on these projects.
3. The names run on the changed reader showed 11 more unlisted names. They were a grader fault: it counted the
   `var`s inside a top-level function. The grader was repaired. The reader did not change.
4. The counts above are from the final reader and the final grader.

SHA-256 of the binary `2464b181bd4e1a175a93da5039cce6028877c7b6320fd3f7e5e1d3392134b6c9`, of `names.js`
`81465b7b9903ab7172af9077436642aea15d3bfa234b75ce92069d9e6edcbdb1` and of `holdout.js`
`daef827a3bcd67bcafdafdadde5d4b6f8f993bd711b034b21ea22b02f213261d`. Node is 24.21.0.

## Cost of the hoisted `var` rule

One module-level `var` in a block or a loop head makes its file incomplete. The symbol move trace then reads
`unread-file` where it read a verdict.
