LP2-222 verdict: PASS

# LP2-222: declared packages in `inventory`

`fathom-lang inventory` on three public trees at pinned commits. The names are compared as a multiset with a native parser of the root manifest.

| tree | commit | native parser | native | inventory, root manifest |
|---|---|---|---|---|
| gin-gonic/gin | 78e23777 | `go mod edit -json` | 32 | 32 |
| pallets/flask | 49943b5a | Python `tomllib`, project, optional, group and build lists | 31 | 31 |
| expressjs/express | 43fca52d | Python `json`, four dependency maps | 44 | 44 |

No tree had a gap entry. flask also lists 3 packages in each of its 3 example manifests, so it has 40 in all.

`links` is byte equal to a build of the parent commit on all three trees. `sbom` and `facts` differ from it only in the binary digest.

Not measured: Poetry tables and dynamic lists on a public tree. Written fixtures cover them.
