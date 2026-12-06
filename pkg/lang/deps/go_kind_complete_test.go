package deps

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
)

func TestGoScopedCompleteness(t *testing.T) {
	const base = "package p\n"
	const constraint = "//go:build ignore\n\n"
	tests := []struct {
		name, path, source string
		extra              map[string]string
		marked             bool
		tupleRaw           string
	}{
		{"sibling-target", "p.go", base, map[string]string{"q_linux.go": base}, true, "q_linux.go"},
		{"sibling-constraint", "p.go", base, map[string]string{"q.go": constraint + base}, true, "q.go"},
		{"constrained-other-clause", "p.go", base, map[string]string{"q.go": constraint + "package main\n"}, true, "q.go"},
		{"sibling-invalid-syntax", "p.go", base, map[string]string{"q.go": "package p\nfunc"}, false, "q.go"},
		{"own-target", "p_linux.go", base, nil, true, ""},
		{"own-go-build", "p.go", "//go:build linux\n\n" + base, nil, false, ""},
		{"own-plus-build", "p.go", "// +build linux\n\n" + base, nil, false, ""},
		{"own-target-and-constraint", "p_linux.go", "//go:build linux\n\n" + base, nil, false, ""},
		{"own-malformed-constraint", "p.go", "//go:build (\n\n" + base, nil, false, ""},
		{"malformed-sibling-constraint", "p.go", base, map[string]string{"q.go": "//go:build (\n\n" + base}, true, "q.go"},
		{"own-generate", "p_linux.go", base + "//go:generate echo p\n", nil, false, ""},
		{"own-linkname", "p_linux.go", base + "//go:linkname a b\n", nil, false, ""},
		{"own-import-C", "p_linux.go", base + "import \"C\"\n", nil, false, "C"},
		{"other-clause", "p_linux.go", base, map[string]string{"q.go": "package q\n"}, false, "q.go"},
		{"native-companion", "p_linux.go", base, map[string]string{"p.s": ""}, false, "p.s"},
		{"cgo-sibling", "p_linux.go", base, map[string]string{"q.go": base + "import \"C\"\n"}, false, "q.go"},
		{"constrained-cgo-sibling", "p_linux.go", base, map[string]string{"q.go": "//go:build cgo\n\n" + base + "import \"C\"\n"}, false, "q.go"},
		{"conditional-import-target", "p_linux.go", base + "import _ \"example.org/p/lib\"\n", map[string]string{"lib/q_linux.go": "package lib\n"}, false, "lib/q_linux.go"},
		{"same-tuple-from-both-scans", "p.go", "package main\nimport _ \"example.org/p\"\n", map[string]string{"q_linux.go": "package main\n"}, false, "q_linux.go"},
		{"two-redacted-paths", "p.go", base + "import _ \"example.org/p/lib\"\n", map[string]string{"sibling space_linux.go": base, "lib/target space_linux.go": "package lib\n"}, false, "***"},
		{"workspace-removes-other-unknown", "p_linux.go", base, map[string]string{"go.work": "go 1.26.2\nuse .\n"}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := fstest.MapFS{"go.mod": {Data: []byte("module example.org/p\n\ngo 1.26.2\n")}, tt.path: {Data: []byte(tt.source)}}
			for name, body := range tt.extra {
				tree[name] = &fstest.MapFile{Data: []byte(body)}
			}
			var reader Reader
			file, err := reader.ReadFile(t.Context(), tree, Input{Path: tt.path}, tree[tt.path].Data)
			if err != nil {
				t.Fatal(err)
			}
			if !file.Measured || file.Complete || len(file.Unknowns) == 0 {
				t.Fatalf("wrong scalar evidence: %+v", file)
			}
			var want []Kind
			if tt.marked {
				want = []Kind{KindEmbed, KindImport}
			}
			if !slices.Equal(file.CompleteKinds, want) {
				t.Errorf("complete_kinds = %v, want %v", file.CompleteKinds, want)
			}
			if !slices.ContainsFunc(file.Unknowns, func(u Unknown) bool { return u.Raw == tt.tupleRaw }) {
				t.Errorf("expected unknown operand %q in %+v", tt.tupleRaw, file.Unknowns)
			}
			if tt.name == "same-tuple-from-both-scans" || tt.name == "two-redacted-paths" {
				tally := 0
				for _, u := range file.Unknowns {
					if u.Code == UnknownUnsupportedConstruct && u.Raw == tt.tupleRaw && u.Line == 0 {
						tally++
					}
				}
				if tally != 1 {
					t.Fatalf("expected one deduplicated tuple, got %d: %+v", tally, file.Unknowns)
				}
			}
		})
	}
}

func TestGoScopedCompletenessRequiresBuiltinResolver(t *testing.T) {
	tree := fstest.MapFS{"go.mod": {Data: []byte("module example.org/p\n\ngo 1.26.2\n")}}
	reader, err := New(WithResolver("go", resolverFunc(func(fs.FS, string, string) ([]Edge, *Unknown) { return nil, nil })), TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := reader.ReadFile(t.Context(), tree, Input{Path: "p_linux.go"}, []byte("package p\n"))
	if err != nil || len(file.CompleteKinds) != 0 {
		t.Fatalf("resolver read gained scope: %+v, %v", file, err)
	}
}
