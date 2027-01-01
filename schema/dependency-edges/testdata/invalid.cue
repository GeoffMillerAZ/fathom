package dependencyedges

// These negative examples are compiled individually by TestDependencyEdgeSchema.
// case: {schema_version: 1, unexpected: true, files: []}
// case: {schema_version: 1, files: [{path: "/absolute.go", dialect: "go", measured: true, trusted: false, complete: true, edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "sub/../x.go", dialect: "go", measured: true, trusted: false, complete: true, edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: false, complete: true, edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: true, edges: null, unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: true, edges: [], unknowns: [{from: "main.go", code: "parse-error", raw: "", line: 1, decidable_by: []}]}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: false, edges: [], unknowns: [{from: "main.go", code: "invented", raw: "", line: 1, decidable_by: []}]}]}
// case: {schema_version: 1, files: [{path: "gen.py", dialect: "python", measured: true, trusted: false, complete: true, edges: [], unknowns: [{from: "gen.py", code: "outside-tree", raw: "generated", line: 1, decidable_by: ["lockfile", "toolchain"]}]}]}
// case: {schema_version: 1, files: [{path: "gen.py", dialect: "python", measured: true, trusted: false, complete: false, edges: [], unknowns: [{from: "gen.py", code: "outside_tree", raw: "generated", line: 1, decidable_by: ["lockfile"]}]}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: false, edges: [], unknowns: [{from: "main.go", code: "parse-error", raw: "", line: 1, decidable_by: ["guesses"]}]}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: false, edges: [{from: "main.go", kind: "import", raw: "", to: "go:https://example.org", resolution: "external", package_withheld: "unpinned", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "other.go", kind: "include", raw: "", to: "input.txt", resolution: "file", version: "", line: 1, provenance: "declared"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "external", package_withheld: "unpinned", version: "", line: 2, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "go1.27.4", line: 2, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "mod/p", to: "go:mod/p", resolution: "runtime", version: "", line: 2, provenance: "declared"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "python", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "declared"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "extension"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "src/lib.rs", dialect: "rust", measured: true, trusted: false, complete: true, edges: [{from: "src/lib.rs", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, edges: [{from: "main.go", kind: "import", raw: "std", to: "rust:std", resolution: "runtime", version: "", line: 2, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "src/lib.rs", dialect: "rust", measured: true, trusted: false, complete: true, edges: [{from: "src/lib.rs", kind: "import", raw: "serde", to: "rust:serde", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "src/lib.rs", dialect: "python", measured: true, trusted: false, complete: true, edges: [{from: "src/lib.rs", kind: "import", raw: "std", to: "rust:std", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, supplied_resolver: true, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:encoding/json/v2", resolution: "runtime", version: "", line: 2, provenance: "extension"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: false, trusted: true, complete: true, supplied_resolver: false, edges: [{from: "main.go", kind: "import", raw: "fmt", to: "go:fmt", resolution: "runtime", version: "", line: 2, provenance: "extension"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "src/lib.rs", dialect: "rust", measured: true, trusted: false, complete: true, supplied_resolver: true, edges: [{from: "src/lib.rs", kind: "import", raw: "std", to: "rust:std", resolution: "runtime", version: "", line: 1, provenance: "extension"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: true, edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: true, complete_kinds: ["embed", "import"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: ["import", "embed"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: ["config-ref", "import"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: ["import"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: [], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.js", dialect: "javascript", measured: true, trusted: false, complete: false, complete_kinds: ["embed", "import"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: false, trusted: false, complete: false, complete_kinds: ["embed", "import"], edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: ["embed", "import"], edges: [], unknowns: [{from: "data.json", code: "parse-error", raw: "", line: 0, decidable_by: []}]}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, edges: [], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "data.json", dialect: "json", measured: true, trusted: false, complete: false, complete_kinds: ["embed", "import"], edges: [{from: "data.json", kind: "embed", raw: "asset.bin", to: "asset.bin", resolution: "file", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "p/m.py", dialect: "python", measured: true, trusted: false, complete: true, edges: [{from: "p/m.py", kind: "import", raw: "", to: "p/__init__.py", resolution: "file", version: "", line: 0, provenance: "builtin", implied: false}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "p/m.py", dialect: "python", measured: true, trusted: false, complete: true, edges: [{from: "p/m.py", kind: "import", raw: "p", to: "p/__init__.py", resolution: "file", version: "", line: 0, provenance: "builtin", implied: true}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "p/m.py", dialect: "python", measured: true, trusted: false, complete: true, edges: [{from: "p/m.py", kind: "import", raw: "", to: "p/__init__.py", resolution: "file", version: "", line: 3, provenance: "builtin", implied: true}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "a_linux.go", dialect: "go", measured: true, trusted: false, complete: true, edges: [{from: "a_linux.go", kind: "import", raw: "p", to: "p", resolution: "directory", version: "", line: 3, provenance: "builtin", build_tagged: false}], unknowns: []}]}
// export: {declared_edges: []}
// export: [{from: {ecosystem: "repo", name: "main.go"}, to: {ecosystem: "go", name: "https://example.org"}}]
// export: [{from: {ecosystem: "repo", name: "../main.go"}, to: {ecosystem: "repo", name: "input.txt"}}]
// export: [{from: {ecosystem: "repo", name: "main.go"}, to: {ecosystem: "repo", name: "input.txt", version: "1"}}]

