# LP2-53b: did an edit stay inside what it declared

## Question

Does `receipt` report the same changed Go declarations as `go/ast`, and a region for every line `git diff -U0` lists?

## Method

`TestReceiptAgreesWithGitAndGoAst` in `pkg/lang/change` holds the native side. It reads each
declaration and struct field with `go/ast` and compares their whole lines. A changed `.go`
file is declared by its changed declarations and gaps. An added, removed, mode-changed or
other file is declared whole. The subjects and pins are in
`calibration/oracles/lang-library/lp2-53b/subjects.json`.

The sample rule is the newest 80 non-merge commits that change a `.go` file, from each pinned
revision. To record again, delete `record.json`, clone each subject under its name into one
folder and run the test with `FATHOM_RECEIPT_CLONES` set to that folder. Each case is saved
as it finishes. A full run took under 3 minutes.

One declaration is left off each commit's list, chosen by the commit digest. A file with no
segment reader is never the one left off, because undeclared it reads `unknown` and not
`outside`.

## Result

| Measure | Count | Bar |
|---|---|---|
| Projects | 3 | 3 |
| Commits | 240 | 150 |
| Changed declarations by `go/ast` | 2247 | 600 |
| Changed gaps by `go/ast` | 304 | 100 |
| Added or removed files | 50 | 50 |
| Commits reading `inside` with the full list | 240 | 228 |
| Reported declarations `go/ast` does not show changed | 0 | 0 |
| Changed declarations not reported | 0 | 0 |
| One left off reads `outside` and names it | 240 of 240 | all |
| Same answer from `-base -diff` | 240 of 240 | all |
| Lines `git` lists | 54604 | |
| Listed lines in no region, by equal alignment | 47 | |
| Other listed lines in no region | 0 | 0 |

## Where the bar is not met as written

47 of the lines `git` lists stand in no reported region. In each case `git` had an equal
choice. Either the added or removed block could stand elsewhere with the same text, or a line
of the same text next to the block could have been listed in its place. The test accepts a
line only when that other choice puts it in a reported region. The library runs no line diff,
so it cannot follow the choice `git` made.

## Not proven

- The native side and the fixes to it were written beside the reader, on these same commits.
  No held-out set was drawn.
- Python and TypeScript have no corpus here.
- A file too large for the tree delta is compared byte for byte. A changed one reads `unknown`.
