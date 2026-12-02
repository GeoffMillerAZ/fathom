LX-21 verdict: PARTIAL

The pinned Kubernetes oracle agrees on 92 G3 declaration targets and their 92 source lines.
The graph comparison matched 372 of 470 public link rows, with 97 explicit unknowns and one
Service selector target outside native decode. The reader supplies no workload end lines.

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

## In-tree outcomes

The pinned source graph uses kubectl object identities and k8s.io/apimachinery v0.37.0 label
matching. The existing Service selector retains its default namespace and empty selector rules.
Other scoped references and selectors require declared scope. The tree view consults no cluster.
Selector keys and values follow the pinned Kubernetes label syntax. Accepted siblings retain their
source references in partial files. A matching object in an incomplete target file remains unreadable.

| Scope | Linked and agreed | Selected | Unknown | Ungraded | Disagreed |
| --- | ---: | ---: | ---: | ---: | ---: |
| G3 declarations | 37 | 92 | 55 | 0 | 0 |
| Service selectors and existing name references | 159 | 202 | 42 | 1 | 0 |
| Whole link sites | 372 | 470 | 97 | 1 | 0 |

The first two rows group outcomes by source declaration. The whole-capability row counts each
public link row, including each linked endpoint of a selector that matches several objects. The
97 unknown rows consist of 70 `needs-render` and 27 `target-not-in-tree` outcomes. Kubectl refused
the target file of the ungraded selector. The bounded tree walk disclosed one partial subject
read. The replay reconciles the scoring input against the original public command response.
The omission controls reject a missing endpoint and a missing edge family.

T12 sets Kubernetes file dependencies to not applicable. A manifest has no file loader. Selectors and name references couple cluster objects and remain link evidence. Revisit when a consumer needs file impact from object coupling that the links view cannot serve.

## Manifest reference lines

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
| Manifest reference-line files | 512 | 527 | 8 | 4 |

Native refusals are classified before dispatch misses. The full reference-line capability
remains partial. Run public-refline-inventory.py with the scratch directory, candidate and position tool
to reproduce the location and token audit.

## Workload spans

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
