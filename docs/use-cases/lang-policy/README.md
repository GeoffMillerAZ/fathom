# Use standalone facts with a policy engine

Run `fathom-lang facts -root . > facts.json` to get the written facts and
capability states for the tree, its resource records, inventory, direct
dependencies and unresolved links. The document counts deferred link targets
and names its unavailable syntax-check section. A consumer can inspect
`fathom-lang schema facts` for the provisional wire shape.

Add `-values` only when the consumer needs values admitted by the resource
reader. The document retains the source reader's withholding and dependency
trust rules.

Use [the verdict helper](verdict.rego) with a policy you supply. The examples
below are proof fixtures to adapt. A written violation returns `fail` with a
reason. `verdict.assess` returns `unknown` with a reason for all other results.
Conftest exits nonzero for both, using `unknown:` to distinguish unresolved
evidence.

`verdict.assess_cited` can also return `pass`. It takes the coverage families
the policy cites and their coverage records. It passes only when there is no
violation, each cited family has a record and every record reads `vouched`. A
pass has no denial message, so Conftest exits zero on a clean tree. Give the
violations, the families and the records as array or set comprehensions. A
missing input is then empty, and not an undefined call that denies nothing.

The workflow example reads `fathom_policy.allowed_workflow_write_scopes` from
consumer data. The proof fixture uses an empty list. The registry example
reports the measured ceiling of six written registries in 86 Dockerfiles.
It draws no conclusion about a registry the author left unwritten.

## Written base image without a digest

```rego
package images_pinned

import data.fathom.verdict
import rego.v1

base_images := [image |
	some image in input.inventory
	image.kind == "image"
	some file in input.files
	file.path == image.source.path
	file.dialect == "dockerfile"
]

violations := ["literal-base-image-without-digest" |
	some image in base_images
	image.value_class == "literal"
	image.pin_class in {"tag", "untagged"}
]

unknown_reason := "base-image-input-unobserved" if {
	count(base_images) == 0
} else := "base-image-value-not-literal" if {
	some image in base_images
	image.value_class != "literal"
} else := "proof-of-absence-unavailable"

result := verdict.assess(violations, unknown_reason)

deny contains verdict.message(result)
```

## Written workflow write grant

```rego
package limited_workflow_token

import data.fathom.verdict
import rego.v1

allowed := scopes if {
	scopes := data.fathom_policy.allowed_workflow_write_scopes
	is_array(scopes)
	every scope in scopes {
		is_string(scope)
	}
}

permissions := [fact |
	some file in input.files
	file.dialect == "github-actions"
	some fact in object.get(file, "facts", [])
]

forbidden_grant(fact) if {
	fact.key in {"gha.workflow.permissions", "gha.job.permissions"}
	fact.value == "write-all"
}

forbidden_grant(fact) if {
	fact.value == "write"
	parts := split(fact.key, ".")
	count(parts) == 5
	parts[0] == "gha"
	parts[1] in {"workflow", "job"}
	parts[2] == "permissions"
	parts[4] == "grant"
	scopes := allowed
	not parts[3] in scopes
}

violations := ["written-workflow-write-grant" |
	some fact in permissions
	forbidden_grant(fact)
]

unknown_reason := "workflow-allowlist-unobserved" if {
	not is_array(allowed)
} else := "workflow-permissions-unresolved" if {
	some file in input.files
	some gap in object.get(file, "unresolved", [])
	gap.reason == "unsupported-permission-grant"
} else := "proof-of-absence-unavailable"

result := verdict.assess(violations, unknown_reason)

deny contains verdict.message(result)
```

## Written base registry ceiling

```rego
package allowed_base_registry

import data.fathom.verdict
import rego.v1

result := verdict.assess([], "registry-evidence-ceiling")

deny contains verdict.message(result)
```

## No written Kubernetes Secret

This policy cites the `resources` family. A tree passes when no file that
`facts` lists in `coverage` writes a Secret and each of them is `vouched`.
`facts` looks for resources in `.tf`, `.tofu`, `.json`, `.yaml`, `.yml` and
`.template` files. It reads no Kubernetes manifest in JSON, so such a file is
`unvouched` and the tree returns `unknown`. A manifest under any other
extension is not seen, so a pass says nothing about it. A tree with no
coverage record returns `unknown`.

```rego
package no_written_secret

import data.fathom.verdict
import rego.v1

violations := ["written-kubernetes-secret" |
	some file in input.resources
	some resource in file.result.resources
	resource.tool == "kubernetes"
	endswith(resource.type, "/Secret")
]

records := [record | some record in input.coverage]

result := verdict.assess_cited(violations, {"resources"}, records, "resource-coverage-not-vouched")

deny contains verdict.message(result)
```

A policy can also read a `fathom-lang cite` document. Count a claim that
answers `unknown` as a violation, because an answer can be `unknown` while its
coverage is `vouched`.

## Reproduce the policy proof

Use the native commands named in the LX-46 reading. The probe runs the exact
guide fixtures with the same OPA version in both engines and checks typed
verdicts, denial prefixes and the process exit.

`TestFactsPolicyPassesCleanTree` in `cmd/fathom-lang` holds the Kubernetes
example to a recorded OPA run on a clean tree, a tree with a Secret, a tree
with an unread file and a tree with a Secret in JSON. The record is bound to the digests of the helper, the
policy, the trees and the facts read from them, so a change to any of them
fails the test until the run is recorded again. Where `opa` is installed, the
test also evaluates every answer.
