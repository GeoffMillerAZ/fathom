# LP2-3: the fact-key catalog

LP2-3 reading: the catalog lists 287 key templates. No key emitted by `extract`, `facts` or `resources` over the committed fixtures is missing from it.

| Family | Templates | Dialects |
|---|---|---|
| compose | 15 | docker-compose |
| doc pack declarations | 9 | alertmanager, prometheus |
| docker | 10 | dockerfile |
| gha | 17 | github-actions |
| helm | 1 | helm |
| image | 6 | docker-compose, dockerfile, github-actions, kubernetes |
| input | 1 | helm, terraform |
| k8s workload (ingest only) | 63 | kubernetes |
| k8s.object | 8 | kubernetes |
| k8s.reference | 70 | kubernetes |
| kustomize | 83 | kustomize |
| resource attribute | 1 | cloudformation, kubernetes, pulumi-yaml, terraform |
| terraform | 3 | terraform |
| total | 287 | |

## How it was measured

`go test ./cmd/fathom-lang -run TestKeys` reads the fixtures under `cmd/fathom-lang/testdata`, `pkg/lang/testdata` and each
`internal/extractor/dialects/*/testdata`. It fails on an emitted key the catalog does not list for that dialect. It also fails
on a template that no fixture reaches. `fathom-lang keys` prints the digest.

## Limits

- 63 workload templates are written at ingest only. No door output carries them, so no fixture proves their spelling.
- The resource attribute entry is one open template. Its names come from the provider and the author.
- A segment that is a written name may hold dots, so an entry ending in `{name...}` also covers a longer key under it.
- The gate proves the fixtures. A key no fixture emits and no entry lists would not be seen.
- A custom dialect pack is outside the catalog.
- Every entry has the tier `provisional`.
