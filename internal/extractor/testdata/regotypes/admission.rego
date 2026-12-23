package admission

import rego.v1

default allow := false

deny contains "pod" if {
	input.kind == "Pod"
}

deny contains "deploy" if {
	"Deployment" = input.request.kind.kind
}

workload if input["kind"] in {"DaemonSet", "StatefulSet"}

aliased if {
	obj := input.request.object
	obj.kind == "Service"
}

either := "a" if {
	input.kind == "Job"
} else := "b" if {
	input.kind == "CronJob"
}

open if {
	input.metadata.name == "x"
}

helped if is_pod

is_pod if input.kind == "Pod"

negated if not input.kind == "Pod"

mocked if {
	is_pod with input.kind as "Pod"
}

computed if {
	wanted := {k | k := data.kinds[_]}
	input.kind in wanted
}

checked if {
	every c in input.spec.containers {
		c.image == input.kind
	}
}

secretive if input.kind in {"Pod", "not a kind"}
