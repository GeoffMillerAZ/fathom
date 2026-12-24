LP2-45d verdict: PASS

# LP2-45d: same-body renames on seeded and real history

Date: 2026-12-24. No false `renamed` on the seeded cases or on the history read.

## Seeded

`TestRenamesAgreeWithNativeTokenRecount` in `pkg/lang/view` makes the cases from a fixed seed.
It recounts Go with `go/ast` and `go/scanner` and Python with CPython `ast` and `tokenize`.

| Language | Renames | Found | Decoys | False |
|---|---|---|---|---|
| Go | 200 | 200 | 100 | 0 |
| Python | 200 | 200 | 100 | 0 |

The decoys are one changed token, a copy that stays, a second equal body and a short body.
`TestTraceRenamedSymbolsNestedAndFormatted` covers another outer function and f-strings.
`TestTraceRenamedSymbolsReasons` covers recursion, a missing source and a move decided first.

## Real history

Subjects and pins are in `calibration/oracles/lang-library/lp2-45d/subjects.json`.
The rule is the newest 3000 first-parent commits of each pin, or all of them when there are fewer.
That is 2424 (cli), 3000 (prometheus), 3000 (fastapi), 2267 (flask) and 1787 (attrs).

1. The recount proposed 237 pairs from modified files: a name gone and a name new with equal body and signature tokens.
2. An AI agent, not a person, compared both texts of the 155 pairs with 20 body tokens or more. All differ only in the declared name and in comments or blank lines, and all 155 were confirmed. The other 82 are under the floor and are not labelled.
3. The labels were frozen before fathom read any history (SHA-256 `edc5141f97ee1e1de31b0ab7d8f5cacffb579df253780adbd4a793125f01860f`).
4. An in-process sweep traced every listed commit over its modified files. Reading fewer files can add a rename and does not hide one.
5. `fathom-lang treedelta -symbols -git` then read the whole trees of 141 commits: every commit with a proposed pair or a swept rename. `record.json.gz` holds its pairs.

The first run of step 5 gave no pair at all.
The harness passed `commit^1`, which `-git` does not resolve, so both sides were refused.
It now passes the hash and stops on a refused side.
The first sweep took about 22 minutes, which is over the 20 minute limit for one measurement. It saves each commit.

A review then found that a nested Python function could be renamed across two outer functions.
It also found that a call inside an f-string that reuses its own quote was not counted.
Both are fixed. The Python subjects were swept again and step 5 ran again.
The Go rows of the sweep were kept, because neither fix can add a Go rename.
The pairs did not change.

fathom named 142 pairs and all are renames. 139 of them are frozen labels.
The other 3 were confirmed by hand after the run (`labels-after.json`).
The recount leaves separator tokens out, so it put them at 18 or 19 tokens, just under the floor.
5 of the 139 are nested Python functions. fathom names them without the outer function and the recount names them with it.

## Recall

139 of 155 labelled pairs were found.

| Subject | Labelled | Found | Under the floor, not labelled |
|---|---|---|---|
| cli | 43 | 42 | 23 |
| prometheus | 56 | 52 | 29 |
| fastapi | 14 | 14 | 10 |
| flask | 19 | 8 | 11 |
| attrs | 23 | 23 | 9 |

The 16 misses read unknown:

- 11 `unread-file`, all in flask. Some Python file of the tree was not read in full, and moves are decided first.
- 5 `names-itself`, 4 in prometheus and 1 in cli. The declaration also uses its old or new name for something else.

A rename that also changes the body or the signature is not proposed, so this recall does not count it.

## Limits

- The floor and the self-name rule read the file's own tokens. A call that reaches the function through a string is not seen.
- fathom names a nested Python function without its outer function. The trace compares the declarations around it as part of its owner, so a renamed outer function leaves the inner one unknown.
