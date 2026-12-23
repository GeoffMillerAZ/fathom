# LP2-63c: the `exported` predicate of bisect

Date: 2026-12-23. Predicate: `exported`, for Go and Python.

## Method

The projects are cobra, logrus and chi for Go, and flask, requests and attrs for Python. Their commits are in `calibration/oracles/lang-library/lp2-63c/subjects.json`. In each project the histories are the 8 source files that the most first-parent commits touched, among those present at the pin. Tests, docs and examples are left out. A step is one such commit.

The native readers are `go/ast` (`main.go`) and CPython 3.13 `ast` (`native.py`). Every name of every step is graded, so no name is chosen. `record.py` runs `bisect` on the original files and compares each flip by name, direction and both step numbers. It records a skeleton of each version that holds only declared names. `TestExportedFlipsAgreeWithNativeHistory` replays the skeletons offline.

## Result

| Measure | Bar, per language | Go | Python |
|---|---|---|---|
| projects | 3 | 3 | 3 |
| histories | | 24 | 24 |
| steps | 1,000 | 1,241 | 1,317 |
| native flips | 40 | 601 | 501 |
| appeared | 10 | 454 | 259 |
| went away | 10 | 147 | 242 |
| native flips not reported | 0 | 0 | 0 |
| other flips reported | 0 | 0 | 0 |
| flips that are windows | at most 0.10 | 0 | 0 |

## What changed after the first run

Go agreed on the first run. Python did not: 64 native flips were missed and 47 others were reported.

The predicate changed in three ways. It names an annotated class attribute after its class, because the reader leaves it bare. It reads an annotation with no value in a class as a declaration, and not an instance attribute. It declares every plain name that an assignment binds outside a function, read from the syntax tree. The reader leaves out list, nested, starred and most later chain targets.

The Python oracle rule changed in two ways. A nested class is named by its own name, as its address is. An annotation with no value counts only as a direct statement of a module or class body.

## Choices the row did not state

- A Go method or field is public only when its type name is exported too. LP2-40 reads the name alone.
- A literal `+=` on `__all__` is unknown, as the row says. LP2-40 reads it as literal.
- A name that a file only imports is not in its surface, even when `__all__` lists it.
- A flip carries `note: name-not-followed`.

## Not proven

- Interface methods, fields of nested Go structs and Python instance attributes are not names.
- A name bound by `for`, `with`, `del`, `global` or `:=` is not a declaration.
- No history has a window, so only the unit tests show one. An unreadable step with no flip around it does not count.
- The projects are small libraries. The files were chosen for heavy change, so the counts do not say how often a public name changes.
- The offline test reads skeletons, so it does not show that other content leaves the answers unchanged. The run of `record.py` does.
