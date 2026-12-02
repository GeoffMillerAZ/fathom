LX-26 verdict: PASS

The standalone reader records GitHub Actions workflow and job permissions, reusable-workflow inputs, secrets and outputs, caller-supplied names, and a pin class for each `uses` site. Permissions from equally named workflows and jobs retain their scopes. A matrix reports that its job instances are unknown. A branch or tag shorthand has no distinguished class in the pinned parser. An explicit `refs/heads/` or `refs/tags/` ref gives the class as written.

The reusable-workflow link resolves an in-tree callee and compares declared input and secret names, required flags and declared defaults. Expressions and inherited secrets leave their checks unknown. A remote or missing callee gives an unknown link with its reason. A check carries only names and declaration properties.

## Reference reading

The oracle is `@actions/workflow-parser` 0.3.61, already pinned by the dialect. The scoped corpus is the three repository pins in `calibration/corpus.d/github-actions.yaml`. The selected files are the workflows under `.github/workflows/` and action metadata under `.github/`. Starter templates outside the dialect's workflow paths are outside this selection.

| Subject in corpus order | Selected | Accepted by native parser | Comparable | All measured source records agreed |
| --- | ---: | ---: | ---: | ---: |
| 1 | 9 | 9 | 9 | 9 |
| 2 | 15 | 15 | 15 | 15 |
| 3 | 134 | 133 | 117 | 117 |
| Total | 158 | 157 | 141 | 141 |

The source record comparison matched 141/158, with 1 native parser rejection and 16 files outside dialect dispatch.

One action was rejected by the native parser. The path gate excluded 16 generated workflows. The comparison covers 118 workflows, 23 actions, 321 jobs, 115 explicit permission declarations, 606 `uses` sites, 18 reusable declarations, and 218 reusable caller sites. It compares permission scope and grants, `uses` positions and pin class, declaration properties, and caller names. The public source grader compares the symbol owner, native line and
occurrence count for each measured declaration or use. It reports missing and
extra records per file and tests corrupted permissions, caller names and pin
classes. The controlled fixtures supply image-split proof.

The four controlled fixtures add five reusable call sites, 13 `uses` sites, eight jobs, and four explicit permission declarations. They exercise linked inputs and secrets, defaulted and missing-required names, undeclared names, inherited secrets, a remote callee, and a missing local file. The parser's line positions and record sets are in the fixture's `oracle.json`. These fixtures do not attest default permissions from repository settings, an expanded matrix, the remote ref namespace, or a fetched callee.

## Reproduction

Run `calibration/oracles/github-actions/workflow_parser_oracle.mjs` with the pinned parser and each selected checkout, using `-files-out` to write its accepted list and `-xref-out` for the converter
file-provider endpoints. Use the stems `workflows`, `cli` and `framework`
for the three subjects in corpus order. Save the full selection as
`SUBJECT-selected.txt`, the accepted list as `SUBJECT-accepted.txt` and
the endpoints as `SUBJECT-xrefs.json`. Run
`node calibration/oracles/github-actions/library_excellence_oracle.mjs TOOLS CHECKOUT ACCEPTED_LIST`
for each subject's `SUBJECT-records.json`. With the controlled fixture tree
and no list, the supplemental oracle emits its golden.

## Whole link-site scope

Stage the selected source files at their relative checkout paths. For each
staged tree, run `fathom-lang extract -root TREE -siblings SELECTED_LIST PATH...`
over the selected paths and save `SUBJECT-public-source.json`. Run
`fathom-lang links -family github-actions -root TREE` and save
`SUBJECT-public-links.json`. Place the public and supplemental oracle JSON
in `REPLAY_DIR`, and the selection, accepted lists and converter endpoints
in `ORACLE_DIR`. Run both `test_library_source_records.py` and
`test_library_link_sites.py` under `calibration/oracles/github-actions/`
with `python3` and those two arguments. The link grader checks each emitted
site's owner, edge, line and multiplicity. It checks each status and reason
against the original source and validates each linked target declaration.
The complete reason partition includes an unknown for a malformed use
even when the incumbent reader produced no linkable reference or the
containing action was invalid. A multiline value contributes one site.

The native file-endpoint grade is 170/170 for reusable-workflow loads through the pinned converter’s file provider.

The `resolved_link_sites` evidence is 170/619 (374 unknown, 75 ungraded, 0 disagreed).
The three subject totals are 0/13, 0/44 and 170/562. There are 354 remote
sites (48 calls to remote reusable workflows and 306 remote actions),
seven sites with no local target, and thirteen sites from an unreadable
action declaration. Seventy-five linked local-action metadata endpoints
fall outside the pinned parser's native action loader evidence.

A local action requires one readable metadata file in the named
directory. Multiple metadata candidates are ambiguous. Local action
file identification is source evidence. Composite step expressions,
including map keys and values, must have a supported syntax and context.
Their runtime values remain unresolved. When invalid metadata still identifies a
unique written action and step path, that use stays in the source
inventory. The native workflow parser
attests the reusable-workflow loads. The denominator includes the source
sites retained from the action the native parser rejected. Invalid workflow
contracts and action metadata leave an unreadable link without checks. A
repository-local Windows action path also remains unreadable in the supplied
POSIX tree. External Docker action images use the shared parts and preserve
their written reference.
