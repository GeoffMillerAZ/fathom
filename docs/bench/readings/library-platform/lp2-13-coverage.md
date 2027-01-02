LP2-13 verdict: PASS

# LP2-13: coverage on seeded deletion mutants

The verdict covers the expanded replay below. The earlier readings, including the
failure that demoted `exec`, remain as filed.

## Expanded replay, 2027-01-01

Each cut lost exactly one native target or property. The 27 dependency cuts
produced the following file records. The three Dockerfile controls below
are separate because the BuildKit adapter grades build inputs only.

| Family | Records | Vouched | Non-empty comparisons | Direct deletions among those comparisons | False vouched |
|---|---:|---:|---:|---:|---:|
| `import` | 27 | 19 (70%) | 19 | 15 | 0 |
| `embed`, `include`, `config-ref`, `build-input`, `exec` (each) | 27 | 0 (0%) | 0 | 0 | 0 |
| `resources` | 27 | 23 (85%) | 23 | 23 | 0 |

The earlier 13 non-empty import comparisons comprised nine direct import
deletions and four other cuts (two embeds and two subprocess calls).
The replay adds three ESM and three TypeScript import cuts. Node loaded
the remaining leaves of each flat graph and each leaf reported its own URL.
The test now requires ten direct cuts with a non-empty native list before a
family can stay vouched.

Three Rust and three Java import cuts matched the remaining files in
`rustc` dependency output and the class files compiled by `javac` from
source. All six stayed partial. The two C include and two Python
subprocess cuts disagreed on the remaining targets and also stayed
partial. The three Dockerfile COPY deletions agreed with the pinned BuildKit
adapter on all remaining inputs. Build inputs still lack measured coverage.
The [walk replay](lp2-24-graph-rows.md) checks the same limits on absent nodes.

The resource replay adds three HCL and three Pulumi YAML property cuts to
the earlier 21. The native HCL syntax tree supplies top-level attribute
names directly. It shares the HCL parser with the extractor. Ruby YAML
supplies the Pulumi property names. All six lists matched. The four
Terraform JSON records stayed partial.

### Reproduce the expanded reading

Use Go 1.27.3, Python 3.14.7, Apple clang 21, Ruby 2.6.10, Node 26.12.0,
rustc 1.98.1 and javac 27 on Darwin arm64. The HCL module is v2.24.0.
Only the following strict run counts for this replay. It requires each
native tool and the pinned adapter. With an empty tool path, the dependency
and resource tests both failed at the missing executable.

```sh
mkdir -p workspace/artifacts
export DEP_DOCKER_ORACLE="$PWD/workspace/artifacts/lp2-13-docker"
(cd calibration/oracles/deps-docker && GOWORK=off GOTOOLCHAIN=go1.27.4 go build -mod=readonly -o "$DEP_DOCKER_ORACLE" .)
FATHOM_COVERAGE_NATIVE=1 go test -race -count=1 -v ./pkg/lang/deps ./pkg/lang/iac -run '^Test(CoverageDeletionMutants|DockerfileCoverageDeletionMutants|ProjectFileCoverage)'
```

A normal run without this variable exercises the 18 base dependency cuts
and 27 resource cuts where the tools are available. No result here extends
to a real repository or changes dialect admission.

## Resource replay, 2027-01-01

On macOS with Go 1.27.3 and Ruby 2.6.10, the following command ran with no skips.

```sh
go test -race -count=1 -v ./pkg/lang/iac -run '^TestCoverageDeletionMutants$'
```

| Inputs | Deletions | Vouched | Non-empty comparisons | False vouched |
|---|---:|---:|---:|---:|
| Kubernetes documents, Pod fields and List item fields | 9 | 9 | 9 | 0 |
| CloudFormation YAML and JSON | 8 | 8 | 8 | 0 |
| Terraform JSON | 4 | 0 | 0 | 0 |
| All resources | 21 | 17 (81%) | 17 | 0 |

Ruby lists each plain Kubernetes scalar path under its object, preserving repeated
list occurrences and omitting values. Six new cuts remove one field each. As a
sensitivity check, removing the first of two `spec.containers[*].securityContext.runAsNonRoot`
attributes from the reader result after projection failed all three List cuts.
The fixtures exclude derived image and reference fields. This measures path counts,
not values, classes or source positions.

The Terraform JSON files parse in Ruby. Earlier the extractor counted an unsupported
file as a syntax error. Commit `094d4bc5b` corrected that count. All four now report
zero syntax errors and partial coverage with grounds `unread-input` and
`unsupported-form`. They contribute no evidence about resource extraction.

## Reading 2

