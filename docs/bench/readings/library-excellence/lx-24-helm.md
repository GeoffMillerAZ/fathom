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

The parity ledger tracks Helm inputs and emitted reference lines under the open evidence remainder of LX-24.
