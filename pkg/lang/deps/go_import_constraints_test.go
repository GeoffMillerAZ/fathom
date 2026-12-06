package deps_test

import (
	"fmt"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type goConstraintStop struct {
	code deps.UnknownCode
	raw  string
	line int
}

func TestGoImportTargetConditionalSources(t *testing.T) {
	const importName = "example.test/m/target"
	unsupported := func(name string) goConstraintStop {
		return goConstraintStop{deps.UnknownUnsupportedConstruct, name, 0}
	}
	alias := goConstraintStop{deps.UnknownUnresolvedAlias, importName, 2}
	cases := []struct {
		name      string
		files     map[string]string
		workspace bool
		link      string
		limit     bool
		wantEdge  bool
		wantStops []goConstraintStop
	}{
		{name: "same clause build comment", files: map[string]string{"target/z.go": "//go:build windows\n\npackage target\n"}, wantEdge: true},
		{name: "same clause platform filename", files: map[string]string{"target/z_linux.go": "package target\n"}, wantEdge: true},
		{name: "same clause cgo import", files: map[string]string{"target/z.go": "package target\nimport \"C\"\n"}, wantEdge: true},
		{name: "same clause late comment", files: map[string]string{"target/z.go": "package target\n//go:build windows\n"}, wantEdge: true},
		{name: "different clause build comment", files: map[string]string{"target/z.go": "//go:build windows\n\npackage other\n"}, wantEdge: true},
		{name: "different clause platform filename", files: map[string]string{"target/z_windows.go": "package other\n"}, wantEdge: true},
		{name: "different clause cgo import", files: map[string]string{"target/z.go": "package other\nimport \"C\"\n"}, wantEdge: true},
		{name: "different unconditional clause", files: map[string]string{"target/z.go": "package other\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z.go")}},
		{name: "documentation clause", files: map[string]string{"target/z_linux.go": "package documentation\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z_linux.go")}},
		{name: "main clause", files: map[string]string{"target/z.go": "//go:build windows\n\npackage main\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z.go")}},
		{name: "C companion", files: map[string]string{"target/z.c": "/* native */\n", "target/z_linux.go": "package target\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z.c")}},
		{name: "assembly companion", files: map[string]string{"target/z.s": "// native\n", "target/z_linux.go": "package target\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z.s")}},
		{name: "header companion", files: map[string]string{"target/z.h": "/* native */\n", "target/z_linux.go": "package target\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z.h")}},
		{name: "unparsable source", files: map[string]string{"target/z.go": "not Go\n"}, wantEdge: true, wantStops: []goConstraintStop{{deps.UnknownParseError, "target/z.go", 0}}},
		{name: "unparsable platform source", files: map[string]string{"target/z_linux.go": "not Go\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z_linux.go")}},
		{name: "symbolic link", link: "target/z_linux.go", wantEdge: true, wantStops: []goConstraintStop{unsupported("target/z_linux.go")}},
		{name: "directory limit", limit: true, wantStops: []goConstraintStop{{deps.UnknownReadLimit, "target", 0}, alias}},
		{name: "conditional only", files: map[string]string{"target/a_base.go": "//go:build windows\n\npackage target\n"}, wantStops: []goConstraintStop{unsupported("target/a_base.go"), alias}},
		{name: "conditional file fixes the baseline clause", files: map[string]string{"target/a_base.go": "//go:build windows\n\npackage first\n", "target/z.go": "package target\n"}, wantStops: []goConstraintStop{unsupported("target/a_base.go"), unsupported("target/z.go"), alias}},
		{name: "workspace build comment", workspace: true, files: map[string]string{"target/z.go": "//go:build windows\n\npackage target\n"}, wantStops: []goConstraintStop{alias}},
		{name: "workspace platform filename", workspace: true, files: map[string]string{"target/z_linux.go": "package target\n"}, wantStops: []goConstraintStop{alias}},
		{name: "workspace cgo import", workspace: true, files: map[string]string{"target/z.go": "package target\nimport \"C\"\n"}, wantStops: []goConstraintStop{alias}},
		{name: "conditional sibling", files: map[string]string{"sibling_windows.go": "package importer\n", "target/z_linux.go": "package target\n"}, wantEdge: true, wantStops: []goConstraintStop{unsupported("sibling_windows.go")}},
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tree := fstest.MapFS{
				"go.mod":           {Data: []byte("module example.test/m\ngo 1.23\n")},
				"importer.go":      {Data: []byte("package importer\nimport _ \"" + importName + "\"\n")},
				"target/a_base.go": {Data: []byte("package target\n")},
			}
			for name, body := range tc.files {
				tree[name] = &fstest.MapFile{Data: []byte(body)}
			}
			if tc.workspace {
				tree["go.work"] = &fstest.MapFile{Data: []byte("go 1.23\nuse .\n")}
			}
			if tc.link != "" {
				tree[tc.link] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("a_base.go")}
			}
			if tc.limit {
				for i := 0; i < 4096; i++ {
					tree[fmt.Sprintf("target/unused%04d.txt", i)] = &fstest.MapFile{}
				}
			}
			result, err := reader.ReadFile(t.Context(), covView(tree), deps.Input{Path: "importer.go", Dialect: "go"}, tree["importer.go"].Data)
			if err != nil {
				t.Fatal(err)
			}
			var stops []goConstraintStop
			for _, unknown := range result.Unknowns {
				stops = append(stops, goConstraintStop{unknown.Code, unknown.Raw, unknown.Line})
			}
			if !reflect.DeepEqual(stops, tc.wantStops) {
				t.Errorf("unknowns: got %v, want %v", stops, tc.wantStops)
			}
			var defaultReader deps.Reader
			defaultResult, err := defaultReader.ReadFile(t.Context(), covView(tree), deps.Input{Path: "importer.go", Dialect: "go"}, tree["importer.go"].Data)
			if err != nil || !reflect.DeepEqual(defaultResult, result) {
				t.Errorf("default and explicitly trusted reads differ: default %+v, explicit %+v, err %v", defaultResult, result, err)
			}
			if !result.Measured || result.Trusted {
				t.Errorf("built-in Go did not disclose measured admission: %+v", result)
			}
			imports := 0
			for _, edge := range result.Edges {
				if edge.Kind == deps.KindImport {
					imports++
					if edge.To != "target" || edge.Raw != importName || edge.Line != 2 || edge.Resolution != deps.ResolvedDirectory {
						t.Errorf("unexpected import edge: %+v", edge)
					}
				}
			}
			if imports > 1 || (imports == 1) != tc.wantEdge || result.Complete != (len(tc.wantStops) == 0) {
				t.Errorf("unexpected result: complete %t, import edges %d", result.Complete, imports)
			}
		})
	}
}

func TestGoMeasuredDefaultDefersConstrainedTargetStops(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":           {Data: []byte("module example.test/m\ngo 1.23\n")},
		"importer.go":      {Data: []byte("package importer\nimport _ \"example.test/m/target\"\n")},
		"target/a_base.go": {Data: []byte("package target\n")},
		"target/z.go":      {Data: []byte("//go:build windows\n\npackage target\n")},
	}
	var reader deps.Reader
	result, err := reader.ReadFile(t.Context(), covView(tree), deps.Input{Path: "importer.go", Dialect: "go"}, tree["importer.go"].Data)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Complete || !result.Measured || result.Trusted || len(result.Unknowns) != 0 {
		t.Fatalf("default Go admission: %+v", result)
	}
	for _, edge := range result.Edges {
		if edge.Kind == deps.KindImport && edge.To == "target" && edge.Resolution == deps.ResolvedDirectory {
			return
		}
	}
	t.Fatalf("the measured package import has no directory edge: %+v", result)
}
