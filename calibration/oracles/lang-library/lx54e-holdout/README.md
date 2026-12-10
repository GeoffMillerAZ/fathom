# T46 TypeScript fingerprint holdout instrument

The operator supplies the registered commits and local checkouts. The dry
step reads pristine Git blobs and freezes the native inputs and expected
outcomes before any fathom-lang process runs. The separate run step reads
only those sealed inputs and grades one campaign. The implementation lane
qualifies the instrument on development and synthetic data.

## Runtime

Use the separate Darwin arm64 runtime transfer. It contains the original
Node v24.21.0 executable, its non-system libraries, TypeScript 6.0.3,
Prettier 3.6.2 and the pinned TypeScript grammar probe. Extract the
transfer outside the product tree and verify its checksums.

```sh
(cd "$runtime" && shasum -a 256 -c files.sha256)
"$runtime/node.sh" --version
```

The Node executable SHA-256 is
`4cc6e0762050bb4922c4564da3902b738d202e6b353e91c08ed1f82ac039de98`.
It equals the executable digest recorded with the development tools.
The original development runner recorded v24.21.0, and the relocated
runtime reproduces the exact r2 development receipts. The transfer
preserves the executable bytes and resolves its non-system libraries
from the transfer. The driver verifies the signed-off file inventory,
the launched Node identity and both oracle versions before reading pins.
The transferred artifact requires the compatible Darwin arm64 environment.
The driver performs no runtime installation or network reads.

## Private native preflight

The manifest contains `{"subjects":[{"root":"relative-or-absolute-checkout","commit":"exact-40-hex-peeled-commit"}]}`.
Roots are relative to the manifest. Each checkout's HEAD must match its
registered commit. The optional `pathSHA256` is an independently recorded
selection digest that the driver checks against the frozen selection.

The selection is every tracked non-declaration `.ts`, `.mts` and
`.cts` path outside any `node_modules` directory. Paths are sorted
by Git bytes and hashed with NUL separators. Invalid UTF-8 paths and
non-regular tracked entries are explicit refusals. The byte selection
and expected comparison cases are private to the operator.

Set `oracle` to this directory and choose a new private scratch directory.

```sh
"$runtime/node.sh" "$oracle/holdout.cjs" dry \
  --runtime "$runtime" --manifest "$operator_pins" --private "$private"
```

Dry mode writes `preflight.json` with aggregate counts and the plan
digest, and `private-plan.json` with the subject selection digests,
candidate inputs, and expected outcomes. It needs no product reader.
Record the plan digest from `preflight.json` in the independent
custody record before running the reader. The seal covers every source
copy and comparison label. Preserve the private directory and manifest.

B2 expands spaces after native commas outside templates and invokes
Prettier with the TypeScript parser and original filename. It grades
each region independently, including every changed stream pair. B3, B5
and B6 use the development seeds and mutation rules. The native sampler
first reserves 30 distinct bodyless declarations where viable and
then fills each shape and mode allotment. It redistributes shortages
from the same population until it fills the pooled allotment or
exhausts eligible edits. Preflight reports the reserved subgroup,
unfilled allotments and redistributed counts separately.
B3 also freezes every paired enclosing declaration and sibling for a
nested edit, and a fixed class-owner context control. Supplemental pairs
affect the grade and stay outside the seeded sample floors. B5 and B6
require the same native tree and token stream after mutation.
B8 counts every eligible native node and uses exact byte offsets and
UTF-8 line and column coordinates. The pinned grammar probe identifies
file-wide refusals and split-keyword scopes before the product run.
Each span fixes the native written name, its exact public spelling
including the method's written owner, and allowed symbol kinds. The
bare-CR, U+2028 and U+2029 controls and selected files are checked for
withheld nodes and values in both transports, including partial results.

For variable statements, the native plan offers declarations directly
under the program, and declarations directly in a namespace module block
only when the statement itself has an `export` modifier. Unexported
namespace variables are outside this instrument's eligible population.

## One independent reader campaign

Use the exact approved, clean, stamped fathom-lang binary after the
integration release. Supply the full approved reader commit and the
plan digest recorded in custody.

```sh
"$runtime/node.sh" "$oracle/holdout.cjs" run \
  --runtime "$runtime" --manifest "$operator_pins" --private "$private" \
  --reader "$approved_fathom_lang" --commit "$approved_commit" --seal "$recorded_seal"
```

The runner verifies the frozen inputs and reader stamp, then locks the
campaign directory before invocation. An attempted second run fails.
A stopped campaign leaves an operational receipt and remains consumed.
B8 compares both public transports inside the one frozen campaign.

The aggregate result lives in `campaign-result.json`. Exit zero means
the receipt was written. Each bar and shape reports its actual grade
and floor. The pooled minima are 300 equal changed-span pairs per
applicable B2 region, 300 B3 pairs, 200 B5 pairs, 300 B6 pairs, and 300
B8 nodes. Each applicable shape and the bodyless subgroup have a
30-record floor. Below a floor reads inconclusive. Missing, extra or
incorrect evidence is reported separately from an undersized pool.
The native-refused, grammar-accepted file and published value counts
remain separate. Share the aggregate receipts only. The private case
sources, manifests and findings stay with the operator. Held outcomes
do not initiate reader changes.

### Skip accounting and private B8 cases

The native dry stage applies the selected dialects' binary, oversize
and generated/minified header rules without invoking the product.
It counts original skips by reason and excludes them from every
offered bar. Format and mutation variants are screened separately.
Predicted skips become frozen B8 probes with no offered declarations.
The campaign checks their outcomes in both transports and grades
unexpected product skips even when a file offers zero declarations.

The aggregate result carries issue counts. A B8 incomplete outcome
also gets a private record with the sealed filename, bar, expected
status and bounded transport outcomes. Raw reader errors and source
bytes stay out of this record. Use `t56-controls.cjs` to exercise the
threshold and attribution controls on authored cases.
