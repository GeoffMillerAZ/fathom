# LP2-61a: typed mutants against native parsers

Date: 2026-12-23. Result: the bar is met on the recorded scope.

## What was compared

`change.ListMutants` against two native parsers run on each file and on each of its mutants.

- Action pins and permission grants: `@actions/workflow-parser` 0.3.61.
- Base images: the BuildKit parser and instruction parser pinned in `calibration/oracles/deps-docker`, with global ARG defaults applied.

The files are the workflows, `Dockerfile` and `*.dockerfile` files at one commit of 17 public projects.
`record.py` writes them to `calibration/oracles/lang-library/lp2-61a/records.jsonl`: project, commit, path, blob id, native site lines and one digest per file over the mutants the native parsers passed. No file text is committed.
`TestMutantsChangeOneNativeNode` fetches the blobs from github.com into a temporary directory, so it needs the network.
It lists the mutants again and binds each file's mutants to the native verdict by digest. It runs `view.DiffFacts` live.

## Numbers

| Operator | Native sites | Edited | Refused |
|---|---|---|---|
| pin-to-branch | 921 | 921 | 0 |
| raise-grant | 274 | 274 | 0 |
| drop-digest | 107 | 107 | 0 |

294 files have a site. In every one of the 1302 mutants the native parse differs in exactly the named node, and `DiffFacts` reads exactly the expected rows.

## Outside the count

- One file that the native parser rejects.
- `Dockerfile.<suffix>` files. The dockerfile dialect does not read them, so `mutants` reports them unknown.

## Rules that differ from the plan row

- The reader withholds a workflow with a YAML alias. Such a file reads unknown and its sites are not listed one by one. The corpus has no such file with a site.
- `DiffFacts` withholds pin classes for a job that also names a tag or a branch. There the expected change of `pin-to-branch` is the reference alone.
- A reference that is an expression is listed and refused. It is not a commit pin, so it is not a native site.

## Not proven

- No refusal reason occurs on the corpus. Only hand-written fixtures exercise them.
- Composite action files are not in the record.
- A mutant is not evidence about how often a hazard occurs in real history.
