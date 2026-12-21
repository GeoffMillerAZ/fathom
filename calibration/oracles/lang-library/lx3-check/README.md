# LX-3 syntax replay

Run from the repository root. Use an ignored scratch directory outside the
module for tool configuration and build caches.

## Enroll the sources

Run `python3 calibration/oracles/lang-library/lx3-check/prepare.py --repo "$PWD" --pins "$PINS"`
with PyYAML to fetch the immutable subject trees in `calibration/corpus.d/<dialect>.yaml`.
The driver refuses a clone whose pinned branch does not match the manifest.
Git sparse-checkout check-rules evaluates the enrolled sparse paths and
preserves directory boundaries. C, C++ and Rust use only their first pin
for door controls.

The driver keeps the golden and four fixed-rank paths within the first pin's eligible scope for each dialect.
It admits up to 256 pinned files per measured dialect by rank across the
eligible declared paths and adds three authored Helm templates. Each edit
class uses up to two distinct sites. The selection uses a fixed seed and
source shape only.

## Prepare the parsers

Use the exact versions in the [reading](../../../../docs/bench/readings/library-excellence/lx-3-check.md).
The [oracle registry](../../README.md) links pins and installation
procedures for the native tools. Use the checksum-pinned
OpenTofu, kubectl, Kustomize, Helm and Compose binaries. Use JavaParser
Core 3.28.2 with the JDK and checksum in the JavaParser oracle's README.
Build the small Roslyn adapter from a scratch copy of `roslyn/`.

Install the workflow parser with
`npm --prefix <scratch>/actions install --ignore-scripts @actions/workflow-parser@0.3.61`,
and the TypeScript compiler with
`npm --prefix <scratch>/typescript install --ignore-scripts typescript@5.5.2`.
Install cfn-lint 1.52.1 in an isolated Python 3.13 environment. Python's
`ast.parse` also runs under CPython 3.13. The JavaScript check calls Node
26.10.0 without running source. The authored extension and closest package.json
choose the grammar. When the package leaves its type unspecified, Node performs
its own syntax detection under a package with no declared type.

The CLI calls use the respective syntax or local decode paths. Compose
configuration reads stdin and the scratch project directory with
interpolation and environment-file resolution disabled. Helm only
loads chart metadata. Kustomize reads YAML from stdin through `cfg grep`.
Kubectl decodes locally. The replay never renders a workload or applies
resources.

## Run the replay

```sh
python3 calibration/oracles/lang-library/lx3-check/build_raw_door.py \
  --repo "$PWD" --scratch "$SCRATCH/raw" --out "$SCRATCH/lx3-raw"
python3 calibration/oracles/lang-library/lx3-check/replay.py \
  --repo "$PWD" --pins "$PINS" --scratch "$SCRATCH/replay" \
  --door "$SCRATCH/lx3-raw" --frozen-dockerfile "$FROZEN_CASES" --frozen-sha256 "$FROZEN_SHA256" $FROZEN_DIALECTS --tofu "$TOFU" \
  --actions "$ACTIONS_TOOLS" --compose "$COMPOSE" --kubectl "$KUBECTL" \
  --helm "$HELM" --kustomize "$KUSTOMIZE" --python "$PYTHON313" \
  --cfn-python "$CFN_PYTHON" --java "$JAVA" --javaparser "$JAVAPARSER_JAR" \
  --roslyn "$ROSLYN_DLL" --dotnet "$DOTNET" --js-node "$NODE2610" --typescript "$TYPESCRIPT_TOOLS"
```

`build_raw_door.py` links the calibration adapter against the tree under test
with one change, applied through a Go build overlay: the capability table
never withholds syntax findings, so the raw reader counts every diagnostic
the tree's parsers produce and serializes positions. The cells therefore move
with the tree. Go 1.27.4 builds the adapter and supplies the Go native oracle.
The published runner contains no mode to bypass withholding. A targeted
TypeScript compiler assertion produces an ungraded case and remains in
the uncovered count. A text-based native tool must emit a recognized parser
diagnostic to count an unsuccessful exit as rejection. Other unsuccessful
exits are recorded ungraded in the uncovered count. A graded dialect whose
tool flag is missing stops the replay. An invalid batch reply leaves its chunk
ungraded and the replay continues.

