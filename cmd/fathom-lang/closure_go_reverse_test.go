package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

func reverseGoFixture() map[string]string {
	return map[string]string{
		"go.mod":        "module example.org/reverse\ngo 1.26\n",
		"app.go":        "package app\nimport _ \"example.org/reverse/mid\"\n",
		"mid/use.go":    "package mid\nimport _ \"example.org/reverse/lib\"\n",
		"mid/other.go":  "package mid\n",
		"lib/a.go":      "package lib\n",
		"lib/other.go":  "package lib\n",
		"lib/a_test.go": "package lib\n",
	}
}

func reverseGoRead(t *testing.T, root, seed string, opts ...string) closureReport {
	t.Helper()
	args := append([]string{"closure", "-root", root, "-reverse", "-trust-unmeasured", "go"}, opts...)
	out, stderr, code := runGraph(t, append(args, seed)...)
	var report closureReport
	if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &report) != nil || !report.Reverse {
		t.Fatalf("reverse %s %v: code %d %s %s", seed, opts, code, stderr, out)
	}
	return report
}

func reverseGoDepths(report closureReport) map[string]int {
	depths := map[string]int{}
	for _, n := range report.Nodes {
		depths[n.ID] = n.Depth
	}
	return depths
}

func TestReverseGoPackageClosure(t *testing.T) {
	root := writeTree(t, reverseGoFixture())
	for _, filter := range []string{"import", "import,embed"} {
		report := reverseGoRead(t, root, "lib/a.go", "-deps-kinds", filter)
		want := map[string]int{"f:lib/a.go": 0, "d:lib/": 1, "f:mid/use.go": 2, "d:mid/": 3, "f:app.go": 4}
		if got := reverseGoDepths(report); !maps.Equal(got, want) || len(report.Arcs) != 4 {
			t.Errorf("%s: nodes %v arcs %v, want %v", filter, got, report.Arcs, want)
		}
		if report.Complete || report.TreeComplete || len(report.Stoppers) != 1 || report.Stoppers[0].ID != "f:go.mod" {
			t.Errorf("%s: independent manifest stop lost: %+v", filter, report)
		}
	}
	bounded := reverseGoRead(t, root, "lib/a.go", "-deps-kinds", "import", "-depth", "2")
	if !bounded.DepthCut || !maps.Equal(reverseGoDepths(bounded), map[string]int{"f:lib/a.go": 0, "d:lib/": 1, "f:mid/use.go": 2}) {
		t.Errorf("bounded: nodes %v cut=%v", bounded.Nodes, bounded.DepthCut)
	}
	for _, c := range []struct {
		seed  string
		flags []string
	}{
		{"lib/a_test.go", []string{"-deps-kinds", "import"}},
		{"lib/a.go", nil},
		{"lib/a.go", []string{"-kinds", "deps,links", "-deps-kinds", "import"}},
		{"lib/a.go", []string{"-kinds", "deps,build-context", "-deps-kinds", "import"}},
		{"lib/a.go", []string{"-deps-kinds", "embed"}},
		{"lib/a.go", []string{"-deps-kinds", "import,build-input"}},
	} {
		report := reverseGoRead(t, root, c.seed, c.flags...)
		if slices.ContainsFunc(report.Arcs, func(a compose.ArcOut) bool { return a.Detail == "package-member" }) {
			t.Errorf("unexpected expansion for %s %v", c.seed, c.flags)
		}
	}
	_, stderr, code := runGraph(t, "closure", "-root", root, "-reverse", "-deps-kinds", "import", "-go-config", "linux/amd64/cgo0", "lib/a.go")
	if code != 2 || !strings.Contains(stderr, "forward") {
		t.Errorf("reverse -go-config = %d %s", code, stderr)
	}
}

func TestReverseGoPackageRefusals(t *testing.T) {
	for _, c := range []struct{ name, file, body string }{
		{"conditional", "lib/a_linux.go", "package lib\n"},
		{"mixed", "lib/b.go", "package other\n"},
		{"local replacement", "go.mod", "module example.org/reverse\ngo 1.26\nreplace example.org/vendor => ./other\n"},
	} {
		files := reverseGoFixture()
		files[c.file] = c.body
		report := reverseGoRead(t, writeTree(t, files), "lib/a.go", "-deps-kinds", "import")
		if report.Complete || report.TreeComplete || len(report.Stoppers) == 0 || len(report.Nodes) != 1 {
			t.Errorf("%s: nodes %v stops %v", c.name, report.Nodes, report.Stoppers)
		}
	}
	files := reverseGoFixture()
	files["lib/a_linux.go"] = "package lib\n"
	root := writeTree(t, files)
	r := reverseGoRead(t, root, "lib/a_linux.go", "-deps-kinds", "import", "-any-build")
	if !slices.ContainsFunc(r.Arcs, func(a compose.ArcOut) bool {
		return a.From == "d:lib/" && a.To == "f:lib/a_linux.go" && a.Detail == "package-member" && a.BuildTagged
	}) ||
		reverseGoDepths(r)["f:app.go"] != 4 {
		t.Errorf("conditional member missing in union: %v", r.Arcs)
	}
}

