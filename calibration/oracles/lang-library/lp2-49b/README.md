# LP2-49b package identity against the native tools

`main.go` runs `fathom-lang deps` over every tracked source file of the subjects
in `subjects.json`. It keeps one site per importing directory and package URL.
It copies each checkout and asks the ecosystem tool about the site's own package.

- Go: `go list -e -deps -test -json ./...` in the module of the file, for
  darwin, linux and windows. The answer is the module of the imported path in
  the package of the file.
- npm: `npm ci --ignore-scripts` beside the lockfile, then `npm ls --json --all
  --long`. Use the owner's listed dependency. A workspace link must
  resolve to its source directory. When the owner omits a dependency, walk
  from the importing directory toward the lockfile, checking each possible
  installation against the listing. A nearer unlisted install makes the
  site unread.
- Cargo: `cargo metadata --locked` beside the owning manifest. The answer is the
  dependency of that crate with the URL's name.

A site the tool did not read is `unread` and counts toward nothing. A package
the tool read that lists no such dependency is a disagreement.

`record.json.gz` is the committed native record. Read it with `gzip -dc`. Each
row holds a subject's reader target, version and URL beside one native answer,
the first position that has both and the count of sites that do.
`TestGradePackageIdentity` reads each target and version again, grades that URL
against the native answer and checks the reading.

```sh
go build -o "$SCRATCH/fathom-lang" ./cmd/fathom-lang
go build -o "$SCRATCH/lp2-49b" ./calibration/oracles/lang-library/lp2-49b
cd calibration/oracles/lang-library/lp2-49b
"$SCRATCH/lp2-49b" -fathom-lang "$SCRATCH/fathom-lang" \
  -checkouts "$SCRATCH/checkouts" -scratch "$SCRATCH/copies"
```

`$SCRATCH/checkouts` holds one Git checkout per subject, named for the subject,
at its revision. `$SCRATCH/copies` is empty before the run.

## Replay just the npm subjects

Use clean checkouts named by `subjects.json`, npm 11.19.0 on PATH and an
absolute path to the reader. This opt-in test copies the checkouts, runs
npm with lifecycle scripts disabled and prints the two npm rows with
unread counts by subject and reason. It leaves the original record intact.

```sh
FATHOM_LP249B_NPM_SUBJECTS=/absolute/path/to/checkouts \
FATHOM_LP249B_READER=/absolute/path/to/fathom-lang \
go test -race -count=1 -timeout 60m -v -run '^TestReplayNpmPackageIdentity$' ./calibration/oracles/lang-library/lp2-49b
```