The driver emits per-dialect counts to stdout and writes `cases.json`
under the supplied scratch directory. The case file contains no source
bytes or parser messages. A mutation without a lexical site is recorded
as inapplicable. Keep the raw case file and check its SHA-256 against the
published receipt. A batch adapter whose reply cannot be decoded, whatever
the decoder raises (a recursion limit included), records every case of that
chunk as ungraded with its reason in `native_problem`, and the replay goes on.
A batch tool that exits unsuccessfully still stops it.

The replay runs exactly the binaries the flags name and never looks one up on
`PATH`. `--js-node` is the Node for JavaScript, TypeScript and GitHub Actions,
and `--dotnet` is the dotnet for C#. Both must be absolute paths to
executables. A graded dialect whose flags are absent is an error. A copied
dialect needs none.

The BuildKit adapter is not part of this replay. The Dockerfile cell keeps the
native grades the earlier delivery published: `--frozen-dockerfile` names that
delivery's `cases.json`, and the replay copies each Dockerfile case's grade by
identity (dialect, origin, source path, path, mutation) after checking its input digest. A missing,
duplicated or changed identity stops the replay. A replay that includes Dockerfile
without the flag stops. A host that lacks the pinned tool for another dialect
names it with `--frozen-dialect` (repeatable, `FROZEN_DIALECTS` above) and
copies that dialect's grades the same way. Omit its tool flag then. The reading
records which dialects were copied.

`verify_projection.py` replays the frozen input hashes against the exact raw
runner and compares `extract` and `extract -rows` bytes on each accepted
original with no syntax diagnostics and each accepted original of both
withheld dialects. On a withheld dialect (LX-53b N-D2) it removes
`syntax_error_count` from both sides first and requires the rest to be
byte-identical, no file to list a position, and the candidate's count to be
the admitted count: the raw door's count for a withheld dialect the
tree-sitter door reads (TypeScript with TSX, and Dockerfile), zero for any
other withheld dialect, and a zero count printed as none. Pass the supported
baseline and candidate CLI binaries with `--base-cli`, `--candidate-cli` and
an ignored `--wire-tree`. Two baselines:

- The extract baseline, `--base-cli`, runs only `extract`, so the historical
  baseline built at `ed488fdbe`, which has no `check` verb, still runs.
- The check baseline, `--check-base-cli`, is optional. Give an exact build of
  `8a2ec2e08`, the commit LX-53b step 1 starts from. On a withheld dialect the
  candidate's `check -strict` bytes must then equal the baseline's. Without
  it the verifier requires only that the candidate's `check` withholds every
  finding.
Before reading inputs, the verifier checks the aggregate against the digest in
the published reading and compares any per-dialect shard with its aggregate
partition. It regenerates the whole published table from the full receipt (the
population line, the header and one row per dialect in name order) and
compares it byte for byte with the committed text between the two marker
lines `<!-- lx3-syntax-table:begin -->` and `<!-- lx3-syntax-table:end -->`.
No count is read out of the reading. A changed digit, a removed row, a row
appended with or without its leading pipe, and a table row or population
line outside the markers each fail. It also regenerates the committed
compact grade projection for byte comparison and checks both published
digests. The projection groups three
characters per case: original or mutant, native grade, and raw observation.
An unavailable mutation uses `---`. The capability generator recomputes
its coverage from the compact case grades and renders and compares the same table.

The verifier checks the candidate's dispatched observations after withholding
on each applicable original and mutant, including the total count, capped
positions, grammar kinds and expected tokens. Each file sits alone in its
directory, because the check decides from the file alone. The raw door
reports, for each input, whether the file's reading changes when its
ancestors hold the markers the door's classifier reads (its dialect, skip
reason or syntax verdict differs, or the door notes empty siblings). The
verifier requires `check_state:"unobserved"`, `checked:false`, reason
`needs-tree-context`, advisory and incomplete, with no count or position,
for exactly those files and the ordinary projection for every other. A tree
file read as observed, or an ordinary file read as unobserved, fails.
Specify `--check-tree` with the raw and candidate binaries to run this
projection by itself.

`--frozen-sha256` is the digest of the file given to `--frozen-dockerfile`, which the
reading publishes. A different file stops the replay. `--frozen-dialect` without
`--frozen-dockerfile`, and a tool flag for a dialect it names, are errors. Each copied case
carries `native_source:"frozen"` in the full receipt, and the verifier requires the reading to name
the measured and copied dialects exactly as those marks do.

## Python later population (LX-3x)

The independent operator runs this instrument after the embedding and
instrument reviews. It draws 256 tracked regular Python files outside
`vendor` and `node_modules`. It has no golden or fixed controls in that
draw. The four legacy controls stay in the historical replay. The later
instrument records its own native grades under CPython 3.13.17.

