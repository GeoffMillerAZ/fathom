package names

import rego.v1

workloads := {"Deployment", "DaemonSet"}

listed if input.kind == workloads[_]

member if input.kind in workloads

local if {
	wanted := ["Pod", "Job"]
	input.kind == wanted[_]
}

called if {
	is_secret
	input.kind == "Secret"
}

through if is_secret

is_secret if input.kind == "Secret"

called_function if {
	labelled(input.metadata)
	input.request.kind.kind == "Service"
}

labelled(m) if m.labels.app
