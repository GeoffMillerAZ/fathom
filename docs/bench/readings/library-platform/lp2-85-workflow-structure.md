# LP2-85: workflow structure

The judge is actionlint 1.7.12 with shellcheck and pyflakes off. A structural error is its `syntax-check` kind. Errors of its other kinds are not counted.

## Seeded errors

Each node of each seed is changed once: add an unknown key, delete, repeat or rename a key, or replace a value with another kind. Mutants are taken in the order of the SHA-256 of their name. The first 500 that actionlint rejects are kept.

| seeds | candidates | read not clean | bar |
|---|---|---|---|
| 129 audited workflows | 150575 | 500 of 500 | 450 |
| 3 hand-written workflows, run by the test | 1438 | 500 of 500 | 450 |

The check was written after reading actionlint's parser, so high agreement is expected. It is not an independent measure of what GitHub accepts. The mutations are single changes and hold no rare key that no seed writes.

## Audited workflows

136 workflows of the audit's projects at its commits. The audit counted 158 with a project that is now removed. 129 are accepted by actionlint and read clean. 7 are rejected only for the `queue` or `cache-mode` key, which is no error, and read clean. There are no false alarms. `audited.json` records both verdicts and a digest for each workflow.

## Seed commits

| project | commit |
|---|---|
| nvm-sh/nvm | f31a1667db309181d917379ddd29ef496903fabb |
| acmesh-official/acme.sh | f5e0d74f8472e1088ee9c9b116da1e1ef609fe75 |
| pyenv/pyenv | 5d0b59c65816bf2b7b533ad984634a943c78bbb5 |
| bats-core/bats-core | 76427d91811320feb57b36edb6107ef6791af692 |
| astral-sh/ruff | c43b2afd786a3169a2dae50238f41932bfa81474 |
| cli/cli | 0c8853fe5d5b5ec65e967daaf026b1f8ea130771 |
| prometheus/prometheus | 3633f9285bfd15eb22404b45e8875e5a92dae9fa |
| docker/build-push-action | 37a9a50a6e0ab3f85e96699f7746522ae80dce0c |
| rust-lang/rustup | 8a5817139a439da992c1e28a65fb3fd94352dae0 |

7 of the 136 seed nothing, because actionlint rejects them once rewritten by the seeding program.

## Reproduce

Run from the repository root. Fetch each project under Seed commits to `<src>/<owner>/<repo>` at its commit, at depth 1. `<workflows>` is the YAML files directly in each `.github/workflows` folder, in byte order:

```
find <src> -path '*/.github/workflows/*' ! -path '*/.github/workflows/*/*' \( -name '*.yml' -o -name '*.yaml' \) | LC_ALL=C sort
```

```
go run ./calibration/oracles/lang-library/lp2-85 -actionlint <actionlint> internal/extractor/testdata/workflowstructure/*.yml > calibration/oracles/lang-library/lp2-85/cases.json
go run ./calibration/oracles/lang-library/lp2-85 -actionlint <actionlint> -check <fathom-lang> <workflows> > calibration/oracles/lang-library/lp2-85/audited-seeds.json
go run ./calibration/oracles/lang-library/lp2-85 -actionlint <actionlint> -check <fathom-lang> -audit <src> <workflows> > calibration/oracles/lang-library/lp2-85/audited.json
```

## Beyond actionlint

The check accepts an empty `needs` list, because GitHub's published workflow schema (`workflow-v1.0.json` in actions/languageservices) allows a list of any length. actionlint rejects it. This changed after the reading. The 500 cases of the test were run again and all read not clean. The 500 mutants of the audited workflows were not run again.

The check accepts `queue`, `cache-mode` and the step keys `parallel`, `background`, `wait`, `wait-all` and `cancel`.

## Misses

- A YAML file in a folder below `.github/workflows` is no longer judged as a workflow, but its dialect is still `github-actions`. The route is in `internal/langroute`, outside this row's files.
- Unknown `needs` names, unused anchors, event names and expressions are not checked.
- Action metadata files are not checked for structure.
