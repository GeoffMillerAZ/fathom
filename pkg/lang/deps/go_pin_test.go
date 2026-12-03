package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoModuleRequirementPinResolution(t *testing.T) {
	const (
		modulePath = "other.example/lib"
		version    = "v1.2.3"
		operand    = modulePath + "/pkg"
		checksum   = "h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
		require    = "require " + modulePath + " " + version + "\n"
		exact      = modulePath + " " + version + " " + checksum + "\n"
	)
	for _, fixture := range []struct {
		name, goLine, requirements, sum string
		pinned                          bool
	}{
		{"floor", "go 1.17\n", require, exact, true},
		{"newer with unrelated requirements", "go 1.26\n", require + "require other.example/library v1.0.0\n", exact, true},
		{"too old", "go 1.16\n", require, exact, false},
		{"no go directive", "", require, exact, false},
		{"no requirement", "go 1.17\n", "", exact, false},
		{"component boundary", "go 1.17\n", "require other.example/li " + version + "\n", exact, false},
		{"two matching prefixes", "go 1.17\n", require + "require " + operand + " v1.0.0\n", exact, false},
		{"no sum file", "go 1.17\n", require, "", false},
		{"different module", "go 1.17\n", require, "other.example/library " + version + " " + checksum + "\n", false},
		{"different version", "go 1.17\n", require, modulePath + " v1.2.4 " + checksum + "\n", false},
		{"manifest sum only", "go 1.17\n", require, modulePath + " " + version + "/go.mod " + checksum + "\n", false},
		{"discarded archive-form sum", "go 1.17\n", require, modulePath + " " + version + " h1:G7mAYYxgmS0lVkHyy2hEOLQCFB0DlQFTMLWggykrydY=\n", false},
		{"malformed sum", "go 1.17\n", require, modulePath + " " + version + "\n", false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			var extra fstest.MapFS
			if fixture.sum != "" {
				extra = fstest.MapFS{"go.sum": {Data: []byte(fixture.sum)}}
			}
			got := readGoDirective(t, goDirectiveModule+fixture.goLine+fixture.requirements, operand, extra)
			wantTarget, wantVersion := "go:"+operand, ""
			if fixture.pinned {
				wantTarget, wantVersion = "go:"+modulePath+"+"+operand, version
			}
			if !slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool {
				return edge.Kind == deps.KindImport && edge.Resolution == deps.ResolvedExternal &&
					edge.Raw == operand && edge.To == wantTarget && edge.Version == wantVersion
			}) {
				t.Fatalf("want import %q at %q, got %+v", wantTarget, wantVersion, got.Edges)
			}
			if !fixture.pinned {
				assertGoDirectiveUnknown(t, got, deps.UnknownExternalUnpinned, operand)
			} else if !got.Complete {
				t.Fatalf("want complete pinned evidence, got %+v", got.Unknowns)
			}
		})
	}
}

func TestGoModulePinKeepsReplacementAndExclusionUnknown(t *testing.T) {
	const modulePath = "other.example/lib"
	const operand = modulePath + "/pkg"
	extra := fstest.MapFS{"go.sum": {Data: []byte(modulePath + " v1.2.3 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")}}
	for _, directive := range []string{"replace " + modulePath + " => ./replacement", "exclude " + modulePath + " v1.2.3"} {
		t.Run(directive, func(t *testing.T) {
			manifest := goDirectiveModule + "go 1.26\nrequire " + modulePath + " v1.2.3\n" + directive + "\n"
			got := readGoDirective(t, manifest, operand, extra)
			assertGoDirectiveUnknown(t, got, deps.UnknownUnresolvedAlias, operand)
			if slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool { return edge.Kind == deps.KindImport }) {
				t.Fatalf("checksum does not settle the alias: %+v", got.Edges)
			}
		})
	}
}
