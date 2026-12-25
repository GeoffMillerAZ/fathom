### Fixed

- `fathom-lang affected` adds to the superset the pytest files at or below the folder of each `conftest.py` that the superset holds. pytest loads that file without an import, so a test that only uses its fixtures was left out.