// A Node runtime arc is a node: name in a JavaScript or TypeScript file.
// case: {schema_version: 1, files: [{path: "main.js", dialect: "javascript", measured: true, trusted: false, complete: true, edges: [{from: "main.js", kind: "import", raw: "", to: "npm:fs", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.ts", dialect: "typescript", measured: true, trusted: false, complete: true, edges: [{from: "main.ts", kind: "import", raw: "", to: "go:fmt", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.js", dialect: "javascript", measured: true, trusted: false, complete: true, edges: [{from: "main.js", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "24", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.js", dialect: "javascript", measured: true, trusted: false, complete: true, edges: [{from: "main.js", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "", line: 1, provenance: "pack"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.ts", dialect: "typescript", measured: true, trusted: false, complete: true, edges: [{from: "main.ts", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "", line: 1, provenance: "extension"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "m.py", dialect: "python", measured: true, trusted: false, complete: true, edges: [{from: "m.py", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}
// case: {schema_version: 1, files: [{path: "main.go", dialect: "go", measured: true, trusted: false, complete: true, edges: [{from: "main.go", kind: "import", raw: "", to: "node:fs", resolution: "runtime", version: "", line: 1, provenance: "builtin"}], unknowns: []}]}

// An archive attested by a resolver needs file-level disclosure.
// case: {schema_version:1, files:[{path:"app.go", dialect:"go", measured:false, trusted:true, complete:true, edges:[{from:"app.go", kind:"import", raw:"lib.test/m/p", to:"go:lib.test/m+lib.test/m/p", resolution:"external", package_url:"pkg:golang/lib.test/m@v1.0.0#p", version:"v1.0.0", line:1, provenance:"extension"}], unknowns:[]}]}
// A disclosure does not admit a package outside the Go archive grammar.
// case: {schema_version:1, files:[{path:"app.go", dialect:"go", measured:false, trusted:true, complete:true, supplied_resolver:true, edges:[{from:"app.go", kind:"import", raw:"lib.test/m/-p", to:"go:lib.test/m+lib.test/m/-p", resolution:"external", package_withheld:"target-shape", version:"v1.0.0", line:1, provenance:"extension"}], unknowns:[]}]}
// export: [{from: {ecosystem: "repo", name: "app/m.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}, implied: false}]
// export: [{from: {ecosystem: "repo", name: "app/m.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}, implied: "yes"}]
// export: [{from: {ecosystem: "repo", name: "../m.py"}, to: {ecosystem: "repo", name: "app/__init__.py"}, implied: true}]
// export: [{from: {ecosystem: "repo", name: "app/m.py"}, implied: true}]

// Go kind-scoped completeness has a closed shape.
// Refuse another dialect.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"python","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse no unknowns.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[],"unknowns":[]}]}
// Refuse a scope wider than the admitted pair.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["build-input","embed","import"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse an unsorted pair.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["import","embed"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse scalar completeness.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":true,"complete_kinds":["embed","import"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse no measured or trusted evidence.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":false,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse evidence from a supplied resolver.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}],"supplied_resolver":true}]}
// Refuse an unknown outside the closed set.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[],"unknowns":[{"code":"outside-tree","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse an unresolved import.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[{"from":"app.go","kind":"import","raw":"missing","to":"","resolution":"unknown","version":"","line":1,"provenance":"builtin"}],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse an unresolved embed.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[{"from":"app.go","kind":"embed","raw":"missing","to":"","resolution":"unknown","version":"","line":1,"provenance":"builtin"}],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse an external import without an archive pin.
// case: {"schema_version":1,"files":[{"path":"app.go","dialect":"go","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[{"from":"app.go","kind":"import","raw":"example.org/m/p","to":"go:example.org/m+example.org/m/p","resolution":"external", "package_withheld":"unpinned","version":"","line":1,"provenance":"builtin"}],"unknowns":[{"code":"unsupported-construct","raw":"p_linux.go","line":0,"decidable_by":["toolchain"],"from":"app.go"}]}]}
// Refuse a package URL on an edge without a version.
// case: {schema_version:1, files:[{path:"app.js", dialect:"javascript", measured:false, trusted:true, complete:false, edges:[{from:"app.js", kind:"import", raw:"a", to:"npm:a", resolution:"external", version:"", line:1, provenance:"builtin", package_url:"pkg:npm/a"}], unknowns:[{from:"app.js", code:"external-unpinned", raw:"a", line:1, decidable_by:[]}]}]}
// The reader must supply one package identity result, even on an unpinned import.
// edge: {from:"app.js", kind:"import", raw:"a", to:"npm:a", resolution:"external", version:"", line:1, provenance:"builtin"}
// edge: {from:"app.js", kind:"import", raw:"a", to:"npm:a", resolution:"external", version:"1.0.0", line:1, provenance:"builtin"}
// edge: {from:"app.js", kind:"import", raw:"a", to:"npm:a", resolution:"external", version:"1.0.0", line:1, provenance:"builtin", package_url:"pkg:npm/a@1.0.0", package_withheld:"unpinned"}
// edge: {from:"app.js", kind:"import", raw:"./a.js", to:"a.js", resolution:"file", version:"", line:1, provenance:"builtin", package_withheld:"unpinned"}
