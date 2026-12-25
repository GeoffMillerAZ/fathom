# LP2-177: tables of TOML files

Read on 2026-12-25. Oracle: `calibration/oracles/lang-library/lp2-177/oracle.py`, which reads with Python 3.15.2 `tomllib`.

Rule: every tracked `.toml` file of each clone, in path order, with no sample. A table is equal when its name, first line and last line are equal. The oracle also parses the lines of each table alone and compares them with that table's direct keys.

| Project | Commit | Files compared | tomllib tables | Equal | Differ alone |
|---|---|---|---|---|---|
| bevyengine/bevy | e715d2d183c4a01b0d105338288f6facd53ae6e8 | 114 | 1,536 | 1,536 | 0 |
| rust-lang/cargo | 64e6e5bc50d9a2a6f93436bba4e16e6e9bc8ed80 | 684 | 2,075 | 2,075 | 0 |
| astral-sh/ruff | c43b2afd786a3169a2dae50238f41932bfa81474 | 149 | 795 | 795 | 0 |

Total: 4,406 of 4,406 against a bar of 1,000.

Not compared: 2 files of the cargo repository, which both `tomllib` and the reader refuse.

This grades the table reader. After the merge with the reader's symbols, the last line of each of the 4,406 tables answers `found`: 2,791 name the table and 1,615 name a symbol of the reader.

To run it again, list the files, pipe the list to `python3 -I oracle.py ROOT` and run `go test ./pkg/lang/view -run TOMLTableCorpus -v` with `FATHOM_LP177_ROOT` and `FATHOM_LP177_ORACLE` set, one project at a time.
