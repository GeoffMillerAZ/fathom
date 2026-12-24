# LP2-50a: Python test conservation in review

Measured 2026-12-23. `readPythonTestConservation` against `pytest --collect-only` for tests and CPython `ast` and `tokenize` for skips, assertions and bodies.

## Corpus

847 commits of six projects. 385 are left out because pytest stopped before it collected, at a conftest or a config an old commit holds. 462 were read.

| Project | Pinned at | Sampled | Stopped | Files that failed to collect |
|---|---|---|---|---|
| pypa/packaging | `51b50e70b51e` | 108 | 0 | 40 |
| python-attrs/attrs | `71bcb936281a` | 150 | 13 | 33 |
| marshmallow-code/marshmallow | `91094c2c2ce0` | 150 | 101 | 0 |
| pallets/flask | `49943b5a9441` | 150 | 125 | 0 |
| pallets/jinja | `b09c8735acaa` | 139 | 116 | 27 |
| hynek/structlog | `3403c4e52671` | 150 | 30 | 3 |

A commit is sampled when its diff of the test files removes a line with `def test` or `assert`, or adds one with `skip` or `xfail`. Each project is read newest first, up to 150 such commits. A file that failed to collect on either side is not scored.

## Agreement

Each commit is read forward and in reverse. Counts are tests.

| Class | Forward agree | Reverse agree | Extra | Missed | Precision | Recall |
|---|---|---|---|---|---|---|
| removed | 436 | 1158 | 0 | 0 | 1.000 | 1.000 |
| added skips | 18 | 57 | 0 | 0 | 1.000 | 1.000 |
| lost assertions | 66 | 84 | 0 | 0 | 1.000 | 1.000 |
| moved or renamed | 360 | 363 | 0 | 0 | 1.000 | 1.000 |

With the reverse reading held to half of each count, the counts are 872 removed, 36 added skips, 132 lost assertions and 720 moved or renamed. The bar is 60, 30, 60 and 60. No moved test reads removed.

`calibration/oracles/lang-library/lp2-50a/truth.tsv` holds one line per read commit with a digest of pytest's lists in each direction. The corpus test requires every digest to match, which is stricter than the bar. The full lists stay in `DIR/records.jsonl`.

## Reproducing

```
python3 -I calibration/oracles/lang-library/lp2-50a/record.py corpus DIR
FATHOM_LP250A_CORPUS=DIR go test ./pkg/lang/view -run TestPythonTestConservationAgreesWithPytest -v -parallel 3 -timeout 19m
```

Without the variable the test reads only `pkg/lang/view/testdata/pytests`, whose truth the same script records from pytest.

## Limits

- After the corpus was first scored, the reader gained `skip-unread` and the corpus was scored again. The four lists did not change. Two faults found in the first scoring were in the recorder.
- A test inherited from a class in another file is not listed. Removing or rebasing its class reads `base-unread`. So does any change to a class holding test methods in a changed file, when that file is not a test file or pytest does not collect the class there. The reading does not say whether another file inherits it.
- A skip mark bound to a name in another file is not counted. A test that gains such a decorator or mark reads `skip-unread`. So does one that gains a star-imported name, or a decorator function of its file that holds a skip or calls an unread name. Decorators of `pytest`, `unittest`, `mock`, `hypothesis` and `functools` are taken as read.
- The corpus was not scored again after the last two rules. They add only `unknown` entries, which the four classes do not count.
- `testpaths`, `norecursedirs`, `collect_ignore` and collection hooks are not read.
- No project of the corpus sets its own collection rules, so `collection-rules` is proven by unit test only.
