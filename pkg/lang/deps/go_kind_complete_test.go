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
		{"membership-and-inert-generate", "p_linux.go", base + "//go:generate echo p\n", nil, true, ""},
		{"own-linkname", "p_linux.go", base + "//go:linkname a b\n", nil, false, ""},
		{"own-import-C", "p_linux.go", base + "import \"C\"\n", nil, false, "C"},
		{"other-clause", "p_linux.go", base, map[string]string{"q.go": "package q\n"}, false, "q.go"},
		{"native-companion", "p_linux.go", base, map[string]string{"p.s": ""}, false, "p.s"},
		{"cgo-sibling", "p_linux.go", base, map[string]string{"q.go": base + "import \"C\"\n"}, false, "q.go"},
		// K643: the scan classes a target-named sibling by its name before parsing,
		// so one that imports "C" still reads as membership today. Zero marked
		// files on the LX-73g and LX-73c pools have such a sibling (F138-R6).
		{"target-named-cgo-sibling", "p.go", base, map[string]string{"q_linux.go": base + "import \"C\"\n"}, true, "q_linux.go"},
		{"constrained-cgo-sibling", "p_linux.go", base, map[string]string{"q.go": "//go:build cgo\n\n" + base + "import \"C\"\n"}, false, "q.go"},
		{"conditional-import-target", "p_linux.go", base + "import _ \"example.org/p/lib\"\n", map[string]string{"lib/q_linux.go": "package lib\n"}, false, "lib/q_linux.go"},
		{"same-tuple-from-both-scans", "p.go", "package main\nimport _ \"example.org/p\"\n", map[string]string{"q_linux.go": "package main\n"}, false, "q_linux.go"},
		{"two-redacted-paths", "p.go", base + "import _ \"example.org/p/lib\"\n", map[string]string{"sibling space_linux.go": base, "lib/target space_linux.go": "package lib\n"}, false, "***"},
		{"workspace-removes-other-unknown", "p_linux.go", base, map[string]string{"go.work": "go 1.26.2\nuse .\n"}, false, ""},
		{"inert-with-removed-workspace-unknown", "p.go", base + "//go:generate echo p\n", map[string]string{"go.work": "go 1.26.2\nuse .\n"}, false, ""},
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

func TestGoInertDirectiveKindCompleteness(t *testing.T) {
	const packageBody = "package p\nimport _ \"fmt\"\nimport _ \"embed\"\n\n//go:embed asset.txt\nvar asset string\n\n"
	for _, tc := range []struct {
		name, directive, declaration string
		wantScoped, wantUnknown      bool
	}{
		{"generate", "//go:generate echo fixture", "func probe() {}", true, true},
		{"noinline", "//go:noinline", "func probe() {}", true, true},
		{"nocheckptr", "//go:nocheckptr", "func probe() {}", true, true},
		{"nosplit", "//go:nosplit", "func probe() {}", true, true},
		{"noescape", "//go:noescape", "func probe()", true, true},
		{"norace", "//go:norace", "func probe() {}", true, true},
		{"uintptrescapes", "//go:uintptrescapes", "func probe(address uintptr) {}", true, true},
		{"fix-inline", "//go:fix inline", "func probe() {}", true, true},
		{"fix-other", "//go:fix other", "func probe() {}", false, true},
		{"fix-extra-argument", "//go:fix inline extra", "func probe() {}", false, true},
		{"fix-quoted", "//go:fix \"inline\"", "func probe() {}", false, true},
		{"linkname", "//go:linkname probe other.probe", "func probe() {}", false, true},
		{"inline", "//go:inline", "func probe() {}", false, true},
		{"wasmexport", "//go:wasmexport probe", "func probe() {}", false, true},
		{"wasmimport", "//go:wasmimport env probe", "func probe()", false, true},
		{"cgo-directive", "//go:cgo_unsafe_args", "func probe() {}", false, true},
		{"runtime-only", "//go:nowritebarrier", "func probe() {}", false, true},
		{"debug", "//go:debug panicnil=1", "func probe() {}", false, true},
		{"misplaced-embed", "//go:embed asset.txt", "func probe() {}", false, true},
		{"empty-name", "//go:", "func probe() {}", false, true},
		{"unlisted", "//go:future", "func probe() {}", false, true},
		{"spaced-prefix", "// go:generate echo fixture", "func probe() {}", false, false},
		{"block-comment", "/* //go:generate echo fixture */", "func probe() {}", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(packageBody + tc.directive + "\n" + tc.declaration + "\n")
			tree := fstest.MapFS{
				"go.mod":    {Data: []byte("module example.org/p\n\ngo 1.27\n")},
				"p.go":      {Data: src},
				"asset.txt": {Data: []byte("fixture")},
			}
			var reader Reader
			got, err := reader.ReadFile(t.Context(), tree, Input{Path: "p.go"}, src)
			if err != nil {
				t.Fatal(err)
			}
			var wantScope []Kind
			if tc.wantScoped {
				wantScope = []Kind{KindEmbed, KindImport}
			}
			if got.Complete == tc.wantUnknown || !slices.Equal(got.CompleteKinds, wantScope) {
				t.Errorf("complete=%v complete_kinds=%v, want %v and %v", got.Complete, got.CompleteKinds, !tc.wantUnknown, wantScope)
			}
			if tc.wantUnknown {
				if len(got.Unknowns) != 1 || got.Unknowns[0].Code != UnknownUnsupportedConstruct ||
					got.Unknowns[0].Raw != "" || got.Unknowns[0].Line != 8 {
					t.Errorf("directive unknown changed: %+v", got.Unknowns)
				}
			} else if len(got.Unknowns) != 0 {
				t.Errorf("non-directive comment emitted unknowns: %+v", got.Unknowns)
			}
			for _, pair := range []struct {
				kind   Kind
				target string
			}{{KindImport, "go:fmt"}, {KindEmbed, "asset.txt"}} {
				if !slices.ContainsFunc(got.Edges, func(e Edge) bool { return e.Kind == pair.kind && e.To == pair.target }) {
					t.Errorf("missing %s edge to %s: %+v", pair.kind, pair.target, got.Edges)
				}
			}
		})
	}
}

func TestGoInertDirectiveBesideOtherUnknowns(t *testing.T) {
	const directive = "//go:generate echo fixture\n"
	for _, tc := range []struct {
		name, source, wantRaw string
	}{
		{"cgo-import", "package p\nimport \"C\"\n" + directive, "C"},
		{"other-directive", "package p\n" + directive + "//go:linkname probe other.probe\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.source)
			tree := fstest.MapFS{"go.mod": {Data: []byte("module example.org/p\n\ngo 1.27\n")}, "p.go": {Data: src}}
			var reader Reader
			got, err := reader.ReadFile(t.Context(), tree, Input{Path: "p.go"}, src)
			if err != nil || len(got.CompleteKinds) != 0 || got.Complete {
				t.Fatalf("other emission let the file certify import and embed: %+v, %v", got, err)
			}
			if len(got.Unknowns) != 2 || !slices.ContainsFunc(got.Unknowns, func(u Unknown) bool { return u.Raw == tc.wantRaw }) {
				t.Errorf("expected both retained emissions: %+v", got.Unknowns)
			}
		})
	}
}
