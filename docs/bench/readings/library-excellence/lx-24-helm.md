Helm LX-24 ceiling · admitted native slice 2,112/2,112 · whole capability 2,112/180,328 (1.2 percent)

LX-24 verdict: CEILING

T18 closes the source joiner. Helm's loader and render decide chart eligibility, values and template
scope. The deciding input is a caller-supplied render receipt from the pinned Helm 4.3.0. The final
lane commit `e512fc272b9875ebd500b2cb76fb8708583efa6c` preserves the trial and its replay.

| Round | Candidate | Native-attested admitted slice | Whole resolving and agreeing sites | Native chart file endpoints | What held the round |
|---|---|---:|---:|---:|---|
| r1 | `cffb16ac` | Earlier scope | 6,104 / 179,212 | 9 / 14 | Template-root and refusal handling, alias placement, scoped reads, invalid actions and a proof substitution |
| r2 | `ce11e9ac` | Earlier scope | 6,104 / 179,235 | 9 / 14 | Membership, ignored helpers, version eligibility, named invocation, values shapes and substitutions |
| r3 | `feeefbf5` | Earlier scope | 5,597 / 179,437 | 9 / 14 | Subchart membership and metadata, mixed context, YAML keys and proof substitutions |
| r4 | `788503a9` | Earlier scope | 5,597 / 179,437 | 9 / 14 | Library-chart scope, duplicate children, merged sites, rebound root, ignored endpoint and key casing |
| r5 | `482d4ad7` | 5,597 / 5,597 | 5,597 / 179,430 | 9 / 14 | Eligibility, lost occurrences, named and file-body context, key collisions and a dependency substitution |
| r6 | `e512fc27` | 2,112 / 2,112 | 2,112 / 180,328 | 1 / 14 | A plain chart with an unsupported chart API version still receives a values link |

The four-pinned-subject r6 replay reproduced native receipts and displayed link reports byte for byte.
Of 180,328 emitted sites, 2,112 agreed, 722 were ungraded and 177,494 were unknown. The measured native
slice contains 2,112 admitted sites and zero disagreements. In a separate plain fixture, changing only
`apiVersion: v2` to `apiVersion: v99` preserved the reader's `.Values.key` link. The pinned native loader
refused the second chart as an unsupported chart version.

| Unknown reason | Sites |
|---|---:|
| `needs-render` | 153,255 |
| `target-not-in-tree` | 23,057 |
| `unreadable` | 1,181 |
| `remote` | 1 |
| Total | 177,494 |

LX-R28 records the render-receipt approach. Its trigger is a consumer who asks and can run pinned Helm.
LX-41 records a separate chart unit by location under a directory with `Chart.yaml`. Pinned Helm acceptance
defines the location grade population. A refused chart retains its location unit and sits outside that grade.

## Remaining Helm facts

LX-24 remaining facts verdict: PASS

This verdict covers chart dependency declarations and the lines of written
template calls. Input agreement is proven for the metadata projection.
Reference lines stay partial across the full selection. The T18 link ceiling
above still applies. No chart was rendered and no dependency was fetched.

| Population | Selected files | Matched files | Parser rejects | Outside dispatch |
| --- | ---: | ---: | ---: | ---: |
| Chart metadata | 177 | 177 | 0 | 0 |
| Helm template calls | 4124 | 4118 | 0 | 6 |

The [six LP2-165 pins](../../../../calibration/oracles/lang-library/lp2-165/subjects.json)
supplied every regular `Chart.yaml` and every regular `.tpl`, `.yaml` or
`.yml` under a `templates` directory. Each file's Git blob matched the
revision. [Per-project results](../../../../calibration/oracles/helm/lx24/recorded.jsonl)
include the sibling listing digest and excluded paths.

### External inputs

Helm v4.3.0 loaded each Chart.yaml alone with `loader.LoadFiles`. Compare
that selection with `fathom-lang inventory` over a tree containing just
those files. PyYAML 6.0.5 with libyaml supplied the source marks. All 203
remote dependency records matched on file, dependency index, name, kind,
written constraint, pin class and constraint line. The inventory excluded
four bundled dependencies and one local path. This pin set has no remote
dependency without a constraint. The result says nothing about repository
availability, resolved releases, lockfiles or rendered images.

### CycloneDX coverage

On the same 177 files the standalone `sbom` command retained all 36
distinct components and a complete composition. The comparison with
`323e85907` accounted for the changed build identity and checked each
binary digest. All other fields agreed. The 203 declaration occurrences
above can share a component.

A mixed chart with a literal image retained one component. Before the
fix, the proven chart metadata grade made the whole composition appear
complete. After the fix, the values file and the template each carry
`input-capability-unproven`, and the composition is incomplete.
[The composition test](../../../../cmd/fathom-lang/sbom_test.go) also
requires a chart declaration in `Chart.yaml` and withholds credit on
`requirements.yaml`.

### Written template names

With the pinned tree's sibling list, `fathom-lang extract` went from zero
references to 43,546 `include` and 4,441 `template` occurrences. All 47,987
matched the existing Helm oracle's `macro_ref` records on file, name, line
and multiplicity. The grader also checked the full quoted name on each
reported source line. The parser is shared with the oracle. These checks
exercise two separate walks of Go's template syntax. They do not supply
independent render evidence. The fixture for an include split over lines
requires the line of the name. The historical oracle uses the command
line for includes. These lines agreed on the pins.

Of the 4,118 files read as Helm, 4,036 emitted calls. The other 82 matched
an empty occurrence list and supply no positive line proof. All 61,198
symbols stayed identical, including Kubernetes symbols. The template parser
refused no files. The YAML projection retained 2,160 incomplete reads.
Another 306 computed calls report `needs-render` without exposing arguments.
The six generated files excluded by both readers contain 65 more oracle
sites. Whole-selection coverage is 47,987 of 48,052. A file-only read
without its chart siblings cannot establish this routing.

The standalone reader reports one reference per literal call and leaves
the destination unbound. A block's implicit call is excluded. The LX-10
census now checks four calls in deployment.yaml and three in service.yaml.
The separate source-link trial and its resolution rate remain unchanged.

### Reproduction and cost

Use Go 1.27.3 and the Helm module pinned in `calibration/oracles/helm`.
Set `CORPUS` to the six checkouts named by subject and `TOOLS` to an
absolute scratch directory. Build `BEFORE` from `96e85ce4a` and `AFTER` from
this change, both with `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"`
on `./cmd/fathom-lang`. From the repository root run

```sh
(
  cd calibration/oracles/helm &&
  go build -mod=readonly -o "$TOOLS/helm-oracle" . &&
  go build -mod=readonly -o "$TOOLS/chart-inputs" ./lx24
) &&
python3 -I calibration/oracles/helm/lx24/grade.py "$CORPUS" "$BEFORE" "$AFTER" \
  "$TOOLS/helm-oracle" "$TOOLS/chart-inputs"
```

On darwin/arm64 the standalone CLI kept the same 260 non-standard packages.
The stripped size rose by 160 bytes, from 54,244,818 to 54,244,978.
The native loader and replay programs stay outside the shipped closure.
The one- and four-caller test required byte-identical JSON and checked
that URL userinfo stayed withheld.
