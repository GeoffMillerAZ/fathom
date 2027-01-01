package dependencyedges

sample: #Batch & {
	schema_version: 1
	files: [
		{
			path:     "main.go"
			dialect:  "go"
			measured: false
			trusted:  false
			complete: false
			edges: [
				{from: "main.go", kind: "config-ref", raw: "go.mod", to: "go.mod", resolution: "file", version: "", line: 0, provenance: "builtin"},
				{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "external", package_withheld: "unpinned", version: "", line: 2, provenance: "builtin"},
			]
			unknowns: [
				{from: "main.go", code: "unmeasured-reader", raw: "", line: 0, decidable_by: []},
				{from: "main.go", code: "external-unpinned", raw: "fmt", line: 2, decidable_by: []},
			]
		},
		{
			path:     "gen.py"
			dialect:  "python"
			measured: true
			trusted:  false
			complete: false
			edges: []
			unknowns: [
				{from: "gen.py", code: "outside-tree", raw: "generated", line: 1, decidable_by: ["lockfile", "toolchain"]},
			]
		},
		{
			path:     "solo.go"
			dialect:  "go"
			measured: false
			trusted:  true
			complete: true
			edges: []
			unknowns: []
		},
		{
			path:     "pkg/m.py"
			dialect:  "python"
			measured: true
			trusted:  false
			complete: true
			edges: [{from: "pkg/m.py", kind: "import", raw: "", to: "pkg/__init__.py", resolution: "file", version: "", line: 0, provenance: "builtin", implied: true}]
			unknowns: []
		},
		{
			path:     "app/a_linux.go"
			dialect:  "go"
			measured: true
			trusted:  false
			complete: true
			edges: [{from: "app/a_linux.go", kind: "import", raw: "", to: "app", resolution: "directory", version: "", line: 0, provenance: "builtin", implied: true, build_tagged: true}]
			unknowns: []
		},
		{
			path:     "pinned.go"
			dialect:  "go"
			measured: false
			trusted:  true
			complete: true
			edges: [{from: "pinned.go", kind: "import", raw: "example.org/lib", to: "go:example.org/lib", resolution: "external", package_withheld: "target-shape", version: "v1.0.0", line: 2, provenance: "builtin"}]
			unknowns: []
		},
		{
			path:     "runtime.go"
			dialect:  "go"
			measured: false
			trusted:  true
			complete: true
			edges: [
				{from: "runtime.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "builtin"},
				{from: "runtime.go", kind: "import", raw: "bytes", to: "go:bytes", resolution: "runtime", version: "", line: 0, provenance: "declared"},
			]
			unknowns: []
		},
		{
			path:     "main.js"
			dialect:  "javascript"
			measured: true
			trusted:  false
			complete: true
			edges: [{from: "main.js", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "", line: 1, provenance: "builtin"}]
			unknowns: []
		},
		{
			path:     "main.ts"
			dialect:  "typescript"
			measured: true
			trusted:  false
			complete: true
			edges: [{from: "main.ts", kind: "import", raw: "", to: "node:test/reporters", resolution: "runtime", version: "", line: 1, provenance: "declared"}]
			unknowns: []
		},
		{
			path:     "src/lib.rs"
			dialect:  "rust"
			measured: true
			trusted:  false
			complete: true
			edges: [{from: "src/lib.rs", kind: "import", raw: "std", to: "rust:std", resolution: "runtime", version: "", line: 1, provenance: "builtin"}]
			unknowns: []
		},
		{
			path:              "resolver.go"
			dialect:           "go"
			measured:          false
			trusted:           true
			complete:          true
			supplied_resolver: true
			edges: [
				{from: "resolver.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "extension"},
				{from: "resolver.go", kind: "import", raw: "example.org/lib/pkg", to: "go:example.org/lib+example.org/lib/pkg", resolution: "external", package_url: "pkg:golang/example.org/lib@v1.0.0#pkg", version: "v1.0.0", line: 3, provenance: "extension"},
			]
			unknowns: []
		},
		{
			path:     "data.json"
			dialect:  "json"
			measured: true
			trusted:  false
			complete: false
			complete_kinds: ["embed", "import"]
			edges: []
			unknowns: []
		},
		{
			path:     "declared.json"
			dialect:  "json"
			measured: true
			trusted:  false
			complete: false
			edges: [{from: "declared.json", kind: "import", raw: "entry.js", to: "entry.js", resolution: "file", version: "", line: 1, provenance: "declared"}]
			unknowns: [{from: "declared.json", code: "unsupported-construct", raw: "", line: 0, decidable_by: ["declaration"]}]
		},
	]
}

exchange: #DeclaredExport & [{
	from: {ecosystem: "repo", name: "main.go"}
	to: {ecosystem: "go", name: "fmt"}
}]

// exportBefore has no mark: every export written before the field stays valid.
exportBefore: #DeclaredExport & [
	{from: {ecosystem: "repo", name: "app/m.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}},
	{from: {ecosystem: "repo", name: "main.go"}, to: {ecosystem: "go", name: "example.org/lib"}},
]

// exportMarked adds the optional mark on a pair no written edge supports.
exportMarked: #DeclaredExport & [
	{from: {ecosystem: "repo", name: "app/m.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}, implied: true},
	{from: {ecosystem: "repo", name: "app/n.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}},
]

goScoped: #Batch & {
	schema_version: 1
	files: [{
		path:     "app.go"
		dialect:  "go"
		measured: true
		trusted:  false
		complete: false
		complete_kinds: ["embed", "import"]
		edges: [{from: "app.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "builtin"}]
		unknowns: [{from: "app.go", code: "unsupported-construct", raw: "app_linux.go", line: 0, decidable_by: ["toolchain"]}]
	}]
}
