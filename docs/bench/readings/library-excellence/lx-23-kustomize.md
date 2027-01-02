LX-23 verdict: PARTIAL

**Verdict.** All source-declaration counts matched on 57 of 58 pinned inputs. One input was rejected by the native decoder. All 148 comparable scalar resource, base and component spans agreed. The scoped comparison also matched each local path declaration, remote disclosure, identity transformer value and explicit patch-selector value. All 144 native-attested effective file endpoint pairs matched. Patch and replacement targets remain open.

# LX-23 Kustomize

## Source declarations

The exact Git pins and scopes are in the [five-subject oracle registration](../../../../calibration/oracles/kustomize/pins.json). Kustomize API v0.21.1 supplied native typed declaration counts and selectors, and its matching kyaml supplied scalar positions. The comparator verifies the selected working bytes against the pinned Git tree objects and feeds both tools copies of those blobs. The public door emitted structured declaration keys without opening a sibling.

| Selected | Native decodable | All family counts agree | Scalar spans exact / eligible |
| ---: | ---: | ---: | ---: |
| 18 | 18 | 18 | 29 / 29 |
| 4 | 3 | 3 | 34 / 34 |
| 7 | 7 | 7 | 13 / 13 |
| 8 | 8 | 8 | 17 / 17 |
| 21 | 21 | 21 | 55 / 55 |
| 58 | 57 | 57 | 148 / 148 |

The typed population contained 135 resources, one base, 12 components, 50 patches, 16 identity transformers, four label transformer entries and four ConfigMap generator declarations. The pinned inputs contain no replacements or Secret generators. A synthetic declaration fixture verifies their selector and field-path shapes against typed native output. It also verifies that external resource paths, Helm charts and custom generators have reasons rather than fabricated repository paths. The fixture covers exact facts and positions and holds the incumbent product output byte-identical. A separate native and product fixture holds the ConfigMap and Secret generator declarations, with typed unknowns and no literal values in the product output.

| Record projection | Matched | Missing | Extra |
| --- | ---: | ---: | ---: |
| Local resource, base and component path, list index and line | 146 | 0 | 0 |
| Remote declaration list index, line and reason | 2 | 0 | 0 |
| Identity transform key and value | 16 | 0 | 0 |
| Explicit patch selector key and value | 26 | 0 | 0 |

Run `go -C calibration/oracles/kustomize build -o <scratch>/lx23-native ./lx23`, then
`python3 calibration/oracles/kustomize/lx23/compare.py <cache> <scratch>/lx23-native <fathom-lang>`
from the repository root. `<cache>` comes from the existing oracle preparation. The three comparator
tests change selectors, path identity, lines and transform values with fixed counts, detect duplicate records
and reject modified working bytes before either tool runs.

Scalar span grading covers single-line resource, base and component nodes. Patch maps, generator and image maps, and whole-document spans are outside that comparison. Source count agreement does not grade their exact fields on the corpus or the effective graph.

## Written external inputs

Kustomize inventory records agreed on 57/58 files, with 1 native rejection and 0 outside dispatch.

Five decoded files declared inputs. The other 52 decoded files agreed on an empty
inventory. The native rejection stays in the denominator. Each comparison preserves
multiplicity and checks kind, file, source field, owner, line, pin class and the
reference allowed to leave the inventory. The source remains unrendered.

| Written input | Native | Matched |
| --- | ---: | ---: |
| Image with a tag | 14 | 14 |
| Image with unknown pin | 24 | 24 |
| Remote file with unknown pin | 3 | 3 |
| Total | 41 | 41 |

The preceding reader matched 27 of 41 records. It called all 14 written tags
unknown. Twelve renames inherit their version, eleven suffixes need the old tag
and one abbreviated digest fails validation. Those 24 pins remain unknown. The
three remote files include a patch. No remote URL or replacement value is
needed in the inventory. Removing the 38 new classification facts and restoring
the 14 previous unknown classes made the two extraction and inventory reports
equal for all 58 files.

The five pins contain no valid digest overrides or chart declarations. A separate
control matched eleven records, including two digest overrides, a legacy image tag
and a chart. Its CycloneDX bill remained incomplete. This control grades
neither review findings nor component coverage. The comparison test rejects a moving tag reported as a digest.
The reader tests also keep two same-line overrides of the same name unknown.

Build the image parser from `calibration/oracles/kubernetes/lx21/image-oracle.go.txt`
as a scratch Go file using the pinned `calibration/oracles/deps-docker` module
(distribution/reference v0.6.0). Reuse the native command above and run
`python3 calibration/oracles/kustomize/lx23/inputs.py <cache> <scratch>/lx23-native <image-parser> <fathom-lang>`.
Kustomize supplies the typed declarations, kyaml supplies the lines and the
image parser validates the written components separately. No chart expansion,
image rewrite, registry lookup or patch target is graded by this comparison.

