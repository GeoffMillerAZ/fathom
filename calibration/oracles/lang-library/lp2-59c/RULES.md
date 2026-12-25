# LP2-59c label rules

Written before any run of `envjoin` on a subject. `digests.txt` records the digest of this file and of the sheet.

## Projects

A public repository under MIT, MIT-0, BSD or Apache-2.0, with manifests and code in one tree and at least two services of its own.
LP2-59b did not grade it and it is not on the reserved list of the run. All such projects of one candidate list are taken, pinned in `subjects.json`.
The list was made from memory of public service repositories. It is not a random sample.

## Sheet

`sheet.py` with `writers.rb` makes the sheet from the sources and does not use the engine. Columns are
repository, commit, kind, key, writer path, line, reader path, line, label. No value is written.

- A writer is a named entry of an `env` list or of a Compose `environment`, or a Dockerfile `ENV`.
- A reader is a literal environment read of the usual Go, Python, JavaScript and TypeScript forms.
- `pair` rows: every writer with every reader of the same key. At most 3 pairs for one key of one project,
  taken in the order of the SHA-256 of the row.
- `written` rows: a written key with no reader row. `read` rows: a read key with no writer row.

## Labels

- `pair` is `yes` when the writer's service or image runs the program that holds the reader, else `no`.
  The source directories of each service are in `units.tsv`, filled from the build settings and Dockerfiles.
  A shared directory belongs to every service whose image copies it. A writer or reader with no unit is `no`
  unless the hit is read and found to configure it.
  A test file (`_test.go`, `.test.`, `test_*.py`, `*_test.py`, under `test/` or `tests/`) or a `seed-` script is not the
  program of a service. A Go unit holds its directories and every package of the module they import.
- `written` is `yes` when a search of the whole tree for the key text finds no code that reads it, else `no`.
  Settings libraries, shell scripts and other languages count as code. Any whole-word mention in a code file makes
  the label `no` without judging whether it is a read, so `yes` is sound and `no` can be too strict against the verb.
- `read` is `yes` when no manifest of the tree writes the key, else `no`.

## Grade

A verb answer is compared with the sheet row of the same project, key, paths and lines. Answers with no row are counted
and reported, and are not labelled after the run.
