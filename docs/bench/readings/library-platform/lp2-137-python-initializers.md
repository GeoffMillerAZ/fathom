# LP2-137: initializer names instead of substrings

Result: a miss. No wrong file arc, and at least 40 seeded path changes stay uncertain. The 0.80 bar
is not met: 1263 of 8338 imports (0.15) that the substring check alone stopped no longer stop for
it. On the two projects added for the second run it is 288 of 3373 (0.09).

## First run

On seven projects 725 of 4965 imports (0.15) no longer stopped. The rules were then narrowed:

1. `sys.path` does not count. `importlib` looks a child up on the `__path__` of its parent.
2. `importlib` does not count through `import_module`, `reload`, `metadata` or `resources`.
3. `setattr` is judged by its first argument, as `getattr` is.
4. `globals` as a module name is no use of the builtin.

A seed that moves a child cancels its rule.

## Projects added for the second run

Named and pinned before either was fetched or run: scrapy/scrapy at 5a327c210739 and celery/celery
at e24fb61da5c4.

## Seeded initializers

`TestPythonInitializerNamesAgreeWithFindSpec` imports each seeded package in a fresh interpreter
(CPython 3.15.2) and asks `importlib.util.find_spec` for its child. Each moving seed runs twice,
plain and inside an `if` block.

| Initializers | Seeds | `find_spec` | Reader |
|---|---:|---|---|
| change the path | 44 | moved | 44 uncertain |
| change the path and are missed | 2 | moved | 2 certain |
| hold a watched name and change nothing | 23 | unchanged | 23 certain |

Every seed of the first run that moved a child still reads uncertain. None of them used only
`sys.path`.

## What the seeds say about the four rules

1. `sys.path` holds. No seed that only changes it moved a child.
2. `importlib` is cancelled and counts whatever member is used. `m = import_module(__name__)`
   followed by `getattr(m, '__path__')` moves the child.
3. `setattr` is cancelled and counts everywhere. `import pkg as me` followed by
   `setattr(me, '__path__', [V])` moves the child, and the first argument is a plain name.
4. `globals` holds. Importing a submodule of that name also shadows the builtin in the package.

The two missed seeds:

- `import pkg as me`, then `getattr(me, '__path__')`. This is the `getattr` rule of the row, which
  has the same weakness that cancelled rules 2 and 3.
- `from . import mover`, where the imported module changes the path. This is the named limit of
  every import statement.

The census was run again after rule 2 was cancelled. Every count below is the same as with the
rule in place.

## Public projects

`TestPythonInitializerCensus` reads each project with the substring check, the name check and no
check. An import counts for the bar when the substring check stops it and no check does not.
`oracle.py` then imports each parent package in a fresh interpreter under `sandbox-exec` with no
network and no writes, and asks `find_spec` for the arcs of the imports that are not stopped. No
dependency was installed and nothing was built.

```
LP2137_PROJECT=<checkout> LP2137_OUT=<census.json> go test ./pkg/lang/deps -run 'TestPythonInitializerCensus$' -v
python3 -I calibration/oracles/lang-library/lp2-137/oracle.py <checkout> <census.json> <answers.jsonl>
```

Sample: at most 1200 `.py` files of a project, every k-th in path order. k is 3 for django and
pylint and 1 for the other projects of the first run. The rule was added when the django run did
not fit the time limit. Arcs are counted once per module name and target.

| Repository | Commit | Stopped by substrings alone | No longer stopped | Arcs agreed | Parent import failed | Wrong |
|---|---|---:|---:|---:|---:|---:|
| django/django | bb4be85f88aa | 344 | 279 | 178 | 243 | 0 |
| yt-dlp/yt-dlp | 525b8ebc637f | 3823 | 0 | 13 | 0 | 0 |
| tqdm/tqdm | 58cfdc637a73 | 0 | 0 | 21 | 0 | 0 |
| benoitc/gunicorn | 5ced50eedef4 | 446 | 446 | 68 | 0 | 0 |
| pylint-dev/pylint | efec6cf5d6ee | 296 | 250 | 35 | 41 | 0 |
| pyparsing/pyparsing | 0c614e2d8a1d | 56 | 0 | 16 | 0 | 0 |
| arrow-py/arrow | 2224255c4acc | 0 | 0 | 2 | 9 | 0 |
| scrapy/scrapy | 5a327c210739 | 2230 | 288 | 20 | 20 | 0 |
| celery/celery | e24fb61da5c4 | 1143 | 0 | 52 | 3 | 0 |

No import is newly stopped.

## What is left, by cause

Each stopped import is counted at the outermost initializer that stops it.

| Initializer | Imports | Cause |
|---|---:|---|
| `yt_dlp/__init__.py` | 3822 | `getattr(sys, ...)`, and `setattr` |
| `scrapy/__init__.py` | 1941 | `del sys` |
| `celery/__init__.py` | 1143 | `__path__` and `__package__` passed on, `__import__`, `locals`, `globals`, `getattr(sys, ...)` |
| `pyparsing/__init__.py` | 56 | `globals()`, `__package__` passed on |
| `django/core/management/__init__.py` | 36 | `__path__` read |
| `pylint/checkers/__init__.py`, `pylint/reporters/__init__.py` | 46 | `__path__` read |
| `django/middleware/__init__.py` | 10 | `getattr` with a first argument that is not a plain name |
| `django/db/models/fields/__init__.py` | 7 | `setattr`, and `getattr` with a first argument that is not a plain name |
| other django initializers | 12 | not listed |
| one test initializer of scrapy and one yt-dlp import | 2 | not listed |

`del sys` neither passes `sys` on nor binds it, so the row does not name it. The reader counts it
as a use it cannot classify. It was found on a held-out project, so the rule was not changed after
the result. Freeing it would not meet the bar.

## Names counted beyond the row

`vars` (judged as `getattr`), `locals`, `__builtins__`, `declare_namespace`, `meta_path`,
`path_hooks`, `path_importer_cache`, the `__dict__`, `__getattr__` and `__getattribute__` members
of `sys`, a name with a non-ASCII letter, an `exec` statement, a coding line other than UTF-8 or
ASCII, a lone carriage return and a NUL byte.

## Not proven

- The arcs under parents that failed to import.
- A path change made by a module that the initializer imports. Neither check reads it.
- A path change through `getattr` or `vars` on another name that holds the package.
