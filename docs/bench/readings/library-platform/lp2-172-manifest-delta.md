# LP2-172: Kubernetes resource and Terraform block deltas

Bar, set by the row: 300 seeded edits over at least three pinned projects, seeded from libyaml document marks and
hclsyntax block ranges. Every edited entry is listed, no other entry is listed, and each edit outside the blocks
gives the residual. **Entries met. Residual missed on 1 of 60 outside edits.**

Harness: `calibration/oracles/lang-library/lp2-172`. Projects and commits are in `subjects.json`. Sample rule: 50
edits per project and dialect, over the files the oracle reads a block in, in the order of the SHA-256 of their
path, one kind in turn. Three projects per dialect.

| Dialect | Edit | Edits | Entry missed | Other entry listed | `outside-blocks` |
|---|---|---|---|---|---|
| Kubernetes | change | 30 | 0 | 0 | 0 |
| Kubernetes | add | 30 | 0 | 0 | 30 |
| Kubernetes | remove | 30 | 0 | 0 | 0 |
| Kubernetes | rename | 30 | 0 | 0 | 0 |
| Kubernetes | outside | 30 | 0 | 0 | 29 |
| Terraform | change | 30 | 0 | 0 | 0 |
| Terraform | add | 30 | 0 | 0 | 30 |
| Terraform | remove | 30 | 0 | 0 | 0 |
| Terraform | rename | 30 | 0 | 0 | 0 |
| Terraform | outside | 30 | 0 | 0 | 30 |

`add` puts its block after the last line with a separator, so it changes text outside every block too.

The miss is an Argo CD `AppProject` file. The reader gives it the `argocd` dialect, which delta does not compare,
so it read `no-fingerprint` and listed nothing.

Not covered: files the oracle cannot parse, templated charts among them. The unit test covers a repeated identity,
a templated manifest, an alias across documents and a syntax error.
