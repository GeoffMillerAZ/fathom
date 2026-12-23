# LP2-64a: align against native declarations

Verdict: Go, Python and the added project meet the bar. Python has 4 of 180 files read unknown, against at most 9.

## Method

`calibration/oracles/lang-library/lp2-64a/record.py` walks the merges of the pinned heads in `pins.json`, newest first.
It keeps files both sides changed from one merge base, at most 4 per merge and 60 per project, at most 400,000 bytes a side.
`TestAlignAgreesWithNativeDeclarations` compares `change.AlignFile` with `go/ast`, and with `oracle.py` on Python's `ast`.
Replay with `FATHOM_LP2_64A_ORACLE` set to the folder `record.py` filled. Without it only the hand written triples run.
A declaration is a package level Go name, or a Python function, class, method or module level assigned name.
A blank Go var or const binds nothing, so its lines are a gap. A field is part of its type or class.
Nothing inside a Python function is a declaration. Definitions with one qualified name are one declaration.
Changed on both counts `both` and `removed_changed`, not `same`.

## The rule changed after a first reading

In the first reading a repeated address read unknown. Now the definitions of one address pair as one group.
The Python sample changed too. The first one was flask, click, werkzeug and requests.
click and werkzeug are held for a later proof, so celery replaced them. scrapy is the added project.
So the two Python results are not over the same files.

| First reading | Go | Python |
|---|---|---|
| Files | 174 | 240 |
| Files read unknown | 0 | 93 |
| Natively changed declarations | 1345 | 2094 |
| Changed on both sides | 62 | 108 |
| Declarations in files read, agreeing | 13912 of 13912 | 5042 of 5047 |

## The chained assignment repair

A second reading on these pins had 11 of 180 Python files unknown and 8442 of 8442 declarations agreeing.
7 of them held a chained assignment, and the Python extractor emits only its first name.
`AlignFile` now adds the later names itself. The extractor is unchanged.
A chain with a target that is not a name, outside functions and classes, still reads unknown.

## Result

Go is prometheus, nats-server, cobra and etcd. Python is flask, requests and celery. scrapy is counted alone.

| | Go | Python | scrapy (added) |
|---|---|---|---|
| Files | 174 | 180 | 60 |
| Files read unknown | 0 | 4 | 0 |
| Natively changed declarations | 1345 | 914 | 308 |
| Changed on both sides | 62 | 60 | 18 |
| Declarations in files read, agreeing | 13912 of 13912 | 8810 of 8810 | 2244 of 2244 |
| Gap entries | 12609 | 2483 | 599 |
| Format only marks | 86 | 53 | 5 |

Changed counts are over all files, read or not.

## The unknown files

4 files of celery have syntax errors on every side.