func TestReverseGoPackageScope(t *testing.T) {
	root := writeTree(t, reverseGoFixture())
	// A joint manifest and source change puts the only unknown inside the
	// unbounded reverse walk. There is no possible additional dependent.
	joint := reverseGoRead(t, root, "lib/a.go", "-deps-kinds", "import", "go.mod")
	if !joint.Complete || !joint.TreeComplete || len(joint.Stoppers) != 0 ||
		!maps.Equal(reverseGoDepths(joint), map[string]int{
			"f:go.mod": 0, "f:lib/a.go": 0, "d:lib/": 1, "f:mid/use.go": 2, "d:mid/": 3, "f:app.go": 4,
		}) {
		t.Fatalf("joint changes: %+v", joint)
	}
	named := reverseGoRead(t, "example="+root, "example:lib/a.go", "-deps-kinds", "import")
	if len(named.Nodes) != 1 || len(named.Arcs) != 0 {
		t.Fatalf("named roots expanded: %+v", named)
	}
	files := reverseGoFixture()
	files["lib/a.go"] = "package lib\nimport _ \"embed\"\n//go:embed data.txt\nvar data string\n"
	files["lib/data.txt"] = "data"
	root = writeTree(t, files)
	asset := reverseGoRead(t, root, "lib/data.txt", "-deps-kinds", "import,embed")
	if reverseGoDepths(asset)["f:app.go"] != 5 {
		t.Fatalf("embed to importer path: %+v", asset)
	}
	out, stderr, code := runGraph(t, "closure", "-root", root, "-reverse", "-trust-unmeasured", "go",
		"-deps-kinds", "import,embed", "-rows", "lib/data.txt")
	if code != 0 || stderr != "" || !strings.Contains(out, `"detail":"package-member"`) || !strings.Contains(out, `"id":"f:app.go"`) {
		t.Fatalf("rows %d %s %s", code, stderr, out)
	}
}

// Ignored generators do not erase the member paths the union can prove.
// They also do not license a complete forward answer or a path to the generator.
func TestReverseGoPackageWithGenerator(t *testing.T) {
	files := reverseGoFixture()
	files["lib/gen.go"] = "//go:build ignore\n\npackage main\nfunc main() {}\n"
	files["lib/feature_linux.go"] = "package lib\n"
	root := writeTree(t, files)
	filter := []string{"-deps-kinds", "import", "-any-build"}
	plain := reverseGoRead(t, root, "lib/a.go", filter[:2]...)
	if plain.Complete || len(plain.Arcs) != 0 {
		t.Fatalf("plain walk expanded a conditional directory: %+v", plain)
	}
	for _, seed := range []string{"lib/a.go", "lib/feature_linux.go"} {
		r := reverseGoRead(t, root, seed, filter...)
		if reverseGoDepths(r)["f:app.go"] != 4 || r.Complete || r.TreeComplete {
			t.Errorf("%s: no partial path to app: %+v", seed, r)
		}
	}
	ignored := reverseGoRead(t, root, "lib/gen.go", filter...)
	if len(ignored.Arcs) > 0 || ignored.Complete || ignored.TreeComplete ||
		!slices.ContainsFunc(ignored.Stoppers, func(s compose.StopperOut) bool { return s.ID == "d:lib/" && s.Class == "may" }) {
		t.Fatalf("ignored generator must keep the outside directory stop: %+v", ignored)
	}
	out, stderr, code := runGraph(t, "closure", "-root", root, "-trust-unmeasured", "go", "-deps-kinds", "import", "-any-build", "mid/use.go")
	var r closureReport
	if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &r) != nil {
		t.Fatalf("forward union %d %s %s", code, stderr, out)
	}
	if r.Complete || r.TreeComplete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "d:lib/" || len(r.Stoppers[0].Stops) != 1 ||
		r.Stoppers[0].Stops[0].Code != "directory-dependency" || !strings.Contains(r.Stoppers[0].Stops[0].Reason, "excluded") {
		t.Errorf("lost partial listing: %+v", r.Stoppers)
	}
	members := map[string]bool{}
	for _, a := range r.Arcs {
		if a.Detail == "package-member" {
			members[a.To] = a.BuildTagged
		}
	}
	if !maps.Equal(members, map[string]bool{"f:lib/a.go": false, "f:lib/other.go": false, "f:lib/feature_linux.go": true}) {
		t.Errorf("member tags: %+v", members)
	}
}

func TestReverseGoPackageInvalidHeaderIsNotAnIgnoredGenerator(t *testing.T) {
	files := reverseGoFixture()
	files["lib/broken.go"] = "//go:build (\n\npackage main\n"
	r := reverseGoRead(t, writeTree(t, files), "lib/a.go", "-deps-kinds", "import", "-any-build")
	if r.Complete || r.TreeComplete || len(r.Arcs) != 0 {
		t.Fatalf("invalid header proved a path: %+v", r)
	}
}
