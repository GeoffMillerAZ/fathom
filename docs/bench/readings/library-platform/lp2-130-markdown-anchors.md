# LP2-130: Markdown heading anchors

`links -family markdown -max-entries 200000 -max-files 50000 -max-bytes 1GiB` over four whole trees,
each a fresh checkout. Nothing is sampled. Every `missing` anchor was read by hand against its target
file.

| Repository | Commit | Files read | Anchor links | Linked | Missing | False | Unknown |
|---|---|---:|---:|---:|---:|---:|---:|
| this repository | 1b0ddc01f | 15692 | 146 | 134 | 3 | 0 | 9 |
| go-task/task | 8de77aa19d57 | 1061 | 299 | 98 | 0 | 0 | 201 |
| traefik/traefik | b66bd2d9997f | 2541 | 3565 | 3526 | 0 | 0 | 39 |
| kubernetes-sigs/kustomize | 5fcaa5b4464a | 1494 | 110 | 54 | 13 | 0 | 43 |

Read by hand:

- This repository has two links to numbered headings that lost their numbers, and one fixture link to
  a heading its target does not have.
- kustomize's 13 are uses of four reference definitions in `ARCHITECTURE.md`. Each names a
  `the-...-module` anchor, and the headings are the bare module names.
- go-task's unknowns are mostly `site-route`: a site generator builds its documents, so the anchors
  there are not judged.

Heading slugs were compared with github-slugger 2.0.0 over the same four trees with
`calibration/oracles/lang-library/lp2-130/slugs.mjs`: 16906 headings, no difference.

Not measured: recall. `unknown` anchors were not audited. Each run exits 1 because some files are
skipped. The run over this repository passed the 5 minute `-deadline` once and was repeated with 9
minutes. Its time was not compared with a run without anchors.
