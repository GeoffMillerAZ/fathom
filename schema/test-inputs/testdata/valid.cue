package testdata

import testinputs "github.com/geoffmilleraz/fathom/schema/test-inputs:testinputs"

valid: testinputs.#Declared & {
	schema_version: 1
	env_ignored: ["HOME"]
	packages: "pkg/app": {
		reads: ["docs/", "go.mod"]
		programs: git: "2"
		env: ["HOME", "MODE"]
	}
}
