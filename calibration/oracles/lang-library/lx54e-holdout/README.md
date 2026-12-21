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
and B6 use the development seeds, mutation rules and per-shape targets.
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
the receipt was written. Each bar reports a verdict for each of the
eight shapes. An issue fails its one shape; an issue without one exact
shape fails all eight. A pooled shortfall, a preflight cap, the resource
refusal guard, or fewer than 30 graded declarations for a shape makes it
inconclusive. Function and method also need 30 bodyless declarations.
The pooled minima remain 300 equal changed-span pairs per applicable B2
region, 300 B3 pairs, 200 B5 pairs, 300 B6 pairs, and 300 B8 nodes.
The campaign writes the H-D4 cell verdict. The LX-53c side entry is
withheld under T101: `preflight.json`, `campaign-result.json` and
`regrade-result.json` carry `{"state":"withheld","reason":"T101"}`, with
no LX-53c figure and no LX-53c verdict. An operational stop keeps it: the
stop result's `.bars.b8` holds only that entry, since B8 is graded last.
A campaign stop keeps the earlier bars as graded; a regrade stop writes no
other bar. The dry stage still freezes the
native ambient variable sites in the sealed plan, so the B8 frozen
population binding is unchanged. The side entry never changes the LX-54e
verdict.

Whole-file withholds and the two refusal classes are reported separately.
Grammar refusal is the pinned probe's verdict. A resource refusal is
accepted only for the exact 64 MiB grammar-module memory-limit reason on
both transports, and the pooled share may not exceed 1% of selected files.
Other incomplete outcomes, skips and deadline outcomes are issues.

The native dry stage applies each selected dialect's binary, oversize and
generated/minified header rules without invoking the product. It counts
original skips by reason and excludes them from every offered bar. Format
and mutation variants are screened separately. Predicted skips become
frozen B8 probes with no offered declarations. The campaign checks their
outcomes in both transports and grades unexpected product skips even when
a file offers zero declarations.

The campaign also writes in-process and worker extract rows as mode-0600
JSONL files in the operator's private directory. They are custody inputs
for H-D4 identity regrades and are never included in a public bundle. To
regrade a spent cohort at a later approved pin, use `regrade` with the
prior private directory and the exact repaired shape list. The command
checks the old input digests, replays both transports, verifies the
whole-output identity exception, and reports carried PASS shapes only
when the earlier and current regrades both PASS.

The private case sources, manifests, output rows and issue findings stay
with the operator. Held outcomes do not initiate reader changes. H-D9
states LX-53c as withheld until its own instrument exists. LX-53b is read
after a completed campaign by the separately bound side tool; without that
tool's completed side row, LX-53b is withheld.
The side tool's `--population-count <absolute-evidence-jsonl>` mode prints
one integer using the same base-row population predicate; it does not query
the reader or open a plan.

The aggregate result carries issue counts. A B8 incomplete outcome also
gets a private record with the sealed filename, bar, expected status and
bounded transport outcomes. Raw reader errors and source bytes stay out
of this record. `t56-controls.cjs` exercises threshold and attribution
controls on authored cases.
`real-reader-controls.cjs <reader> <scratch>` runs the real product reader on
fixture files and reads its output through the instrument's own native helpers
and B8 grading path, with exact offered and graded counts, no issue, and the
LX-53c side withheld. It fails when the reader is missing or not executable.
`stop-controls.cjs <runtime> <scratch>` runs dry, run and regrade on a
synthetic subject with a controlled reader that exits 2 at its first B8
call. The campaign stop and the regrade stop each carry the withheld LX-53c
entry at `.bars.b8.lx53c` and no B8 figure, and the campaign stop keeps the
earlier bars as graded.
`write-controls.cjs <runtime> <scratch> [instrument-dir]` checks the dry
stage's counted writes (F194). Under a 1,024-byte file size limit
(`ulimit -f 1`), the plan writer and the pair spool write taken from
`holdout.cjs` must end with an error: no digest, no receipt. With
`flip-preload.cjs` loaded through `--require`, one byte of the closed plan
is flipped before the read-back, and the dry stage must stop with no
receipt and no spool removed. Given an earlier instrument dir, it fails
where that instrument's writers return normally on a short write.

## The plan's frame and reader

`plan-reader.cjs` holds the one frame definition the dry stage writes and every
stage reads: the top-level keys, the bar keys and the `cappedShapes` keys in the
writer's order, no white space, no escaped key and one final line feed. A plan
that differs at that level, repeats a key in `inputDigests`, `nativeFacts` or
`cappedShapes`, or whose `nativeFacts` keys are not the `inputDigests` keys in
order, is refused before campaign-started. Nothing deeper is checked. The first
pass hashes the plan, checks the frame and parses each element once; later reads
of bars, base and native facts check the raw SHA-256 of each range before any
value is used, and stop with the stage and section named when a range changed.
Captures are read once. Findings and captures go to private spools (mode 0600).
No string holds a whole section, so the plan's size meets no string limit.
`reader-controls.cjs <runtime> <scratch> <earlier-instrument-dir> [c1]` checks
parse parity at several read sizes, frame strictness against the earlier
grader, writer bytes, and the stop on a changed range or capture, each with a
leg that must fail. `parity-controls.cjs <runtime> <scratch>
<earlier-instrument-dir> <reader>` compares every output of a synthetic
campaign, regrade and carry with the earlier instrument's, byte for byte, and
the refused-partner case of span grading. `change-preload.cjs` is the control
that changes a file after its first complete read.
