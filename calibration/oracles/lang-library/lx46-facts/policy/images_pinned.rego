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
