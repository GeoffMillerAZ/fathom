Verdict: GO. Native Go agrees with 669 of the 688 modeled workspace import bindings, with zero disagreements and 19 sites without usable truth. The gate required 500 graded imports.

# LX-72 · Workspace import census

The [GOD-5 F76 reading](god-5-f76.md) remains CEILING at 81 of 100 newly
complete files. F78 grades the import bindings independently of file
completeness. The existing F76 test seam exported all 688
`(file, line, written import)` sites from the same pinned 1,100-file
etcd selection, with the same tracked manifest.

| Go 1.27.4 default workspace mode | Agree | Disagree | Without truth |
|---|---:|---:|---:|
| darwin/arm64, cgo off | 669 | 0 | 19 |
| darwin/arm64, cgo on | 669 | 0 | 19 |

The per-site results are byte-identical between contexts. Each
agreement counts once. Three agreements belong to newly complete
files and 666 to files that remain incomplete. The count uses
`GOWORK` unset and `GOENV=off`.

The native adapter reuses ten F76 module listings and three
named-file listings per context. One module listing and 343 named-file
listings per context cover the remaining available evidence. It
checks that the file belongs to an active module package, attributes
the written import with a named-file listing, and compares the
directory from the native package table. An unrelated import's
missing truth does not discard a verified binding.

| Without native truth | Sites in each context |
|---|---:|
| Build-excluded file | 6 |
| File absent from native package membership | 7 |
| Named-file listing fails | 6 |

The six named-file gaps span four files. Go rejects internal imports in
their synthetic `command-line-arguments` listings although the
ordinary module-package listings report no corresponding errors.
The count keeps the named-file attribution requirement for those
sites. A control with a deliberately different destination produces
a disagreement for each of the three recorded positive bindings.
Removing the native package record produces a no-truth disposition.

## Replay

Run the site exporter at the count revision with the same frozen
campaign as F76. The adapter uses the retained F76 captures and fills
in the missing listings with the pinned Go binary on PATH.

```sh
GOMAXPROCS=4 FATHOM_LX72_CENSUS=1 FATHOM_GOD5_ROOT="$f76_campaign" \
  FATHOM_LX72_OUTPUT="$output" go test -p 2 -race -count=1 \
  -run '^TestLX72WorkspaceImportSites$' -v ./pkg/lang/deps
GOMAXPROCS=4 python3 -B pkg/lang/deps/testdata/god5/lx72_native.py \
  "$f76_campaign" "$output"
```

Public aggregate SHA-256
`6b86eb8d84ac2fe4ae45093965585946c0728ecd3b781bad57e6617675a8fbf4`.
