# LP2-51c: claim sets against SQLite's three-valued logic

**Result: the bar is met.**

## Setup

- Oracle: `AND`, `OR` and `NOT` of SQLite with NULL as unknown, from modernc.org/sqlite, used in tests only.
- Test: `TestClaimSetsAgreeWithSQLite` in `pkg/lang/claim`. It runs offline with a fixed seed.
- Documents are generated, then read by `ParseClaimSet` and `EvaluateClaimSet`. Each leaf is an `imports` claim whose answer the generator sets through the file it hands over.
- A set that was not read whole is written to SQLite as one more NULL member.
- A document with an empty set is graded by the rule that all over an empty set holds, and is left out of the counts.

## Numbers

| Clause | Bar | Read |
|---|---|---|
| Counted documents, depth two to five | 10,000 | 10,000 (depth 2: 2574, 3: 2483, 4: 2508, 5: 2435) |
| Answer yes | 2,000 or more | 3429 |
| Answer no | 2,000 or more | 3814 |
| Answer unknown | 2,000 or more | 2757 |
| With `all` | 1,000 or more | 4678 |
| With `any` | 1,000 or more | 4229 |
| With `not` | 1,000 or more | 4751 |
| With `forall` | 1,000 or more | 4532 |
| With an incomplete set | 1,000 or more | 1625 |
| Answers that differ from SQLite | 0 | 0 |
| Deciding sets that do not give the answer alone | 0 | 0 |
| Deciding sets with a leaf that can be left out | 0 | 0 |

288 more documents had an empty set. Each agreed and had a deciding set that holds.

## Limits

- The bar reads the connectives and the deciding leaves. The leaf answers are those of `cite` (LP2-79, LP2-51a).
- The deciding set of an `unknown` answer is always empty, because unknown needs no leaf.
- The walk that reads a set from a tree has its own test, `TestCiteClaimSetReadsSetsWhole`. It is not measured on a corpus. It skips `.git` and does not ask git which tracked files are absent outside a sparse checkout.
