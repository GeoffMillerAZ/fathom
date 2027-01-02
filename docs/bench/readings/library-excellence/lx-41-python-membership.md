# Python project membership and edge counts

LX-41 Python verdict: PARTIAL

A Python unit is a source project. Its name comes from the nearest
`pyproject.toml` with a static `[project]` name, normalized as in
`uv workspace list`. A closer manifest stops the search even when
unreadable or unnamed. The label does not say which imports resolve or
which files a wheel contains.

## Reading

Use the [three deps-python pins](../../../../calibration/oracles/deps-python/pins.json).
The population is every regular tracked `.py` and `pyproject.toml` on
those revisions. No subject code runs. For each directory containing
Python files, uv 0.11.19 listed a single project and its directory.
The test compares the project keys, directories and complete member lists.
At `bb6a2c71b` none of the six projects appeared.

| Subject | Files | Source directories | Projects | Across | Internal | Unresolved |
|---|---:|---:|---:|---:|---:|---:|
| FastAPI | 1175 | 172 | 1 | 0 | 3695 | 162 |
| Flask | 83 | 21 | 4 | 29 | 387 | 311 |
| attrs | 56 | 6 | 1 | 0 | 231 | 72 |
| Total | 1314 | 199 | 6 | 29 | 4313 | 545 |

| Measure | Agree | Total |
|---|---:|---:|
| Project directories whose members agree | 6 | 6 |

All 1,314 assignments agreed. The three example projects in Flask are
separate units. Their imports into Flask account for all 29 cross-project
edges. The count includes implied initializers. The comparator regroups
`fathom-lang deps` by the uv assignments and checks direction, kind, edge
count and distinct source file count against `rollup`. For each root it
also checks transitive dependents, completeness and incomplete unit counts.
Flask has three known dependents. The answer remains incomplete because
all four units have unresolved imports.

| Flask dependent | Imports into Flask | Source files |
|---|---:|---:|
| flask-example-celery | 4 | 2 |
| flaskr | 20 | 5 |
| js-example | 5 | 3 |

These checks cover the grouping and arithmetic. They do not independently
prove resolution. No Python edge in the selection
had a written external version. No distribution was inferred from an import.

## Replay

Place Git repositories containing the pinned commits under `$REPOS/fastapi`,
`$REPOS/flask` and `$REPOS/attrs`. Set `$CLI` to the standalone binary.
The oracle projects Git blobs to a fresh directory. It invokes uv offline
without a build, install or Python download.

```sh
dir=calibration/oracles/lang-library/lx41
python3 -B "$dir/test_python_units.py"
python3 -IB "$dir/python_units.py" "$REPOS" "$CLI"
```

Seven controls reject wrong membership, reversed edges, missing unknowns,
changed edge or source counts, a missing dependent and false completeness. Separate Go tests cover a manifest with no
usable name, duplicate names, a symlink boundary, a virtual environment,
the shared read budget and a Go embed target. An unseen importer can be
outside a named project. A skipped source or subtree therefore stops a
complete Python reverse answer.

## Limits

This reading covers static project identity on the three pins. It does
not grade multi-member uv workspaces, dynamic metadata, setup scripts,
installed environments or wheels. Unknown membership keeps a reason on a
file unit. The dependency grade remains partial. LX-41 remains open.
