LP2-239 verdict: MISS

# LP2-239: Python attribute names

Date: 2026-12-25. Parent binary: the commit this row starts from. CPython 3.15.2 `ast`.

Missed: 22 of 10810 class attributes have the right `Owner.name` on a different line than CPython `ast`. The other marks are met: 3393 attributes with an annotation and a value, 0 missing, 0 bare, no other key changed.

## Corpus

Whole projects, every tracked `.py` and `.pyi` file, no sample.

| project | tag | commit | files |
| --- | --- | --- | --- |
| pydantic/pydantic | v2.11.7 | 5f033e46c54fea1b59b6894d6527daf49475e690 | 266 |
| fastapi/fastapi | 0.116.1 | 313723494be79d4b24ccaa60e4f6d1f96c150fed | 1129 |
| litestar-org/litestar | v2.17.0 | 130914406220b2a63b27ca2c9bb496092a76e484 | 1151 |

## Method

The native side takes every `Assign` and `AnnAssign` name in a class body, also under `if`, `try`, `with` and loops, not inside a function or nested class. It keeps the first per class and name, and skips a name an earlier method or nested class defines. The expected symbol is the class name, a dot and the attribute name, on the statement's line. `outline -format json` is compared on name and line. The parent and new outlines are compared per file on every node field.

## Result

| project | class attributes | with annotation and value | missing | other line | bare | symbols renamed |
| --- | --- | --- | --- | --- | --- | --- |
| pydantic | 6257 | 1520 | 0 | 0 | 0 | 1508 |
| fastapi | 1974 | 968 | 0 | 0 | 0 | 968 |
| litestar | 2579 | 905 | 0 | 22 | 0 | 905 |
| total | 10810 | 3393 | 0 | 22 | 0 | 3381 |

The bar asks for at least 1,000 attributes with an annotation and a value. No file was unread, incomplete or unparsed.

No other key changed. Every difference from the parent is a bare name that became `Owner.name` with all other node fields equal, apart from the key that carries the name. No symbol was added or removed.

22 attributes of one litestar class are named on an earlier line than their class body statement. A method sets `self.name` above the annotation, and a member is named once, at its first definition in source order. None has a value. The parent reads them the same way. Meeting the line mark would move keys this row must leave alone, so it is written as a miss.

## Calls of a repeated attribute

The corpus run came before the repair that gives a dropped repeat's calls to the kept member. The repair changes calls only, not names or lines. The main test proves it.

## Not measured

Fingerprints, references and doc comments over the corpus. The outline comparison covers names, kinds, lines, signatures and doc spans. No project held a second definition of an annotated attribute in one class, so that drop is proven only by the main test.
