# LX-74a Markdown section holdout instrument

These are the native preflight, reader adapter and grader used for
LX-74a. The pinned runtimes are Node v24.21.0 and CommonMark 0.31.2.
Validate the CommonMark tarball with `commonmark.sha256` before
installing it in scratch with lifecycle scripts disabled. Make the
local package visible to Node with `NODE_PATH`.

The independent operator keeps the registered manifest and all
per-file output in custody. A manifest record has `label`, the full
commit `sha` and the local Git `root`. Freeze an approved manifest
and perform native-only preflight.

```sh
python3.13 t53-operator-freeze.py MANIFEST CENSUS/frozen
node t53-eligibility.cjs CENSUS preregistration.json SUPPLY DRAWS
node t53-proof.cjs prepare CENSUS preregistration.json DRAWS MUTATIONS
```

The preflight draws only from native eligibility. Keep the frozen
source, selection and mutation digests with the dry receipt. Report
the measured supply and any fixed floor that remains short.

After the foreman releases the reader run, verify the exact product
source archive. Build the adapter from that archive outside any
checkout, or turn the version stamp off. To build a standalone
archive, copy `_adapter/t53-reader.go` to its ignored
`workspace/_lx74a_reader/main.go`, with the archive as module root.

```sh
GOWORK=off go build -buildvcs=false -o READER ./workspace/_lx74a_reader
```

Bind the binary digest to the verified archive and the adapter source.
Invoke the reader once with `-held`, feeding the frozen original
stream followed by the prepared mutations. Split the received stream
on its `case` field and run the independent grade once.

```sh
node t53-proof.cjs grade CENSUS - ORIGINAL_OUTPUT MUTATIONS MUTATION_OUTPUT PRIVATE_CASES
```

Relay the approved aggregates. The exclusive private case file
records each disagreement. The aggregate reports its digest and
count. The case file and the original input remain in custody.

Use the public controls to exercise the proof and skip grammar.

```sh
node --test t53-proof.test.cjs
node r7-controls.cjs NEW_SCRATCH_DIRECTORY
```
