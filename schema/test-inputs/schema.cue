// Package testinputs is the schema of the file that fathom-lang affected
// reads with -declared.
package testinputs

#Declared: close({
	schema_version: 1
	// Environment names that a test reads and that cannot change its result.
	env_ignored?: [...#EnvName]
	// Keyed by the folder of a test package, from the tree root.
	packages: [string]: #Package
})

#Package: close({
	// A path from the tree root. One that ends in / covers all below it.
	reads?: [...string & !=""]
	// A programs key, even empty, declares what the tests start.
	programs?: [string]: string
	env?: [...#EnvName]
})

#EnvName: string & =~"^[^= \t\r\n]+$"
