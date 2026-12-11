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