The reviewed preregistration contains a machine record with the following
keys. All SHA-256 values are lowercase hexadecimal. Use absolute scratch
paths for the run and its artifacts.

| Field | Value |
| --- | --- |
| `schema_version`, `mode` | 1 and `later`, `rehearsal` or `extension-rehearsal` |
| `scope`, `seed`, `originals` | `tracked-python-outside-vendor-and-node_modules`, 14013687105548239571 for later or 2815093755226662103 for either rehearsal, 256 |
| `exercise` | [10, 100]. For the extension rehearsal the reviewed minimums exercise an actual shortfall. |
| `run_directory` | Canonical absolute scratch directory, common to preparation and every phase. |
| `planned_counts` | Counts expected for `accepted_originals` and `rejected_mutants`. The fixed bars are 200 and 500 respectively. |
| `pins_sha256`, `reserve_sha256` | Seals of two ordered JSON arrays of objects with `directory`, `url` and `sha`. The active prefix starts at three, or one for the extension rehearsal. |
| `selection` | The later draw's public `commitment_sha256` and 32-byte `architect_value`, encoded as hex. Null for either rehearsal. |
| `scripts` | Digests keyed by `later_population.py`, `prepare.py`, `replay.py`, `receipt_counts.py` and `verify_projection.py`. |
| `controls_sha256`, `diagnostics_sha256` | Committed `later-controls.json` and the canonical `native_controls` object the rehearsal files. The second field may be null in rehearsal. |
| `native`, `node`, `tree_host_sha256` | Native `version`, `exe_sha256` and `grader_sha256`; Node `version` (v26.12.0), `exe_sha256`; tree host script seal. |
| `stock`, `patched` | Each holds `commit`, `exe_sha256` and `raw_sha256`. Stock is the embedding commit's first parent. Build the ordinary `main.go` product door in each clean checkout. |
| `door_diff_sha256` | Exact `git diff --no-ext-diff --no-renames --full-index --binary STOCK PATCHED -- pkg/lang internal/extractor calibration/oracles/lang-library/lx3-check` bytes. |

Use an artifacts JSON object naming six files, `native`, `node`,
`stock_exe`, `stock_blob`, `patched_exe` and `patched_blob`. Build each product executable from its clean source
checkout with `go build -trimpath -buildvcs=true -o "$ARTIFACT" ./calibration/oracles/lang-library/lx3-check`.
The two blob files are gzip WASMs. The instrument checks the raw digest against both
the preregistration and the door commit's lock.

1. Run `prepare.py later` with `--prereg`, `--prereg-sha`, `--pins`,
   `--reserve`, `--repos`, `--run` and `--projects`. It fetches only the
   admitted project prefix. In later mode, pass the filed rehearsal
   `--diagnostics` to this and each of the following phases.
2. Run `later_population.py stock` with the same common inputs, plus
   `--repo` and `--artifacts`. The controls default to `later-controls.json`. It writes sources, stock readings
   and native truth under `stock-N` and prints the reading's digest. Its
   `diagnostics.json` holds both exact control errors and is sealed in the stock reading.
3. Run `exercise` with the common inputs and `--stock-sha`. File its digest
   and both counts. On `extend`, add the next project and repeat 1–3 with
   `--previous-stock-sha` and `--previous-exercise-sha` on each phase.
   Stop on `stop`. The extension rehearsal ends here.
4. After the foreman files the passing exercise, run `patched` with the
   stock options and `--stock-sha` and `--exercise-sha`. Keep the first
   nonempty response even when the run fails. Only an empty attempt may
   retry with a named `--previous-fault`. File the completed patched ledger
   SHA-256 before opening counts.
5. Run `count` with the common inputs, `--stock-sha`, `--exercise-sha` and
   `--filed` naming the external JSON record with
   `preregistration_sha256` and `patched_ledger_sha256`. It reads the filed
   ledger and writes the full cases, compact v2 receipt, population binding and grade with
   case-level losses. There is no second parser read for this step.

For a census, set `originals` to `"all"`. Preparation verifies the local
pinned clones and stock reads their objects offline. An authorized census
can add `withheld_sha256`, the SHA-256 of a JSON array of distinct original
source digests. Pass that file as `--withheld` in prepare and every population
phase. Omit both when the list is empty.

