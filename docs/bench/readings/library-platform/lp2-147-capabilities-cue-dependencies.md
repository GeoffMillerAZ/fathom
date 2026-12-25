LP2-147 verdict: PASS

# LP2-147: CUE dependencies are a partial cell

`TestCUEDepsNative` (`pkg/lang/deps/cue_native_test.go`) compares the closure of each file's edges with what the `cue` binary reads for its package.

## Rule

- Sample: package directories with one package, sorted, every k-th, at most 15 a module. `testdata`, `cue.mod`, `_` folders and nested modules are left out.
- A file is a native edge when breaking it makes `cue eval` of the directory fail, with `CUE_REGISTRY=none`. A CUE file gets `zzBroken: zzNothing` added. A file that is not CUE is removed.
- Judged: every CUE file of the directory that is itself a native file. A judged file is complete when the reader gives it no unknown.
- A complete file misses when a native edge is not in the closure of its edges. An edge is wrong when the closure holds a file that is not native. Both count with no excuse for an unknown further down.
- Failing sets of files are halved until single files remain. Standard library imports are not files and are not edges.

## Replayed in the gate

`TestCUEDepsRecorded` needs no `cue`. It holds what `cue` v0.17.1 answered for the hand-written module `pkg/lang/deps/testdata/cue-native`, in `cue-native.jsonl`, and fails when the reader reaches other files or changes what reads complete. The module has sibling, parent folder, module, qualified, vendored, standard library and embed edges, and one false `@if`. An unplaced import fails `cue eval`, so it has no native answer.

## Versions

`cue` binary v0.17.1. Parser library `cuelang.org/go` v0.16.1.

## Subjects

| Module | Repository | Pin | License |
| --- | --- | --- | --- |
| netmeta | monogon/NetMeta | `b93a56d13f7333d5368f950f96faa7488f1719f2` | Apache-2.0 |
| cue | cue-lang/cue | `6d609d768f1686f9a3a2a20197cacdbb70e5c79d` | Apache-2.0 |
| podinfo-mod | stefanprodan/podinfo `timoni/podinfo` | `8d518d18f69df320d0ef90f6f668aa7c2a6586ba` | Apache-2.0 |
| hof | hofstadter-io/hof | `52feda8ce076ec6a3501811c72dde0ca599b798d` | Apache-2.0 |
| holos-platforms | holos-run/holos `internal/generate/platforms` | `8cdb6911f666e51f02f1103ae04d9ac3aba3b764` | Apache-2.0 |

holos-platforms was never read before this row. The other four are in the LP2-98 reading.

## Result

| Module | Complete/selected files | Native edges of complete files | Edges found | Wrong | Complete files that miss | Cases | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| netmeta | 30/30 | 458 | 458 | 0 | 0 | 15 | 0 |
| cue | 11/11 | 11 | 11 | 0 | 0 | 11 | 0 |
| podinfo-mod | 11/14 | 1001 | 1001 | 0 | 0 | 2 | 0 |
| hof | 19/19 | 289 | 289 | 0 | 0 | 9 | 5 |
| holos-platforms | 14/14 | 1437 | 1437 | 0 | 0 | 6 | 0 |
| Pooled | 85/88 | 3196 | 3196 | 0 | 0 | 43 | 5 |

The 3 incomplete files are in podinfo-mod and carry `unsupported-construct`. Case file SHA-256 `d821be804338d547a34a355c381d2efa0df552d5d1dc69ccb705aaa09590c30c`.

Over every CUE file of the five modules the reader gives no unknown for 636 of 668. Those files are not all judged against `cue`, so the cell uses the judged count.

## First run

The first run counted 36 wrong edges. All were `.proto` files of netmeta embedded as text, which accept appended bytes. The probe now removes a file that is not CUE, and netmeta was measured again. The reader did not change.

## Limits

- A miss is judged on the closure, so an edge a file fails to give can be supplied by another file of the closure.
- A file `cue` does not build, such as one with a false `@if`, is not judged.
- Skipped cases fail `cue eval` unbroken. grafana/thema was tried and left out because its module file has no language version.
- Registry modules are not measured.
- `rollup` stays unmeasured because it needs unit. `needs` and `pathrefs` have no reading of their own and stay unmeasured.
