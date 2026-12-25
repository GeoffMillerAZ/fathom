package testdata

// Each field here breaks the schema, so cue vet of this file with it fails:
// an unknown key, and an env name that holds a value.
//
// invalid: testinputs.#Declared & {
// 	schema_version: 1
// 	packages: "pkg/app": {
// 		writes: ["docs/"]
// 		env: ["MODE=1"]
// 	}
// }
