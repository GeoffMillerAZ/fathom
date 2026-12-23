package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

func TestSBOMGroupsSubpathImportsIntoOnePackage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"name":"app","dependencies":{"lib":"1.2.3"}}`)
	write(t, root, "a.js", "import one from 'lib/one';\n")
	write(t, root, "b.js", "\nimport two from 'lib/two';\n")
	write(t, root, "go.mod", "module example.invalid/app\n\ngo 1.22\n\nrequire example.invalid/m v1.0.0\n")
	write(t, root, "go.sum", "example.invalid/m v1.0.0 h1:"+strings.Repeat("A", 43)+"=\n")
	write(t, root, "main.go", "package main\n\nimport (\n\t_ \"example.invalid/m/x\"\n\t_ \"example.invalid/m/y\"\n)\n")

	wire, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	if again, _, _ := runCmd(t, "sbom", "-root", root); strings.Split(again, "fathom:provenance")[0] != strings.Split(wire, "fathom:provenance")[0] {
		t.Fatal("a rerun changed the document")
	}
	var doc export.BOM
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string][]export.BOMOccurrence{}
	for _, c := range doc.Components {
		got[c.PURL] = c.Evidence.Occurrences
	}
	want := map[string][]export.BOMOccurrence{
		"pkg:npm/lib@1.2.3":                   {{Location: "a.js", Line: 1}, {Location: "b.js", Line: 2}},
		"pkg:golang/example.invalid/m@v1.0.0": {{Location: "main.go", Line: 4}, {Location: "main.go", Line: 5}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("components = %v, want %v\n%s", got, want, wire)
	}
}

func TestSBOMNamesDependencyUnknownsAsCoverageStops(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.js", "import x from 'lib';\n")
	wire, _, _ := runCmd(t, "sbom", "-root", root)
	for _, want := range []string{`\"reason\":\"external-unpinned\"`, `\"reason\":\"unpinned\",\"count\":1`, `"aggregate": "incomplete"`} {
		if !strings.Contains(wire, want) {
			t.Errorf("document lacks %s:\n%s", want, wire)
		}
	}
}
