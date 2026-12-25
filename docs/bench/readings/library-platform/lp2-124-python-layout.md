# LP2-124: a Python project's declared layout

`TestPythonDeclaredRootProjects` reads every tracked `.py` file of three public projects at pinned
commits. It asks CPython 3.15.2 `importlib.machinery.PathFinder` about each answer, with `src` and
the project root as the search path. No project code runs.

| Repository | Commit |
|---|---|
| pallets/flask | 49943b5a9441 |
| psf/requests | 76dfda3dbbe3 |
| psf/black | 8a737e727ac5 |

```
FATHOM_DEP_PYTHON_ROOT=<folder of checkouts> go test ./pkg/lang/deps -run TestPythonDeclaredRootProjects -v
```

| Repository | Imports probed | `outside-tree` | Wrong arcs or `outside-tree` |
|---|---:|---:|---:|
| flask | 465 | 323 | 0 |
| requests | 278 | 206 | 0 |
| black | 563 | 474 | 0 |

## Own-module imports

These are the imports of a project's own modules that read `missing-config` with `pyproject.toml`
hidden.

| Stop that is left | flask | requests | black |
|---|---:|---:|---:|
| none | 15 | 5 | 37 |
| parent initializer | 197 | 92 | 82 |
| from-list | 33 | 2 | 25 |
| parent initializer and from-list | 12 | 10 | 0 |
| layout: a nested project imports the outer name | 29 | 0 | 0 |
| layout: the file's own folder also supplies the name | 1 | 0 | 0 |
| layout: the name is below a module file | 0 | 1 | 0 |
| total | 287 | 110 | 144 |

- Share with no stop: 57 of 541 (0.105).
- Share with no layout stop: 510 of 541 (0.943).

**Departure from the ruling.** The ruling allows two causes for a stop that is left. 31 stops have
a layout cause instead. The test fails on any stop outside the two checks and these three cases.
A stop carries `from-list` too where the import is a from-list.

- 29 are in flask's example projects, which import `flask`. Each has its own `pyproject.toml`, and
  its own `src`, where there is one, does not hold `flask`. The celery example declares `src`.
- 1 is in a test folder that holds its own `flask.py`.
- 1 names a module below `requests.packages`, which is a file and not a folder.

"Parent initializer" means the stop clears when every folder under `src` has an empty
`__init__.py`. This covers initializer text and a folder that has none, such as `flask/sansio`.

The seeded test `TestPythonDeclaredRoot` reads 400 layouts and 5600 imports. 461 have no stop.
It found no wrong arc and no wrong `outside-tree`.
