LP2-172 verdict: PASS

# LP2-172: Kubernetes resource and Terraform block deltas

Bar, set by the row: 300 seeded edits over at least three pinned projects, seeded from libyaml document marks and
hclsyntax block ranges. Every edited entry is listed, no other entry is listed, and each edit outside the blocks
gives the residual. **Met.**

Harness: `calibration/oracles/lang-library/lp2-172`. Projects and commits are in `subjects.json`. Sample rule: 50
edits per project and dialect, over the files the oracle reads a block in, in the order of the SHA-256 of their
path, one kind in turn. A file that `fathom-lang` does not read as the dialect being graded is skipped for the next
file in that order (ruled 2026-12-25). Three projects per dialect.

| Dialect | Edit | Edits | Entry missed | Other entry listed | `outside-blocks` |
|---|---|---|---|---|---|
| Kubernetes | change | 30 | 0 | 0 | 0 |
| Kubernetes | add | 30 | 0 | 0 | 30 |
| Kubernetes | remove | 30 | 0 | 0 | 0 |
| Kubernetes | rename | 30 | 0 | 0 | 0 |
| Kubernetes | outside | 30 | 0 | 0 | 30 |
| Terraform | change | 30 | 0 | 0 | 0 |
| Terraform | add | 30 | 0 | 0 | 30 |
| Terraform | remove | 30 | 0 | 0 | 0 |
| Terraform | rename | 30 | 0 | 0 | 0 |
| Terraform | outside | 30 | 0 | 0 | 30 |

`add` puts its block after the last line with a separator, so it changes text outside every block too.

Skipped: 2 candidate files of prometheus-operator/kube-prometheus, both read as `argo`. No other project had one.

First result, before the dialect rule: **Entries met. Residual missed on 1 of 60 outside edits.** Cause: the sample
took an Argo CD `AppProject` file because libyaml reads a resource in it. The reader gives it the `argo` dialect,
which delta does not compare, so it read `no-fingerprint` and listed nothing. No product code changed between the two
runs.

Not covered: files the oracle cannot parse, templated charts among them. The unit test covers a repeated identity,
a templated manifest, an alias across documents and a syntax error.
