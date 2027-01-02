LX-21 verdict: PASS

112 of 432 link rows have native-confirmed endpoints (25.9%). The other
rows are 93 candidates and 227 unknowns. Under LP2-218 and LP2-235 all
426 declarations matched their expected outcomes across the six projects.
T17 requires at least 200 native-confirmed links for a proven cell.
All 732 emitted workload ranges and 197 container ranges match libyaml.
This verdict covers the [LX-K8S source comparison](../../../design/library-excellence.md#lx-k8s-kubernetes-source-evidence).
The links, inputs, reference-line and resource cells remain partial.

# LX-21 Kubernetes

The library door reports each manifest object's written group, version, kind, namespace and name.
A skipped templated or undecodable document receives a typed reason and source line, and the read
is incomplete. The incumbent sanitized decode note is retained. A nonliteral scalar in an otherwise
readable document receives a reason and line in Notes and its field identity in the typed disclosure.
Container images share their six facts with the Dockerfile reader. The fixtures exercise tagged,
untagged and expression images and the empty-note compatibility case.

The native proof uses the six revisions and sparse scopes in the Kubernetes corpus registration.
Kubectl v1.36.1 ran in client-only mode on 527 verified tracked YAML inputs. It refused eight files
and returned 733 objects. The product routed 520 files to Kubernetes.

| G3 proof | Native | Agreed | Missing | Extra |
| --- | ---: | ---: | ---: | ---: |
| Target declarations, owner identities and indexed fields | 92 | 92 | 0 | 0 |
| Written declaration lines | 92 | 92 | 0 | 0 |

This covers NetworkPolicy pod and peer selectors, PodDisruptionBudget selectors, HPA targets,
StatefulSet services, RBAC roles and subjects, and PVC volume references. Six RBAC declarations
came from a typed List. A control exercises a pod and namespace selector in the same peer.

## Image facts

The independent reference oracle uses the pinned distribution parser from the Dockerfile oracle
module. It compares the image's written owner and line and all six named facts. All 1,176 parts on
196 comparable image sites agree, with zero missing or extra parts. The read disclosed two sites
with templated owners. One additional product image belongs to a file the native client refused.

## Original in-tree outcomes

The pinned source graph uses kubectl object identities and k8s.io/apimachinery v0.37.0 label
matching. The existing Service selector retains its default namespace and empty selector rules.
Other scoped references and selectors require declared scope. The tree view consults no cluster.
Selector keys and values follow the pinned Kubernetes label syntax. Accepted siblings retain their
source references in partial files. A matching object in an incomplete target file remains unreadable.

| Scope | Linked and agreed | Selected | Unknown | Ungraded | Disagreed |
| --- | ---: | ---: | ---: | ---: | ---: |
| G3 declarations | 37 | 92 | 55 | 0 | 0 |
| Service selectors and existing name references | 159 | 202 | 42 | 1 | 0 |
| Original whole link sites | 372 | 470 | 97 | 1 | 0 |

The first two rows group outcomes by source declaration. The whole-capability row counts each
public link row, including each linked endpoint of a selector that matches several objects. The
97 unknown rows consist of 70 `needs-render` and 27 `target-not-in-tree` outcomes. Kubectl refused
the target file of the ungraded selector. The bounded tree walk disclosed one partial subject
read. The replay reconciles the scoring input against the original public command response.
The omission controls reject a missing endpoint and a missing edge family.

T12 sets Kubernetes file dependencies to not applicable. A manifest has no file loader. Selectors and name references couple cluster objects and remain link evidence. Revisit when a consumer needs file impact from object coupling that the links view cannot serve.

## Original manifest reference lines

The line proof pairs the G3 and incumbent sites to their declared YAML nodes and pairs
image sites to the image value node. For a named reference, the written name is on the
reported line. Each of the 116 incumbent Service selector references agrees with its native
owner, selector and written YAML key line. Omission or an in-bounds line shift loses file credit.
The public inventory found 488 located manifest references on the native-decoded inputs.
Two files also contain 1,168 older embedded references with no line. One further file is
incomplete because its manifest owners are templated. These three files do not count as
fully agreeing.

| Scope | Agreed files | Selected | Native rejected | Outside dispatch |
| --- | ---: | ---: | ---: | ---: |
| Original manifest reference-line files | 512 | 527 | 8 | 4 |

Native refusals are classified before dispatch misses. The full reference-line capability
remains partial. Run public-refline-inventory.py with the scratch directory, candidate and position tool
to reproduce the location and token audit.

## Original workload spans

All 732 observed workload symbols match native YAML object identity and start line. The reader
reports no end lines for the 732 symbols. Exact ranges are ungraded.

See the [measurement scope](lx-21-kubernetes-preregistration.md) and the [native oracle](../../../../calibration/oracles/kubernetes/README.md).

## Replay

Prepare the six checkouts in their corpus order, with the two sparse scopes intact. The
scratch directory holds those checkouts under corpus/1 through corpus/6, the pinned kubectl
binary and its verified checksum. Build the YAML position and selector tools in the Kubernetes
oracle module. Generate pins-with-scopes.json with the position tool's --pins option and
the committed Kubernetes corpus registration. Run native-g3.py with that scratch directory and
the four output paths for native-g3-records.jsonl, native-tree-objects.json, native-legacy-sites.json
and native-refusals.json. The native tool checks the binary digest and the source bytes.

Run compare-g3.py with the scratch directory, the candidate fathom-lang and the position tool.
Run compare-graph.py with those arguments plus the selector tool. It saves the raw public
responses under public-link-rows and prints the disposition by edge and reason. For the image proof, copy
image-oracle.go.txt to a scratch Go file, build it with the Dockerfile dependency oracle module
and call compare-images.py with the scratch directory, candidate, position tool and image tool.

## Replay after LP2-164, LP2-218 and LP2-235 (2027-01-01)

The reader at `c78d5a1c7` ran against the six registered revisions and scopes
above. The client-only kubectl v1.36.1 executable matched the published digest
in `../lang/kubernetes.json`. The 527 pinned inputs again yielded 733 objects
and eight refusals. 520 files routed to Kubernetes. All 92 G3 declarations
and their field lines agreed. The public projection also carried 134 records
outside the original G3 set (116 local reference fields, two local unavailable
markers and 16 named Service target ports). The raw comparator reports these
as extra.

### Ranges

Pass `calibration/oracles/lang-library/lp2-164/oracle.rb` as the fourth
argument to `compare-g3.py`. It uses libyaml on the same bytes and checks the
path inventory. Each emitted range consumes one native occurrence of its
kind in its file. The independent YAML position tool also matched the
identity and first line of every observed workload.

| Kind | Observed | Exact start and end | Disagreed | Native refusal |
|---|---:|---:|---:|---:|
| Workload | 732 | 732 | 0 | 0 |
| Container | 197 | 197 | 0 | 0 |

These are checks of emitted ranges. A native object count alone cannot
establish symbol recall.

### Graph

The original audit refused the first candidate. After separating candidates
from confirmed endpoints, the original projection matched 98 linked rows and
had no native endpoint for 14. Six were Ingress backends and eight were named
Service target ports. Rerun `native-g3.py` before `compare-graph.py`. The
expanded projection reads networking.k8s.io/v1 Service backends, named target
ports and the declared port names of regular containers from decoded API
objects. Port matching requires the written namespace, Kubernetes label
matching and a matching container port name. A potentially matching account
with no written namespace prevents a definitive absence. The G3 records,
native refusals, 202 original reference sites, 733 original object projections
and all six public graph responses were unchanged after projecting out the
new fields and sites.

| Public status | Rows | Evidence |
|---|---:|---|
| Linked | 112 | 112 distinct occurrence matches, zero unmatched |
| Candidate | 93 | 89 applied-together and four port-name assumptions, no resolved credit |
| Unknown | 227 | 180 needs-render, 45 target-not-in-tree and two unreadable |

The 432 public rows include fan-out. By declaration, 92 of 92 G3 sites
matched (37 resolved and 55 unknown) and 111 of 246 other native sites
matched. Of 135 differences, 87 sites emitted candidates. The other 48
were Service selectors where the older oracle assumes the default namespace.
Under LP2-235 the reader requires placement evidence. There were also 88
extra sites (69 route backends, 13 Secret references and six service
accounts). One subject reported a partial tree. The graph comparison
retains these differences. A candidate cannot consume a confirmed match.

## Embedded reference lines and current matrix (2027-01-01)

This replay used `47f3c17a6` plus the embedded reference change in this
commit. The original measurements above stay on record. The Kubernetes
reader now keeps the local reference's declared edge and places it in
the manifest alongside its source node. Distinct documents with the same
object and data names no longer multiply those references. Literal block
lines retain their offsets. Encoded and quoted values point to the value
line. A folded scalar without a physical line map keeps the edge and
reports line zero.

In the kube-prometheus subject, `grafana-dashboardDefinitions.yaml`
gained 1,164 located `uses_variable` references and
`alertmanager-secret.yaml` gained four located `receiver` references.
The endpoint multisets were unchanged. The line audit requires a Grafana
variable use with the exact identifier, or the matching receiver value at
the receiver key. All 1,168 references passed. No other result field in
either file changed. All 116 Service selectors still matched including
their line numbers. One templated manifest remains incomplete.

| Scope | Agreed files | Selected | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| Manifest reference-line files | 514 | 527 | 8 | 4 |

The six public graph responses and both the graph and range counts were
byte-identical to the expanded replay above. The matrix's
`resolved_link_sites` measure puts all 93 candidates in the ungraded
column. Its denominator includes candidate and unknown rows. The previous
372/470 result used the earlier namespace rule and source inventory.

| Scope | Linked and agreed | Selected | Unknown | Ungraded | Disagreed |
|---|---:|---:|---:|---:|---:|
| Whole link sites | 112 | 432 | 227 | 93 | 0 |

Repeat the Replay procedure above with the expanded native projection,
the LP2-164 range argument and `public-refline-inventory.py`. Run each
`*_test.py` under `calibration/oracles/kubernetes/lx21` directly with
`python3 -IB`. The controls include omitted selectors, shifted lines,
reused range marks, invented port matches and candidate promotion.
`TestKubernetesEmbeddedReferenceLines` exercises the public Go reader
with LF and CRLF. Its companion tests cover base64, repeated names and
folding. The two matrix cells remain partial.

## Expanded declaration audit (2027-01-01)

The independent decoder now covers the 88 extra sites in the earlier
replay. All 246 previous non-G3 declarations survived the expansion. The
G3 records, 733 object projections, eight refusals and six public graph
responses reproduced byte for byte. This first replay used a development
build from the Helm worktree. The clean replay below verifies the result
on a commit-stamped binary.

| Added sites | Count | Needs render | Target outside tree | Unreadable |
|---|---:|---:|---:|---:|
| Gateway Service backends including one mirror | 69 | 63 | 6 | 0 |
| Ingress TLS Secrets | 8 | 2 | 6 | 0 |
| Pod volume Secrets | 5 | 5 | 0 | 0 |
| Deprecated service account fields | 6 | 4 | 0 | 2 |

The two unreadable fields are explicitly empty. Custom backends and
ServiceImport do not count as core Services. The replay makes no claim
about cross-namespace permission or the result of applying a manifest.

Run `native-g3.py`, `compare-graph.py` and `public-refline-inventory.py`
in the replay above. The last step independently compares the owner, edge,
line and target name or unreadable marker, consuming each occurrence once.
All 218 named sites matched, including 16 port names and the two unreadable
markers. All 116 selector maps and key lines matched. Together with the
92 G3 sites this accounts for 426 declarations. The file reading remains
514/527, with eight native refusals, four dispatch exclusions and one
incomplete input.

The original graph rule agreed at 92/92 G3 and 199/334 other declarations.
The 135 remaining differences were unchanged. At 87 declarations the
reader emitted 93 candidates after fan-out. These comprise 51 selectors,
31 service account declarations, one Secret reference and four target
ports before fan-out. The remaining 48 selectors need placement evidence
under LP2-235. The original comparison inferred a default namespace and
expected 47 selectors to resolve and one to have no target. All 135
sources omit the namespace. The linked share stays 112/432. Candidates
earn no confirmed credit.

## Placement under LP2-218 and LP2-235 (2027-01-01)

This supplemental comparison keeps the original default-namespace rule
and its 135 differences visible in `native-tree-residue.json`. It grades
all 426 declarations independently of which sites previously differed.
Rerun `native-g3.py` to capture the plain Kustomization resources, then
`compare-graph.py`. The second comparison writes `placement-residue.json`.
It was empty. The previous declarations, original residue, native refusals
and public responses reproduced byte for byte.

| Rule | Exact rows | Qualification |
|---|---:|---|
| Declared identity and scope | 112 | Confirmed |
| LP2-235 | 89 | Candidate, applied together |
| LP2-218 | 4 | Candidate, port name |
| No conclusive binding | 227 | Unknown, including the exact reason |

The only Kustomization in these scopes lists ten local files and has no
transforms. The comparison refuses a missing or duplicated decode, patches,
relabeling and resources outside the plain file set. All 89 applied-together
endpoints were in the same file as their source. Cross-file grouping was
exercised by controls. The four port candidates crossed files. Each needed
both a matching label selector and a declared port name. None of the 48
unplaced Service selectors with a `needs-render` result had such placement
evidence. Nothing here proves the rendered namespace. A candidate counts
only for its own strategy, endpoint and occurrence.

The pinned distribution parser again matched all 1,176 image facts at 196
sites. Two templated owners and six parts from a refused input remain
outside that comparison. The controls include an explicitly written
default namespace, mutated and duplicated endpoints, and a duplicate
Kustomization decode masking a missing one.

## Clean replay and identity accounting (2027-01-01)

Built `./cmd/fathom-lang` at `7e131f29425957c4c690a6012461770fc905064f`
with Go 1.27.3 on darwin/arm64, `CGO_ENABLED=0`, `-trimpath` and
`-ldflags='-s -w'`. Build metadata recorded `vcs.modified=false`. The
260 non-standard dependencies and 54,244,978 bytes were unchanged from
the earlier standalone build. The comparison programs stay outside the
binary. The public `extract`, `links` and `capabilities` commands supplied
the observations. Repeating all four comparison steps above reproduced
the link and line figures, image counts, native declarations, graph outputs
and original residue.

Run `compare-g3.py` with the object and refusal files present. It requires
the workload symbol and its own group, version, kind, name and written
namespace at the corresponding YAML lines. An absent namespace stays
absent. An empty API group still needs an explicit group fact.

| Native object disposition | Count |
|---|---:|
| Exact identity and field lines | 729 |
| Templated Pod name, incomplete with a matching document line | 1 |
| Gatekeeper dispatch | 2 |
| Unnamed Kustomization routed to Kustomize | 1 |
| Total | 733 |

No comparable identity was missing or extra and no identity fields were
orphaned. Three more workload symbols came from files kubectl refused.
Their YAML ranges could be checked, but they receive no native identity
credit. This accounts for the 732 emitted workloads. The eight native
refusals remain in the file denominator.

The [LX-32a resource reading](lx-32-kubernetes-resources.md) grades
43,477 YAML value-class and span rows on these pins. The [LP2-48a
environment comparison](../library-platform/lp2-48a-kubernetes-env.md)
grades container slots separately. The [JSON ceiling](lx-32b-kubernetes-json.md)
and combined resource parity remain separate obligations.

## Public image inventory (2027-01-01)

Kubernetes inventory records agreed on 512/527 files, with 8 native rejections and 4 outside dispatch.

The same clean standalone binary at `7e131f294` read the six temporary
trees in `compare-images.py` with `inventory -root`. Kubectl v1.36.1,
the YAML position tool and distribution/reference v0.6.0 supply the
expected rows. Each file must have a complete read and the same multiset
of workload owners, anchor facts, lines, written references, registries,
repositories, pin classes and value classes. The reference includes its
written tag and digest. The tool saves each response and its differences
in the scratch directory as `inventory-N.json` and `inventory-residue-N.json`.

Of the 514 complete files in scope, 349 had no images on either side.
**163 of 165 image-bearing files matched exactly.** All 194 literal
occurrences matched, including 118 tagged, 73 untagged and three digest
references. Two placeholders, `<YOUR-CONTAINER>` and `<image_url>`,
had the correct line and unknown classes. Inventory withheld both strings.
They count as differences against the written references, giving 194/196
exact occurrences. The image facts comparison above grades only the six
parsed fields and therefore agrees on those two sites too.

The remaining in-scope file disclosed a templated owner. It earns no
agreement for either of its two image sites. Native refusals take precedence
over dispatch exclusions and include one additional product image. All
527 paths remain in the denominator. The control suite changes a moving
tag to a digest, shifts the line, changes the owner, omits an occurrence
and duplicates one. Each mutation loses file credit. No image was pulled.

For a Pod named `worker`, changing the image on line 7 of `worker.yaml`
from `demo@sha256:` followed by 64 lowercase a characters to `demo:latest`
produced one changed image in `review OLD NEW`, with digest to tag
and `weakened=yes`. The command `sbom -root NEW` emitted one container
component with version `latest` and an occurrence at that line. These
controls exercise both consumers. Neither view has a Kubernetes corpus
reading here, so both remain unmeasured.