## Effective file endpoints

The pinned Kustomize v5.8.1 oracle built 40 roots and attested 148 effective references.
The product joins source facts within the local tree. It does not invoke Kustomize. The
comparison verifies the native graph receipts and both tracked-set manifests against
the pinned subjects, then compares exact source and target file paths.

| Subject | Native file pairs | Matched | Missing | Extra in effective roots |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 32 | 32 | 0 | 0 |
| 2 | 34 | 34 | 0 | 0 |
| 3 | 11 | 11 | 0 | 0 |
| 4 | 13 | 13 | 0 | 0 |
| 5 | 54 | 54 | 0 | 0 |
| Pooled | 144 | 144 | 0 | 0 |

The 144 pairs include 35 Kustomization targets and 109 leaf-file targets. The native
build excluded one remote closure, one build failure, one native-decode rejection and
nine components without valid contexts. Three product path links originated outside
the native effective roots. Paths below are relative to the pinned subject checkout.

| Subject | Source | Target |
| ---: | --- | --- |
| 1 | `transformerconfigs/images/kustomization.yaml` | `transformerconfigs/images/resources.yaml` |
| 5 | `kustomize/components/shopping-assistant/kustomization.yaml` | `kustomize/components/shopping-assistant/shoppingassistantservice.yaml` |
| 5 | `kustomize/components/without-loadgenerator/kustomization.yaml` | `kustomize/components/without-loadgenerator/delete-loadgenerator.patch.yaml` |

The bounded walk separately skipped `docs/img/online-boutique-frontend-1.png` in
subject 5 at the file byte limit. All native endpoint pairs for that subject were
observed. The skip emitted no link site.

Run `python3 -B calibration/oracles/kustomize/lx23/compare_graph.py <cache> <fathom-lang> <scratch>`
after preparing the pinned native graph receipts as documented in the existing oracle.

## Object selector scope

The local native control verifies a component patch, prefix and suffix renaming,
label selector rewrite and a replacement that copies the transformed name. Removing
the patch and replacement independently proves their effects. The library exposes
the declaration fields and leaves object targets explicitly unknown until the
standalone manifest result carries full object identity and the oracle attests
object targets within each context.

Legacy strategic patch scalars are decoded as YAML before path classification.
Inline collections are withheld from the standalone output, including retained
partial documents. A scalar supplied in place of the list is withheld and
disclosed as an invalid shape. A literal filename can contain bracketed words,
an initial `@` or a literal `#`. Pinned native builds independently verify
those file forms. Their file endpoints and object-target unknowns stay distinct.

The pinned population contains no replacement declarations. Its 50 patch target
sites all have explicit unknowns in the joined view: 27 `needs-render`, 12
`unreadable`, nine `ambiguous` across applicable contexts and two `remote`.
The native evidence establishes file endpoints and does not attest the rendered
object target of those sites.
Generators, opaque identity-changing transforms and incomplete input closures
leave affected links unknown with a reason.

T13 stopped the offline object-target step after seven review rounds. Fixture-only
target agreement added zero agreeing sites to the pinned corpus. The trial moved
from 144/214 overall at LAND-45 to 144/232 with extra unresolved sites. The
measured ceiling remains the LAND-45 partial result at 144/214 overall and
144/144 native file endpoints. Eligible patch and replacement object targets
remain explicit `needs-render` unknowns. LX-R18 records the conditions to revisit
the step with the plain-subset rule.

The full public replay matched 144 of 214 emitted link sites. The comparator
reconciles the scored rows by occurrence against the original command response.
Its controls omit one row and a whole unknown edge family from the scoring
input and require both omissions to fail reconciliation.

| Scope | Resolved and agreed | Selected | Unknown | Ungraded | Disagreed |
| --- | ---: | ---: | ---: | ---: | ---: |
| Whole link sites | 144 | 214 | 67 | 3 | 0 |

| Status | Edge | Reason | Sites |
| --- | --- | --- | ---: |
| Unknown | Patch target | `needs-render` | 27 |
| Unknown | Patch target | `unreadable` | 12 |
| Unknown | Patch target | `ambiguous` | 9 |
| Unknown | Patch target | `remote` | 2 |
| Unknown | Generator | `needs-render` | 4 |
| Unknown | Patch file | `remote` | 1 |
| Unknown | Patch file | `unreadable` | 1 |
| Unknown | Resource file | `remote` | 2 |
| Unknown | Resource file | `target-not-in-tree` | 1 |
| Unknown | Resource file | `unreadable` | 8 |
| Ungraded | File endpoint | Outside effective roots | 3 |
