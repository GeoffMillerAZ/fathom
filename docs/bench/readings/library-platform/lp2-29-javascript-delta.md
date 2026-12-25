LP2-29 verdict: MISS

# LP2-29: the JavaScript symbol delta on an independent holdout

The second holdout found 10 disagreements in 732 runs. The bar is zero. The cause is one gap in the reader: it
never lists a name bound inside a nested destructuring pattern, such as `const {engines: {node: x}} = pkg`. The
delta therefore does not report that name. No byte is silent: the bytes are in `residue`. The reader was not
changed after this grade.

## The fault

| Case | Names the reader does not list | Disagreements |
|---|---|---|
| `docusaurus-mjs-000` | two nested pattern names, renamed | 4 changed |
| `docusaurus-mjs-003` | one nested pattern name removed, two added | 3 added, 3 removed |

## Second holdout

| Project | Pinned commit | Licence |
|---|---|---|
| eslint/eslint | `a317552d1ecd184c5ec85c3feccf66235ac58cc9` | MIT |
| prettier/prettier | `7daf52eaa21350924c6ad5a72c614cc887edd34e` | MIT |
| airbnb/enzyme | `61e1b47c4bdc4509b2ac286c0d3ae3df172d26f0` | MIT |
| facebook/docusaurus | `a6c9d9316f02af063c25d68faa5e2ef0789d12ba` | MIT |

`pins2.txt` was written before any run. None of the four was in the development replay, the first holdout or the
reserved list. The selection rule is the first holdout's. It gives 366 pairs: 160 `js`, 87 `mjs`, 37 `cjs` and
82 `jsx`. No project file is in this repository.

| Count, both directions | Value |
|---|---|
| Pairs, runs | 366, 732 |
| Added, removed, changed entries | 168, 168, 460 |
| Native differences: added, removed, changed | 196, 196, 480 |
| Reported: added, removed, changed | 160, 160, 384 |
| Unknown: added, removed, changed | 33, 33, 92 |
| Disagreements | 10 |
| Changed entries confirmed by written context only | 22 |
| Round trip failures and silent bytes, `delta` and `treedelta` | 0 |
| `treedelta` answers that differ from `delta` | 0 |
| Runs where the native parser did not parse a side | 26 |
| Runs where the document withheld its symbols | 52 |

The unparsed runs are `.js` files: 24 in `docusaurus` and 2 in `prettier`. All 52 withheld runs are `prettier`
`.jsx`. Symbols in these 78 runs were not graded. Their round trip was.

The SHA-256 of the per-case results, concatenated in case name order, is
`d798f2ee8adbb9472987615b96bf6f0cc684c8ff82169bb2f2f22f028c4a1400`.

## One grader fault, repaired between two grades

The first grade of the second holdout had 12 disagreements. The grader built an entry's name as `owner.name`. The
owner is the file's package, so the name matched no native declaration. Two effects followed. A changed entry that
differs only in context read as unconfirmed, which gave 2 disagreements in `prettier-mjs-007`. The false added and
false removed checks never ran, in either holdout. The grader now uses the entry's name. The reader and the binary
did not change. Both holdouts were graded again. The false added and false removed checks found nothing.

## First holdout, now development data

The first grade of the first holdout was a FAIL with 4 disagreements in 726 runs. The reader did not list two
shapes of member assignment.

| Case | Declaration the reader did not list | Change |
|---|---|---|
| `ava-cjs-015` | `module.exports = <arrow function>` | the assignment is replaced by a bound function |
| `yargs-js-033` | `process.stderr.hasColors = <arrow function>` | the assignment is added |

| Project | Pinned commit | Licence |
|---|---|---|
| fastify/fastify | `683453c4734ec0e15e11de66d1ce659a232a9776` | MIT |
| yargs/yargs | `c2304a432bc70fd5391c99e46b352dcd7423d6e4` | MIT |
| react-dates/react-dates | `b7bad38dcff024d374ee98f972b55b3de9e61289` | MIT |
| avajs/ava | `7ca1ded24e6bc67c9ad6d83977e3c2385443c917` | MIT |

The pins were written before any run. Per project and per extension (`js`, `mjs`, `cjs`, `jsx`): walk the
first-parent commits from the pin, newest first, without merges. Take each modified file in path order. Stop at 40
pairs. This gives 363 pairs: 160 `js`, 83 `mjs`, 80 `cjs` and 40 `jsx`.

| Count, both directions | First grade | After the repair |
|---|---|---|
| Added, removed, changed entries | 90, 90, 304 | 90, 90, 304 |
| Native differences: added, removed, changed | 118, 118, 566 | 118, 118, 566 |
| Reported: added, removed, changed | 78, 78, 286 | 78, 78, 286 |
| Unknown: added, removed, changed | 38, 38, 280 | 40, 40, 280 |
| Disagreements | 4 | 0 |
| Round trip failures and silent bytes | 0 | 0 |
| Runs where the native parser did not parse a side | 46 | 46 |

The reader now lists both shapes. An anonymous `module.exports` value is named `default`. A longer member path is
named by its last property. These symbols have no fingerprint, so the four old cases are now unknown, not
reported.

The first grade's per-case SHA-256 is `844cc2e795296f2bac44cdd85e4bbe9c7682381678e13858973010d5fafcd39f`, with a
grader of SHA-256 `033647fe5c135615cbc7bea8bf869c84c7afbbd46f0821e98af971cdda5a2717`. The second grade's is
`3368f50bc7a5a1706558f90f986f726974607d1a7679379c39c453fcde660aaf`.

## Method

`holdout.js` is in `calibration/oracles/lang-library/lp2-29`, SHA-256
`837395e0f6aad428b86a7d7e10332d5404fac0a81905f276a51a3832b3d9023f`. It forms its own declaration list with acorn
8.18.0 as shipped in Node 24.21.0, and with the TypeScript 5.9.3 parser for `.jsx`. The list holds the module level
functions, classes, variable bindings, class members, and member assignments of a function or class. A declaration
the reader never lists is a miss. A declaration the reader lists and cannot compare is unknown.

Each pair ran `delta` and `treedelta -symbols` in both directions. Checks per run:

- Each entry is a native node. A changed entry differs in native tokens or written context.
- An added or removed entry has no declaration of that name and category on the other side.
- Each native difference is an entry, or a listed symbol that could not be compared.
- Carried, entry and residue spans cover each side once and rebuild it byte for byte.
- `treedelta` gives the same entries, residuals, carried spans and residue as `delta`.
- The reverse run swaps added and removed.

## One repair before the grade

`treedelta` gave no JavaScript document for a `.jsx` file, so its bytes were not named. A test on hand-written
input showed this before any project was run. `JavaScriptTreeDelta` now takes `.jsx`.

## Development replay

The replay on express and chalk (300 pairs, both directions, 0 disagreements, 0 silent bytes) is filed beside the
holdout script as `development.md` and `replay.js`. Its symbol list came from the reader under test. It ran before
the member assignment repair and was not run again.

## Gate

`go test ./pkg/lang/view -run TestJavaScriptDeltaReplaysStoredRecord` replays
`pkg/lang/view/testdata/delta/lp2-29/record.json`, which is hand-written.

## Limits

- Declarations inside blocks or functions are not in the native list. Their bytes are in the enclosing span.
- An anonymous default export has no name and is not in the native list.
- Unknown symbols are counted on the document, not named there.
- The new member assignment symbols have no fingerprint. `delta` does not compare them.
