Verdict: CEILING. The F73 harness newly completes 0 files across the two former holdout subjects against the F72 floor of 100.

# GOD-5 · Go workspace exact-core census

The five pinned subjects form one development pool. The two former
holdout subjects supply the fixed gate subtotal. This is a harness
reading of what the exact core would decide. Go’s public admission is
unmeasured.

## Gate and count

The race-enabled reachability fixture reads `app/app.go` complete under
the harness and incomplete with the baseline reader. That fixture ran
before the corpus counts were opened. Its workspace manifest and checksum
are configuration references in both arms.

| Development subject | Selected | Only workspace or alias stoppers | Baseline complete | Modeled complete | Newly complete | Imports newly bound |
|---|---:|---:|---:|---:|---:|---:|
| cobra | 36 | 0 | 0 | 0 | 0 | 0 |
| cli | 737 | 0 | 336 | 336 | 0 | 0 |
| prometheus | 618 | 0 | 302 | 302 | 0 | 0 |
| caddy, former holdout | 389 | 0 | 54 | 54 | 0 | 0 |
| etcd, former holdout | 1,100 | 787 | 0 | 0 | 0 | 0 |
| Former holdout subtotal | 1,489 | 787 | 54 | 54 | 0 | 0 |
| Development total | 2,880 | 787 | 692 | 692 | 0 | 0 |

The stopper column requires a built-in workspace unknown and includes
files whose only additional stopper is `unresolved-alias`. It includes
files stopped by the workspace alone.

## Remaining stoppers

Counts are distinct files within each construct or code. A file may
appear in several rows. The workspace-toolchain row classifies the
retained workspace unknown separately from other unsupported constructs.

| Stopper | cobra | cli | prometheus | caddy | etcd | Former holdout subtotal | All development |
|---|---:|---:|---:|---:|---:|---:|---:|
| Workspace `toolchain` directive | 0 | 0 | 0 | 0 | 1,100 | 1,100 | 1,100 |
| `unresolved-alias` | 11 | 11 | 18 | 6 | 1,011 | 1,017 | 1,057 |
| Other `unsupported-construct` | 26 | 401 | 302 | 333 | 313 | 646 | 1,375 |
| `external-unpinned` | 9 | 0 | 41 | 13 | 0 | 13 | 63 |
| `unbounded-glob` | 0 | 0 | 1 | 0 | 0 | 0 | 1 |

The etcd workspace's written `toolchain` directive is outside the
`use`-only model. The harness retains the workspace unknown for each
of its 1,100 selected files. Workspace parse failure, workspace
`replace`, an outside-tree use and a use without a module file each
stop zero corpus files. Focused synthetic controls exercise all four
refusals and the independent import-refusal case.

## Reproduction and truth

The [original development pins](../../../../calibration/oracles/dep-coverage/cov_go_pins.json)
and [former holdout pins](../../../../calibration/oracles/dep-coverage/god_holdout_pins.json)
fix the commits and selected file sets. The product arms share the frozen
tracked repository view and opt into trusted-unmeasured Go. The baseline
is the regular reader. The second arm applies the test-only F73 model
and projects only validated in-tree workspace import bindings onto the
baseline. It preserves independent unknowns and both workspace
configuration references. The synthetic baseline read is byte-identical before
and after running the model.

The independent oracle used pinned Go 1.27.4 on darwin/arm64, with cgo
off and on. `GOWORK` was unset and `GOENV=off`. Go discovered the etcd
workspace from 13 module directories. The synthetic same-tree
cross-module import agreed with the native listing in both cgo
contexts. The corpus produced zero newly complete files, so neither
native context had a complete-file binding population to grade. The
coverage floor itself determines the ceiling.

The campaign directory contains a clean, detached checkout at each
pinned commit under `<subject>/primary`. The native adapter accepts
subject module-cache roots from the earlier pinned campaigns if the
newly-complete population requires them. Run:

```sh
GOMAXPROCS=4 FATHOM_GOD5_CENSUS=1 FATHOM_GOD5_ROOT="$campaign" \
  go test -p 2 -race -count=1 -run '^TestGOD5(Harness|WorkspaceCensus)' -v ./pkg/lang/deps
GOMAXPROCS=4 python3 -B pkg/lang/deps/testdata/god5/native.py \
  "$campaign" "$development_cache" "$former_holdout_cache"
```

Public aggregate SHA-256
`b6ee8629e4e89a2ad9a062ea38b85263af213a996362fc1d3ff4bbcfa2045030`.
