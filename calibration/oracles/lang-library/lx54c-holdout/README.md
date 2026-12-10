# T45-R5 Python fingerprint holdout instrument

This instrument qualifies the published LX-54c reader. The native
parser and scanner interpretation, authored-depth B6 mutation, reader and
delivered Go grader are unchanged. The parameterized driver verifies exact
tools, gets source from immutable Git blobs and exposes a native-only dry
entry. The probe fixture is synthetic and the full qualification inputs are
the previously public development selections. The implementation lane has
not accessed a held checkout.

## Runtime

The matching runtime is a separate transfer archive for Darwin arm64. Unpack
it in an operator scratch workspace. Keep the runtime and receipts outside
the tracked tree. It
has the original CPython executable and framework, the OpenSSL library used
by its hash module, and the original Ruff executable and wheel. It needs no
installation or Homebrew prefix mutation. The launcher pins the bundled
stdlib, frameworks and libraries, and disables system and user site packages.
Keep the release environment on a compatible Darwin arm64 host. The transfer
has been tested from a separate path on Darwin arm64. On another OS or
architecture an allocator must supply a compatible exact environment.

From the transfer directory, run:

```sh
shasum -a 256 -c files.sha256
./python.sh verify-layout.py
./ruff --version
```

The layout check asserts that the loaded Python framework and libcrypto
actually come from the transfer. The instrument validates SHA-256 of the
executable, ast.py, tokenize.py, token.py and Ruff before opening the manifest.
It refuses a different version or digest. The wheel digest is in the
transfer's manifest. No tool bytes are fetched by the driver.

## Pin and dry preflight

Supply a private JSON manifest with `{"subjects":[{"root":"relative-or-absolute-checkout","commit":"exact-40-hex-peeled-commit"}]}`.
The root is relative to the manifest's directory when not absolute. Each
checkout must already point at the registered exact commit. The driver does
not fetch, select, alter, execute or publish subjects. It selects all regular
tracked `.py` Git blobs, including tests, and reads pinned blob bytes
regardless of working-tree files. It checks identities before any case runs.
Preserve the prior independent pin record and manifest SHA-256 in custody.

After the instrument ACK, run the following with `oracle_dir` set to this
source directory, `runtime` set to the extracted transfer and
`operator_workspace` set to the private scratch workspace.

```sh
"$runtime/python.sh" "$oracle_dir/holdout.py" \
  --manifest "$operator_workspace/operator-pins.json" \
  --ruff "$runtime/ruff" \
  --receipt "$operator_workspace/preflight.json"
```

With no `--emit`, all five native bars run. Stdout is empty, no cases are
exported, and no executable for the product reader is needed. The receipt
contains aggregate counts, numeric subject slots, the manifest digest,
tools and seed. It contains no root, commit, filename, source or symbol.
Share aggregate counts and refusal classes only.

Original source and invalid-filename refusals remain in the tracked
population. The instrument bounds their possibly eligible declarations by
one plus the number of physical line breaks and semicolons, including
those inside trivia. Every eligible declaration starts a distinct
statement, so this deliberately overcounts. For each mutated bar, a
transformed refusal discards all cases from the affected file for that
bar. Unpaired B2 identities similarly exclude the transformed file and
retain counts for both sides.

Report per-bar exclusions and the union of distinct files across the
campaign. The upper share is the number of known eligible declarations
in that union plus the original refusal bound, divided by all known
eligible declarations plus that same bound. This is an upper bound
because adding unknown eligible declarations to both terms cannot
decrease the share. The campaign proves the two-percent rule only if the
upper bound clears it with all five bars measured and a positive
denominator. A dry run still writes the aggregate if the rule is
unproved. The emit entry requires a matching full dry receipt with a
proven bound. Mutation sites that produce no edit remain separate.
Bad pins, missing blobs, tool identity failure and formatter signals
are operational errors.

## One independent campaign after dry

Keep the sealed pins, exact tools, figure minima, authored-depth controls and
seed fixed after preflight. The runner retains the development selection
targets of 80, 55 and 80 edits per shape for B3, B5 and B6, respectively.
Compare T43a/T45 attained floors with the aggregate receipt. B2 needs 300
equal-stream changed spans, and changed streams are still graded. The other
bars report the 30-per-shape floor. The pooled floors remain 300, 200, 300
and 300 for B3, B5, B6 and B8. A shape short of its floor is emitted with its
actual count. The driver supplies no product verdict. Record eligibility
uncertainty and apply the two-percent exclusion rule without calling unknown
coverage zero.

Build the delivered `grade.go` from a checkout of the exact approved
reader, then run each enabled bar once. Keep per-case output inside the
operator workspace. `pipefail` is required so a case-generator failure
cannot become an empty passing grader run.

```sh
# Run this build from the approved reader checkout.
go build -o "$operator_workspace/grader" "$oracle_dir/grade.go"

# Run once after a successful native preflight.
set -e -o pipefail
for bar in B2 B3 B5 B6 B8; do
  "$runtime/python.sh" "$oracle_dir/holdout.py" \
    --manifest "$operator_workspace/operator-pins.json" --ruff "$runtime/ruff" \
    --preflight "$operator_workspace/preflight.json" \
    --emit "$bar" --receipt "$operator_workspace/$bar.native.json" |
    "$operator_workspace/grader" >"$operator_workspace/$bar.grade" \
      2>"$operator_workspace/$bar.private.log"
done
```

Check both directions, including any product span or value mismatch and
extra exact B8 spans in grader stderr. Exit 0 alone does not grade a bar.
Relay the aggregate outcome only. No fix is made against a held outcome.

## Focused validation

Run `python3 -B test_holdout.py` from this directory. These tests exercise
synthetic inputs and require no transferred runtime. The approved runtime
is required for a native preflight or to generate comparison cases.

The census event hook emits a source event even when a selected file has
zero bytes and no eligible declarations. The public synthetic control keeps
such a tracked source in the preflight and verifies its empty event payload.
