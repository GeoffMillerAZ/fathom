LP2-53c verdict: MISS
Python: MISS. TypeScript: MISS. `receipt` admits neither and reads Go and Markdown only.

# LP2-53c: the receipt on Python and TypeScript

## Second reading, 2026-12-25

| Measure | Python | TypeScript | Bar |
|---|---|---|---|
| Projects | 3 | 3 | 3 |
| Commits | 150 | 150 | 100 |
| Natively changed declarations | 2318 | 1608 | 400 |
| Nested in a class | 1484 | 180 | 50 |
| Changed gaps | 1209 | 2028 | 60 |
| Decorated declarations | 564 | **6** | 15 |
| Overload signatures | **10** | 16 | 15 |
| Assigned arrow functions | none in the language | 56 | 15 |
| Full list reads `inside` | 145 | 140 | 135 |
| Full list reads `unknown` | 0 | 4 | |
| Full list reads `outside` | **5** | **6** | 0 |
| Commits that disagree with `git` or the native parser | **7** | **8** | 0 |
| One left off reads `inside` | 0 | 0 | 0 |
| One left off reads `outside` and names it | 146 of 146 | 133 of 133 | 0.90 |
| Lines `git` lists | 48925 | 55067 | |
| Listed lines in a region only by another alignment of equal cost | 22 | 0 | counted |
| Listed comment lines in leading trivia given to a declaration | 0 | 0 | counted |
| Listed comment lines in leading trivia left in a gap | 199 | 2455 | counted |

Every unknown is `segment-syntax-errors`.

### Subjects

The rule, written before any receipt run. Candidates are taken in a fixed order. The first
three in that order whose changed overload signatures, and for TypeScript also decorated
declarations and assigned arrows, reach 15 by the native lister alone are the subjects. The
sample is the newest 50 non-merge commits that change a file of the language.

- Python candidates: `redis/redis-py`, `PrefectHQ/prefect`, `agronholm/anyio`.
- TypeScript candidates: `vuejs/core`, `vitejs/vite`, `trpc/trpc`, `TanStack/query`,
  `honojs/hono`, `lit/lit`, `mikro-orm/mikro-orm`. The last two were added when the first five
  could not reach 15 decorators. This was before any receipt run.

The subjects and pins are in `subjects.json`. `redis-py`, `anyio`, `vuejs/core` and `query` are
under the MIT license, `prefect` under Apache-2.0 and `lit` under BSD-3-Clause.

The count made before the reading was too high. It counted 15 overload signatures in Python and
18 decorated declarations in TypeScript. The reading counts 10 and 6, because a declaration that
holds another one is graded as a gap and the count did not do that.

### Causes

The addresses were read by grading the disagreeing commits again. Nothing was repaired after
this reading.

Python, 7 commits:

- P1, native mapping, 4 commits of `redis-py`. A method assigns `self.x` where `x` is a property
  of the class. The lister counts a second declaration and so reads the method as a container.
  The reader does not.
- P2, native mapping, 3 commits of `redis-py`, one of them also in P1. Two local classes of one
  name in one file. The lister keeps one `self.x` for the name. The reader keeps one for each
  class. A two-function case confirms it.
- P3, receipt, 1 commit of `anyio`. A branch of three equal-named functions is removed and the
  next one takes its text. The receipt pairs the equal bytes and `git` does not. The listed
  lines are then in no region. The answer stays `inside`.

TypeScript, 8 commits:

- S1, `core`. The reader reads a constructor parameter as a property only with `public`,
  `private` or `protected`. A `readonly` one is missed.
- S2, `core`. A test inside a helper function is named by its own title. The lister joins it to
  the outer `describe`.
- S3, `query`. The reader does not list the names of a destructured variable. The lister does.
- S4, `lit`, 2 commits. In a named class expression, `const A = class B {}`, the reader names
  members without `B`.
