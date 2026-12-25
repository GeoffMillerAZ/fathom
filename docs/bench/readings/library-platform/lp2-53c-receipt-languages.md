LP2-53c verdict: MISS

# LP2-53c: the receipt on Python and TypeScript

## Result

Both languages miss the bar. `receipt` now reads a changed Python or TypeScript file as
unknown (`language-not-admitted`) unless the file is declared whole. Go and Markdown still
answer. No reader was repaired.

| Measure | Python | TypeScript | Bar |
|---|---|---|---|
| Projects | 3 | 3 | 3 |
| Commits | 150 | 150 | 100 |
| Natively changed declarations | 1283 | 1069 | 400 |
| Nested in a class | 668 | 303 | 50 |
| Changed gaps | 930 | 362 | 60 |
| Decorated declarations | 250 | 52 | 15 |
| Overload signatures | **3** | 15 | 15 |
| Assigned arrow functions | none in the language | 30 | 15 |
| Full list reads `inside` | **116** | **118** | 135 |
| Full list reads `unknown` | 1 | 25 | |
| Full list reads `outside` | **33** | **7** | 0 |
| Commits that disagree with `git` or the native parser | **33** | **9** | 0 |
| One left off reads `inside` | 0 | 0 | 0 |
| One left off reads `outside` and names it | 130 of 130 | 143 of 143 | 0.90 |
| Lines `git` lists | 33422 | 694542 | |
| Listed lines in a region only by another alignment of equal cost | 4 | 5 | counted |
| Listed comment lines in leading trivia given to a declaration | 0 | 130 | counted |
| Listed comment lines in leading trivia left in a gap | 66 | 70 | counted |

Every unknown is `segment-syntax-errors`.

## Causes

Python:

- F1. The symbol reader names an annotated class attribute that has a value without its class.
  `x: int = 1` in class `C` reads `x`, and `x = 1` reads `C.x`. This covers 132 of the 135
  declarations reported missing. It is most of the `outside` answers, and it is common in
  dataclasses and models.
- F2. The other 3 missing names are in one file of one project. They were not diagnosed.
- F3. In 3 commits a gap of one class reads changed and the native side does not declare it.
- F4. In 2 commits, lines `git` lists as removed are in no region. In the one read, whole
  functions were removed while functions of equal name and text remain in the file. This is
  the likely cause and it is not proven.
- F5. The three projects hold only 3 changed overload signatures. This is short on the corpus,
  not on the reader.

TypeScript:

- T1. In `zod`, 23 commits read unknown because the reader finds syntax errors in a file the
  TypeScript compiler parses.
- T2. Some disagreements are on test calls (`describe`, `it`, `test`), by title or by the gap
  of a titled call. They were not diagnosed.
- T3. Some are on members with a computed name, such as `[STATE]`, in a type or a class.
- T4. The rest were not diagnosed.

## Method

`TestReceiptAgreesWithGitAndNativeLanguages` in `pkg/lang/change` uses the LP2-53b harness.
The native listers are `natives.py` (CPython 3.15.2 `ast`) and `natives.cjs` (TypeScript
5.9.3) in `calibration/oracles/lang-library/lp2-53c/`. Their headers state the mapping from
native node to region. The mapping follows the reader's documented definition rules. It was
written from those rules and from hand-written probes before any corpus read. A comment or
blank line outside every native declaration belongs to the declaration only when the segment
view gives it to a region of that name. An assigned `lambda` counts as an arrow in Python.

Subjects and pins are in `subjects.json`. All six projects are under the MIT license. The
sample rule is the newest 50 non-merge commits that change a file of the language, from each
pinned revision. `.pyi` files are not read as Python. One declaration is left off each commit's
list, chosen by the commit digest. A commit with no changed declaration to leave off is not in
that share.

The sample size was set at 50 after a trial of one commit per project, from its run time. The
trial also showed a fault in the harness: it judged a name to be a container in the whole file
when one declaration of that name was. It was fixed before the recording. The mapping did not
change.

To record again, clone each subject under its name into one folder, install
`typescript@5.9.3` with scripts off and set `NODE_PATH` to it. Delete the record of the
language. Run the test with `FATHOM_RECEIPT_CLONES` set to the folder and
`FATHOM_RECEIPT_LANGUAGE` set to the language.

## Departures

- The recording passed the 20 minute limit for a measurement. Python took 4 minutes.
  TypeScript took about 30 minutes over four starts, each going on from the saved cases.
- During the TypeScript recording the harness line check was changed to look up regions by
  path. It gives the same result and runs faster. 26 cases were read before the change.
- The patch input form is not graded here. The row does not ask for it.

## Not proven

- The record was not taken twice, so equal bytes on a second recording are not shown.
- The causes F2, F3, F4, T2, T3 and T4 are not confirmed by a reduced case.
- The record holds counts and the kinds of disagreement per commit, not the addresses. The
  causes above were read from the addresses before they were dropped. Seeing them again needs
  a new recording and a change to `failureKinds`.