Stock grades and observes the full population before applying the sealed list.
The stock record binds each omitted original to its number of removed cases.
Every listed original stays in tree scope. The grade and compact receipt carry
the withheld file and case totals. An ungraded or unobserved stock refusal
files a private `refused-stock-*.json` beside the stock staging folder.

The rehearsal records both exact diagnostic messages and their coordinates.
If either message is generic or both messages match, bring the two filed
diagnostics to the architect before a later draw. The control exception
only excuses the stock-versus-patch loss comparison. Every case remains
in the raw grade.

Inspect the v2 publication offline with `verify_projection.py later` and
`--reading`, `--compact`, `--ledger`, `--cases` and `--binding`. The binding
is the compact receipt's `population` object adjudicated in the reading.
The published receipt parser refuses rehearsal mode. The Python table stays
under the publication hold until the later reading
is accepted. The legacy receipt schema and verifier invocation are unchanged.

Verify the legacy draw with
`python3.13 -m unittest discover -s calibration/oracles/lang-library/lx3-check -p test_later_population.py`.
Set `LX3_FROZEN_RECEIPT`, `LX3_FROZEN_CLONES` and `LX3_FROZEN_INPUTS` to the
spent receipt, its local clone directory and archived source scratch.
The test uses Git objects already present and the original seed. It compares
ordered draw identities and the exact applicable bytes against the archive.

### F270 proving census

Use the same prepare, stock, exercise, patched and count commands with a
separate preregistration. The independent operator uses the foreman's
ordered pin and reserve seals. Keep the projects and the private
case-level receipts in operator custody.

| Preregistration field | F270 value |
| --- | --- |
| `census_policy`, `originals`, `scope` | `F270`, `all`, `F263-tracked-python` |
| `seed` | 12307612064284345438 for `later`, 15008264631512900108 for `rehearsal` |
| `pins_sha256`, `reserve_sha256` | Three initial pins and the ordered reserve. Rehearsal uses all four spent reserve pins. Extend from three to at most five active pins. |
| `stock`, `patched` | Separate door children of `c154e0d31` and `47a7e642`, with the exact executable and raw grammar digests. |
| `door_diff_sha256` | An object keyed by `stock` and `patched`. Each seal comes from `git diff --no-ext-diff --no-renames --full-index --binary PARENT COMMIT` over the full tree. |
| `scripts`, `counter_files` | Add `proving_census.py` to the script seals. Copy the reviewed F264-R7 executable, helper and host file seals from `proving_census.py`. |

The census reads tracked regular Python files outside `vendor`,
`node_modules`, `_vendor`, `vendored`, `externals` and `_distutils`.
Preparation uses local objects with lazy fetching disabled. Start with
`--projects 3` and advance one pin only after a filed short exercise.
The next stock phase processes the whole enlarged pool. Its batch
boundaries can differ, so a stop class can change between pools.

A clean stock stage writes one projection and an empty disposition.
A fault triggers one whole repeat with the same cases and batches. The
private `proof-stock-N` directory holds complete refusal projections and
the disposition. F275 sets apart a whole family when at least one
applicable case is unobserved, every unobserved reply is exactly the
typed module-memory stop with no skip, and every applicable door
summary matches across the two stages. Native grades are checked
separately. A missing reply, a stock refusal outside the rule, an
incomplete projection or an exclusion share above 1 percent stops the
run. Retain all projections. A further
stage requires an architect ruling. Report the count and byte sizes
without source identities. The historical first-256 comparison and
`--withheld` input apply only to the previous census route.

Before exercise, file the disposition digest from the stock reading.
Supply `--disposition-sha`, `--artifacts` and `--counter` pointing to the
reviewed F264-R7 counter directory. The exercise seals the counter
receipt alongside the pooled and per-form verdict. Both counts and
the patched door use only kept case rows. The tree hosts keep the full
scope. The grade reports the files and sizes set apart, counts and
denominators for both shares, and the unobserved cases, observed cases
removed and unavailable slots in the set. It reports how many of those
files entered the stock-clean tree comparison. The case denominator
includes every original and mutant slot before exclusion. Unavailable
slots earn no grade or credit. An unobserved patched case among the
kept cases counts as uncovered.

The rehearsal uses its separately filed spent order and seed. Its
known memory-limit family must be set apart in full by the two stock
stages. F275-R8 requires comparing each new ordered outcome array
by digest to both archived arrays before proceeding. A changed array
or disposition stops release. This spent rehearsal checks the code
and the route after disposition. File the patched ledger before
counting, as on the earlier routes.