`deps` now vouches for `import` only. `exec` is not vouched, with the ground `unsupported-construct`, because no
reader reads a program start. `include`, `build-input`, `embed` and `config-ref` are not vouched, with the ground
`unmeasured-reader`, because each had fewer than 10 comparisons with a non-empty native list. `include` and
`build-input` had none. `embed` and `config-ref` had 3 each.

The mutants and the native listings are those of reading 1. The tests now also count the non-empty comparisons.

| Family | Records | Vouched by the reader | Non-empty comparisons | False vouched | Published vouched share |
|---|---|---|---|---|---|
| `import` | 15 | 13 | 13 | 0 | 87% |
| `embed` | 15 | 0 | 0 | 0 | 0%, unmeasured |
| `config-ref` | 15 | 0 | 0 | 0 | 0%, unmeasured |
| `include` | 15 | 0 | 0 | 0 | 0%, unmeasured |
| `build-input` | 15 | 0 | 0 | 0 | 0%, unmeasured |
| `exec` | 15 | 0 | 0 | 0 | 0%, demoted |
| `resources` | 15 | 11 | 11 | 0 | 73% |

No vouched family is vouched falsely, and each has at least 10 non-empty comparisons.

Not proven by reading 2: the limits of reading 1 below still hold. The tree record that `closure` computes for
itself was not read. The words `unmeasured-reader` and `unsupported-construct` come from the closed set of
`pkg/lang/coverage`, which this change did not extend.

## Reading 1

LP2-13 verdict: FAIL

`exec` read false vouched on 2 of 15 mutants. A Python file that starts `sh` on a tree script reads `exec` as
vouched and lists no edge. No reader emits an `exec` edge, so an empty `exec` list says nothing about what a file
starts.

Bar, set in the plan before the reading: zero false vouched, with the vouched share published per family. One false
vouched demotes that family to unvouched until a new reading. `exec` is demoted. Read every `exec` record as
unvouched.

The demotion is recorded here only. `deps` still prints `exec` as vouched, because this reading changed no reader
code. The fix belongs in `ProjectFileCoverage` in `pkg/lang/deps`.

Tests: `TestCoverageDeletionMutants` in `pkg/lang/deps` and in `pkg/lang/iac`. A mutant is an input with one
dependency statement, resource or property removed. The test first checks that the native listing of the mutant
differs from that of the original. A vouched record is false when the read and the native listing differ. Every
vouched record is compared.

### Dependency families, 15 mutants

The reader has no options.

| Family | Records | Vouched by the reader | False vouched | Published vouched share |
|---|---|---|---|---|
| `import` | 15 | 13 | 0 | 87% |
| `embed` | 15 | 13 | 0 | 87% |
| `config-ref` | 15 | 13 | 0 | 87% |
| `include` | 15 | 13 | 0 | 87% |
| `build-input` | 15 | 13 | 0 | 87% |
| `exec` | 15 | 13 | 2 | 0%, demoted |

The two records per family that are not vouched come from the C file. The C reader is unmeasured, so no C record is
vouched.

Native listings by language:

| Language | Listed by a tool | Empty because the language has no such construct |
|---|---|---|
| Go | `import`, `embed`, `include`, `build-input` with `go list`, `config-ref` as the `go.mod` it names, `exec` with `go generate -n` | none |
| Python | `import` with `ast` and `importlib`, `exec` with an audit hook on a run of the file | `embed`, `include`, `build-input`, `config-ref` |
| CommonJS | `import` with the Node module loader, `exec` as a load of `child_process` | `embed`, `include`, `build-input`, `config-ref` |

An external name that the reader lists as an `outside-tree` unknown counts as listed, because that ground leaves a
record vouched.

### Resource family, 15 mutants

Native listing: the YAML and JSON parsers of Ruby. It gives each resource's type and name, and each top level
property of a CloudFormation or Terraform JSON resource.

| Family | Records | Vouched | Vouched share | Compared | False vouched |
|---|---|---|---|---|---|
| `resources` | 15 | 11 | 73% | 11 | 0 |

The four records that are not vouched are the Terraform JSON mutants. Each reads partial with the grounds
`syntax-error`, `unread-input` and `unsupported-form`. The cause was not examined.

### Not proven

- `include` and `build-input` were compared on empty lists only. No mutant has a vouched record with an arc of
  either family.
- A Go file that starts a program at run time was not read. `go generate -n` does not list such a start.
- No mutant of Java, Rust, TypeScript, ECMAScript module, Dockerfile, JSON data, HCL or Pulumi input was read.
- Kubernetes objects were compared by identity only, not by attribute.
- The fixtures are small and written for this reading. The shares describe them and no real tree.
- The reading was taken once on macOS with Go 1.27.4, Python 3.15.2, Node 24.21.0, Ruby 2.6.10 and Apple clang 21.
