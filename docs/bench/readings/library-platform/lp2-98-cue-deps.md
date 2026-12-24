# LP2-98: CUE dependencies in `deps`

`TestCUEDepsNative` compares the closure of one seed file's edges with what the `cue` binary reads for the seed's package directory.

## Rule

- A file is a native edge when adding `zzBroken: zzNothing` to it makes `cue eval` of the directory fail, with `CUE_REGISTRY=none`.
- A syntax error was tried first and rejected. `cue` parses files it does not build, such as another package's file in an ancestor directory, so it counted them.
- Failing sets of files are halved until single files remain.
- Sample: package directories with one package, sorted, every k-th, at most 15 a module. `testdata`, `cue.mod`, `_` folders and nested modules are left out. The seed is one file of the package.

## Versions

`cue` binary v0.17.1. Parser library `cuelang.org/go` v0.16.1.

## Subjects

| Module | Repository | Pin | License | Cases | Skipped | Native edges | Found | Not module.cue | Wrong |
| --- | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| netmeta | monogon/NetMeta | `b93a56d13f7333d5368f950f96faa7488f1719f2` | Apache-2.0 | 15 | 0 | 196 | 196 | 181 | 0 |
| cue | cue-lang/cue | `6d609d768f1686f9a3a2a20197cacdbb70e5c79d` | Apache-2.0 | 11 | 0 | 11 | 11 | 0 | 0 |
| ci | cue-lang/cue `internal/ci` | `6d609d768f1686f9a3a2a20197cacdbb70e5c79d` | Apache-2.0 | 1 | 3 | 1 | 1 | 0 | 0 |
| podinfo-mod | stefanprodan/podinfo `timoni/podinfo` | `8d518d18f69df320d0ef90f6f668aa7c2a6586ba` | Apache-2.0 | 2 | 0 | 186 | 185 | 184 | 0 |
| hof | hofstadter-io/hof | `52feda8ce076ec6a3501811c72dde0ca599b798d` | Apache-2.0 | 9 | 5 | 71 | 71 | 62 | 0 |
| timoni-redis | stefanprodan/timoni `examples/redis` | `60bafa5e568227e727c87a84e5bfd2fa313816a8` | Apache-2.0 | 0 | 5 | 0 | 0 | 0 | 0 |
| timoni-minimal | stefanprodan/timoni `examples/minimal` | `60bafa5e568227e727c87a84e5bfd2fa313816a8` | Apache-2.0 | 0 | 2 | 0 | 0 | 0 | 0 |
| timoni-starter | stefanprodan/timoni `blueprints/starter` | `60bafa5e568227e727c87a84e5bfd2fa313816a8` | Apache-2.0 | 0 | 2 | 0 | 0 | 0 | 0 |
| perses-cue | perses/perses `cue` | `9b8f33093e4de183cec4fc9d1a037639c405b804` | Apache-2.0 | 0 | 8 | 0 | 0 | 0 | 0 |

Total: 464 of 465 native edges found, 0 wrong, 38 cases. Case file SHA-256 `5fb44cc9e328bc77cb46a4d3912c145d77b225d8b34fd1d2d1857fd3b2b10dbe`.

The one missing edge is in podinfo. The file has an `@if` attribute, so the seed reads unknown instead of an edge.

## Limits

- Package, import and vendored edges are tested by NetMeta, podinfo and hof. The two cue-lang/cue rows have only the module file edge.
- Skipped cases fail `cue eval` unbroken, so the timoni and perses modules prove nothing.
- dagger/dagger at `ea275a3bafbc5b5c611e0b81bf2dd8a8add72f6b` was tried and left out for the same reason.
- `@embed`, `@if` and registry modules are unknown by rule and are not measured here.
- The rules were fixed against NetMeta and cue-lang/cue. The other modules were added later with no resolution rule changed, but they are not a sealed holdout.
