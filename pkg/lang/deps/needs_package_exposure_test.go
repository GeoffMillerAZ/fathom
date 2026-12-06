package deps_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type writtenGoName struct {
	Name          string `json:"name"`
	ConsumerFiles int    `json:"consumer_files"`
}

type writtenGoRefusal struct {
	Reason string `json:"reason"`
	Files  int    `json:"files"`
}

type expectedGoExposure struct {
	Directory         string             `json:"directory"`
	DeclaredNames     []string           `json:"declared_names"`
	WrittenNames      []writtenGoName    `json:"written_names"`
	WrittenComplete   bool               `json:"written_complete"`
	UnknownFiles      int                `json:"unknown_files"`
	UnknownByReason   []writtenGoRefusal `json:"unknown_by_reason"`
	SideEffectImports int                `json:"side_effect_imports"`
}

func decodeGoExposure(t *testing.T, r deps.NeedsReport) []expectedGoExposure {
	t.Helper()
	buf, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Exposure struct {
			Packages []expectedGoExposure `json:"go_packages"`
		} `json:"exposure"`
	}
	if err := json.Unmarshal(buf, &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.Exposure.Packages
}

func TestNeedsExposureGoNames(t *testing.T) {
	fsys := needsTree(t, map[string]string{
		"go.mod": "module example.test/m\n\ngo 1.26.2\n",
		"cmd/app/one.go": `package app
import "example.test/m/lib/actual"
var _ = writer.Take
var _ = writer.Take
var _ writer.ExportedType
`,
		"cmd/app/two_test.go": `package app
import picked "example.test/m/lib/actual"
var _ = picked.Take
`,
		"cmd/app/external_test.go": `package app_test
import "example.test/m/lib/actual"
var _ = writer.Number
`,
		"cmd/app/side.go": `package app
import _ "example.test/m/lib/actual"
`,
		"lib/actual/api.go": `package writer
const Number = 5
var private = 10
func Take() {}
type ExportedType struct{ Field int }
func (ExportedType) Method() {}
func init() {}
`,
		"lib/actual/ignored.go": `//go:build linux || ignore

package writer
var IgnoredName int
`,
		"lib/actual/api_test.go": `package writer
var TestName int
`,
		"lib/unimported/api.go": "package unused\nvar Unused int\n",
	})
	report := needsRun(t, fsys, deps.NeedsOptions{Provider: "lib", Check: true, Exposure: true})
	want := []expectedGoExposure{{
		Directory:       "lib/actual",
		DeclaredNames:   []string{"ExportedType", "Number", "Take"},
		WrittenNames:    []writtenGoName{{"ExportedType", 1}, {"Number", 1}, {"Take", 2}},
		WrittenComplete: true, SideEffectImports: 1,
		UnknownByReason: []writtenGoRefusal{},
	}}
	if got := decodeGoExposure(t, report); !reflect.DeepEqual(got, want) {
		t.Fatalf("Go package exposure = %+v, want %+v", got, want)
	}
	regular := needsRun(t, fsys, deps.NeedsOptions{Provider: "lib", Check: true})
	if got := decodeGoExposure(t, regular); len(got) != 0 || regular.Exposure != nil {
		t.Fatalf("regular check emitted exposure: %+v", regular.Exposure)
	}
}

func TestNeedsExposureGoRefusals(t *testing.T) {
	const part = "example.test/m/lib/p"
	cases := []struct {
		name, text, reason string
		provider           map[string]string
	}{
		{"dot", `import . "example.test/m/lib/p"
var _ = Item`, "dot-import", nil},
		{"alias used elsewhere", `import alias "example.test/m/lib/p"
var _ = alias.Item
func local(alias struct{ Item int }) { _ = alias.Item }`, "alias-identifier-outside-selector", nil},
		{"invalid body", `import "example.test/m/lib/p"
func broken( {`, "parse-error", nil},
		{"inconsistent provider clauses", `import "example.test/m/lib/p"
var _ = platform.Item`, "unknown-default-alias", map[string]string{
			"lib/p/p_linux.go":   "package platform\nvar Item int\n",
			"lib/p/p_windows.go": "package windows\nvar Item int\n",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := map[string]string{
				"go.mod":         "module example.test/m\n\ngo 1.26.2\n",
				"app/unknown.go": "package app\n" + c.text + "\n",
				"app/known.go":   "package app\nimport exact \"" + part + "\"\nvar _ = exact.Item\n",
			}
			if c.provider == nil {
				fx["lib/p/p.go"] = "package p\nvar Item int\n"
			}
			for path, text := range c.provider {
				fx[path] = text
			}
			report := needsRun(t, needsTree(t, fx), deps.NeedsOptions{Provider: "lib", Check: true, Exposure: true})
			want := []expectedGoExposure{{
				Directory: "lib/p", DeclaredNames: []string{"Item"},
				WrittenNames: []writtenGoName{{"Item", 1}},
				UnknownFiles: 1, UnknownByReason: []writtenGoRefusal{{c.reason, 1}},
			}}
			if got := decodeGoExposure(t, report); !reflect.DeepEqual(got, want) {
				t.Fatalf("Go package exposure = %+v, want %+v", got, want)
			}
		})
	}
}

func TestNeedsExposureGoUnresolvedWithheld(t *testing.T) {
	report := needsRun(t, needsTree(t, map[string]string{
		"go.mod":        "module example.test/m\n\ngo 1.26.2\n",
		"go.work":       "go 1.26.2\nuse .\n",
		"app/import.go": "package app\nimport _ \"example.test/m/lib/p\"\n",
		"lib/p/p.go":    "package p\nvar Item int\n",
	}), deps.NeedsOptions{Provider: "lib", Check: true, Exposure: true})
	if report.Exposure == nil || report.Exposure.Withheld != deps.NeedsUnproven || len(decodeGoExposure(t, report)) != 0 {
		t.Fatalf("workspace check exposure = %+v, want withheld", report.Exposure)
	}
}

func TestNeedsExposureGoIncompleteDeclarations(t *testing.T) {
	report := needsRun(t, needsTree(t, map[string]string{
		"go.mod": "module example.test/m\n\ngo 1.26.2\n",
		"app/app.go": `package app
import "example.test/m/lib/p"
var _ = p.Known
`,
		"lib/p/known.go":  "package p\nvar Known int\n",
		"lib/p/broken.go": "package p\nfunc Broken( {\n",
	}), deps.NeedsOptions{Provider: "lib", Check: true, Exposure: true})
	if report.Exposure == nil || len(report.Exposure.GoPackages) != 1 {
		t.Fatalf("package exposure unavailable: %+v", report.Exposure)
	}
	row := report.Exposure.GoPackages[0]
	if row.DeclarationsComplete || row.WrittenShare != nil || !row.WrittenComplete ||
		!reflect.DeepEqual(row.DeclaredNames, []string{"Known"}) ||
		len(row.WrittenNames) != 1 || row.WrittenNames[0].Name != "Known" {
		t.Fatalf("incomplete declarations produced %+v", row)
	}
}