- S5, `lit`, 3 commits, two `outside` and one with listed lines in no region. Not reduced.

The bar is also missed on the corpus: Python on overload signatures, TypeScript on decorators.

### T1: constructs the reader cannot parse

These files stay unknown.

- Python: a comment at column 0 between a decorator and its `def` (`pydantic`, first six).
- TypeScript: an interface property named `in` on its own line with no semicolon before it
  (`core`, 2 commits).
- TypeScript: a class field declared `override accessor` (`lit`, 2 commits).

## The first six projects, read again as development subjects

`python-attrs/attrs` `bc28ba9b`, `pydantic/pydantic` `dfee29ce`, `litestar-org/litestar`
`ea155a78`, `typeorm/typeorm` `a68efbac`, `nestjs/nest` `ae947f4d` and `colinhacks/zod`
`43ef1883`. After LP2-239 and the changes below, TypeScript reads 150 of 150 `inside` with no
disagreement. Python reads 149 `inside` and 1 `unknown` (T1). These figures are not a proof.
The last change to the pairing was checked on the tests and on one commit, not on all 300.

Repaired in the receipt:

- F4. Of two equal symbols, the receipt paired the first with the survivor, also when the first
  was the one removed. It now pairs equal regions along the file. Two tests in
  `receipt_test.go` hold this. Nothing was wrong in the reader.

Corrected in the native mapping:

- F2 and F3. The class body and `self.x` give one declaration, the first in the file. The lister
  had always taken the class body.
- T2 and T4. A test title is quoted with its quotes escaped.
- T3. A property with a computed or quoted name is no declaration.
- T4. A union, an intersection or a parenthesized type alias gives only its method signatures.
- T4. A method signature of any other type literal is a declaration under its own name.

T3 and T4 follow the reader's query rules. TypeScript itself declares those properties, so the
mapping now asks less of the reader than the compiler would.

## Method and departures

- The harness, the listers and the sample size are those of the first reading. The listers carry
  the corrections above. `FATHOM_RECEIPT_ADDRESSES` names a folder that keeps a record with
  addresses for a diagnosis.
- The TypeScript recording passed the 20 minute limit. The first start stopped at 20 minutes
  with 107 commits. A second start read the other 43 from the saved cases in 8 minutes.
- The record was not taken twice, so equal bytes on a second recording are not shown.
- The patch input form is not graded here.
- The Go record of LP2-53b was not taken again after the pairing change.

## First reading

Verdict MISS in both languages. Its records were replaced by the second reading.

### Result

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

### Causes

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

### Method

`TestReceiptAgreesWithGitAndNativeLanguages` in `pkg/lang/change` uses the LP2-53b harness.
The native listers are `natives.py` (CPython 3.15.2 `ast`) and `natives.cjs` (TypeScript
5.9.3) in `calibration/oracles/lang-library/lp2-53c/`. Their headers state the mapping from
native node to region. The mapping follows the reader's documented definition rules. It was
written from those rules and from hand-written probes before any corpus read. A comment or
blank line outside every native declaration belongs to the declaration only when the segment
view gives it to a region of that name. An assigned `lambda` counts as an arrow in Python.

The subjects are the six development subjects listed above. All six are under the MIT license. The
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

### Departures

- The recording passed the 20 minute limit for a measurement. Python took 4 minutes.
  TypeScript took about 30 minutes over four starts, each going on from the saved cases.
- During the TypeScript recording the harness line check was changed to look up regions by
  path. It gives the same result and runs faster. 26 cases were read before the change.
- The patch input form is not graded here. The row does not ask for it.

### Not proven

- The record was not taken twice, so equal bytes on a second recording are not shown.
- The causes F2, F3, F4, T2, T3 and T4 are not confirmed by a reduced case.
- The record holds counts and the kinds of disagreement per commit, not the addresses. The
  causes above were read from the addresses before they were dropped. Seeing them again needs
  a new recording and a change to `failureKinds`.
