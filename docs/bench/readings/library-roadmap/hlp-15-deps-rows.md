HLP-15 verdict: PASS

# HLP-15: dependency row export, what the rows hold on the development pools

Measured at `bb30e20a8` plus the HLP-15 change, rerun after the rebase onto `0ce178089` with the same SHA (the dependency reader at that commit and `deps.Rows`). The measuring
test is `TestDepRowsCorpusReading` in `pkg/lang/view/deprows_corpus_test.go`, added with the row export. Toolchain
`go1.27.4`, `darwin/arm64`.

Aggregate SHA-256 of the printed JSON: `051a9710d263349f17f9d8f49b27b66a7e0a675f1c23e58f4207de21cf11e3b7` (two runs gave the same digest).

PASS means the HLP-15 proof tests pass and the lossless check below holds on every measured file. The proof tests
are `go test -race -count=1 ./pkg/lang/... ./cmd/fathom-lang`: the lossless test on the checked-in deps golden, the
testdata trees of the dependency reader and a mixed tree (Go, Python, TypeScript, Dockerfile, an unreadable file),
schema acceptance of every golden output and rejection of each invalid fixture, the drift guards over the JSON tags of
`deps.FileDeps`, `deps.Edge` and `deps.Unknown`, the published schema copies, a binary golden for `deps -rows` and
for each new `schema` name, byte equality of the plain `deps` and `deps -export` output with their goldens,
byte-equal output for equal input, exit 2 for `-rows` with `-export`, and the executed SQL recipe (cookbook recipe
8) in in-memory SQLite. There is no bar on the row counts.

## Rerun

```sh
FATHOM_LP8_CORPUS=<manifest.json> go test -race -count=1 -run TestDepRowsCorpusReading -v ./pkg/lang/view
```

The manifest, its pin checks and its selection rules are those of the HLP-1 and HLP-3 readings (the test shares
their loader). It skips when the variable is unset, so the gate never runs it.

## Corpus

The development pools of HLP-3: the COV-0 development pools for Python, JavaScript and TypeScript, and the three Go
subjects of COV-M3. Unlike HLP-3, a measured file is every selected file, because the dependency reader returns a
file entry for each input whether or not the extractor finds a symbol (Go has 1391 files here, HLP-3 measured
1386). Each file was read with `deps.New()` defaults (the Go reader is unmeasured and untrusted, so no Go file is
complete), exported with `deps.Rows`, rebuilt into the nested document from its rows alone, and the rebuilt bytes
compared with the nested bytes. No path was refused as input.

## Row counts per dialect

Header rows: one per export, not counted below.

| Dialect | Files | file | edge | unknown | Complete | Incomplete | Lossless | Lossy |
|---|---|---|---|---|---|---|---|---|
| go | 1391 | 1391 | 21244 | 24608 | 0 | 1391 | 1391 | 0 |
| javascript | 1508 | 1508 | 13816 | 5210 | 445 | 1063 | 1508 | 0 |
| python | 1314 | 1314 | 6334 | 4069 | 223 | 1091 | 1314 | 0 |
| typescript | 1224 | 1224 | 7219 | 3624 | 250 | 974 | 1224 | 0 |
| **total** | 5437 | 5437 | 48613 | 37511 | 918 | 4519 | 5437 | 0 |

## Row counts per subject

| Subject | Files | file | edge | unknown | Complete | Incomplete | Lossless | Lossy |
|---|---|---|---|---|---|---|---|---|
| cli | 737 | 737 | 10391 | 11182 | 0 | 737 | 737 | 0 |
| cobra | 36 | 36 | 583 | 457 | 0 | 36 | 36 | 0 |
| prometheus | 618 | 618 | 10270 | 12969 | 0 | 618 | 618 | 0 |
| eslint | 389 | 389 | 2614 | 213 | 302 | 87 | 389 | 0 |
| openlayers | 373 | 373 | 6250 | 1094 | 143 | 230 | 373 | 0 |
| webpack | 746 | 746 | 4952 | 3903 | 0 | 746 | 746 | 0 |
| attrs | 56 | 56 | 449 | 401 | 4 | 52 | 56 | 0 |
| fastapi | 1175 | 1175 | 4817 | 2789 | 216 | 959 | 1175 | 0 |
| flask | 83 | 83 | 1068 | 879 | 3 | 80 | 83 | 0 |
| fp-ts | 204 | 204 | 2213 | 933 | 0 | 204 | 204 | 0 |
| headlessui | 201 | 201 | 1187 | 427 | 0 | 201 | 201 | 0 |
| react-bootstrap | 233 | 233 | 1227 | 1113 | 0 | 233 | 233 | 0 |
| rxjs | 586 | 586 | 2592 | 1151 | 250 | 336 | 586 | 0 |

## Lossless result

5437 of 5437 files rebuilt to the same bytes as the nested document, and 0 did not. Every edge and unknown row is
a copy of a value in the file's arrays, and the file row is the file's fields except the two arrays, so nothing is derived. The corpus has no JSON file, so no measured file carried `complete_kinds` (a list, copied whole): `TestRowsLossless` and `TestDepsSchemasCompleteKinds` prove it, not this measurement.

## What it means for a consumer

- Most files are not complete: 4519 of 5437 (83 percent). A query that reads "no edge row" as "no dependency" is
  wrong for them, and is wrong for every Go file today. The file row carries `complete`, `measured` and `trusted`
  so the query can refuse. Cookbook recipe 8 shows it.
- A corpus file costs about 8.9 edge rows and 6.9 unknown rows on average, plus one file row, so a consumer can size
  a SQLite or DuckDB load from `deps` output it already has.
- Recipe 8 keeps its own DDL: the `fathom-lang rows` SQL kit covers only extract rows (version 2), and the deps rows are version 1 with their own header.
- A new field of `deps.FileDeps` other than the two arrays needs a `deps.FileRow` field and a copy in `deps.Rows`
  (`complete_kinds` was added this way). The row guards and the schema guard fail until both schemas carry it.
- Not measured: load or query time in any database, rows for dialects outside the corpus, and whether the row
  shape serves a consumer better than the nested document. The row shape and the schemas are provisional.
