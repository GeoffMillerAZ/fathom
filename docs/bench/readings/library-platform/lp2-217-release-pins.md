LP2-217 verdict: PASS

# Release pins in `inventory`

The listed positions (path and line) were compared with a separate decode by Ruby Psych of the same fields. Both lists were sorted and compared.

| Tree | Commit | Listed | Decoded | Both |
|---|---|---|---|---|
| fluxcd/flux2-kustomize-helm-example | 4f1a5b1051b469108d1bdf0ebec6c814427e3834 | 5 | 5 | 5 |
| fluxcd/flux2-multi-tenancy | 16752eb2929feb1d0e7de6ad4fa0a2e1972825ac | 1 | 1 | 1 |
| argoproj/argocd-example-apps | 8088f4c0d970abb09e250248cc97e35623447cb5 | 13 | 13 | 13 |
| argoproj/applicationset | ed59975a41a7e632cf3a03378e4002519ac56b62 | 23 | 23 | 23 |
| seeded files | none | 11 | 11 | 11 |

Precision and recall are 1.000. A second run of each tree printed the same bytes.

Not proven: pin classes and printed references are checked only by `TestInventoryListsReleasePins`. The decode script was written by the author of the reader and follows the same field rules.
