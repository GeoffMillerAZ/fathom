# LP2-65b import evidence against the native listings

`main.go` runs `fathom-lang sbom` over the subjects in `subjects.json` and keeps
every package and file pair of the document. It then copies each checkout and
takes the same pairs from the ecosystem's own tool.

- Go: `go list -e -deps -test -json ./...` in each module, for darwin, linux and
  windows. `go/parser` gives the imports of each listed file. Each import joins
  to the module `go list` gives for it. The standard library and the main module
  are left out.
- npm: `npm ci --ignore-scripts` beside each lockfile, then `npm ls --json --all
  --long`. `lists.js` gives the module specifiers TypeScript's syntax tree holds,
  JSDoc import types included. Each one joins to the dependency of the owning
  package, or the hoisted one.

A file the native side did not read is not graded. `record.json.gz` is the
committed record and `TestImportEvidenceAgreesWithNativeListings` grades it.
Cargo is not read because LP2-49b does not admit it.

```sh
sh fetch.sh "$SCRATCH/checkouts"
npm install --prefix "$SCRATCH/ts" typescript@5.9.3
go build -o "$SCRATCH/fathom-lang" ../../../../cmd/fathom-lang
go run . -fathom-lang "$SCRATCH/fathom-lang" -checkouts "$SCRATCH/checkouts" \
  -scratch "$SCRATCH/work" -typescript "$SCRATCH/ts/node_modules/typescript"
(cd ../../../.. && LP2_65B_DOCS="$SCRATCH/work/docs" go test ./pkg/lang/export \
  -run TestWriteCycloneDXImportsPassedValidator -count=1)
python3 -I validate.py "$SCRATCH/work/docs"
```

`$SCRATCH/checkouts` and `$SCRATCH/work` are empty before the run. The validator
needs `jsonschema` 4.26.0.
