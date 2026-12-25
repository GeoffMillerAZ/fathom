package langcapgen

import (
	"encoding/json"
	"flag"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const fixtureTestPath = "pkg/lang/lx_fixture_test.go"

func fixtureRegistry() registry {
	proof := fact{
		State: "proven", Reason: "synthetic proof", Scope: "synthetic scope",
		Evidence: []citation{{Path: fixtureTestPath, Test: "TestFixture"}},
	}
	builtin := proof
	builtin.Name = "read"
	ids := append(append([]string{}, ringOneLanguages...), "dockerfile", "docker-compose",
		"kubernetes", "helm", "kustomize", "terraform", "cloudformation", "github-actions")
	input := registry{
		Defaults:    map[string]string{"module": "descriptive"},
		BuiltinRead: builtin,
		Rings:       []ring{{1, ids}, {2, append([]string{}, ringTwo...)}},
	}
	for _, name := range strings.Fields("check deps docspan inputs links read refline resources signature span unresolved") {
		input.Defaults[name] = "synthetic default"
		for _, id := range ids {
			f := proof
			f.Name = name
			if applicable, _, _ := f2(pair{id, name}); !applicable {
				f = fact{Name: name, State: "not-applicable", Reason: "synthetic F2 reason"}
			}
			if id == "c" && name == "check" {
				f = fact{Name: name, State: "unmeasured", Reason: "synthetic debt"}
			}
			input.Evidence = append(input.Evidence, rule{fact: f, Dialects: []string{id}})
		}
	}
	return input
}

func setFact(input registry, id, name string, replacement rule) {
	for i, r := range input.Evidence {
		if r.Name == name && r.Dialects[0] == id {
			replacement.Name = name
			replacement.Dialects = r.Dialects
			input.Evidence[i] = replacement
			return
		}
	}
	panic("missing fixture fact")
}

func TestParityUsesDistinctTerraformClosingRows(t *testing.T) {
	input := fixtureRegistry()
	for _, capability := range []string{"inputs", "links"} {
		setFact(input, "terraform", capability, rule{fact: fact{State: "unmeasured", Reason: "synthetic debt"}})
	}
	debt := []debtEntry{
		{Dialect: "c", Capability: "check", Row: "LX-3"},
		{Dialect: "terraform", Capability: "inputs", Row: "LX-25a"},
		{Dialect: "terraform", Capability: "links", Row: "LX-50"},
	}
	root := fixtureTree(t, input, debt)
	root[planPath].Data = append(root[planPath].Data,
		[]byte("- [-] LX-25 Retired {id: LX-25, disposition: refused, reason: split}\n- [ ] LX-25a Facts {id: LX-25a}\n- [ ] LX-50 Graph {id: LX-50}\n")...)
	if count, err := CheckParity(root); err != nil || count != len(debt) {
		t.Fatalf("parity: got %d debt rows, err %v, want %d", count, err, len(debt))
	}
	debt[2].Row = "LX-25a"
	root[debtPath] = fixtureJSON(t, debt)
	expectParityError(t, root, "terraform/links: closing row LX-25a, want LX-50")
}

func TestParityT22ToolDeps(t *testing.T) {
	input := fixtureRegistry()
	stopped := []string{"docker-compose", "github-actions", "kustomize"}
	for _, id := range stopped {
		setFact(input, id, "deps", rule{fact: fact{State: "not-applicable", Reason: "tool file loads use links"}})
	}
	debt := []debtEntry{{Dialect: "c", Capability: "check", Row: "LX-3"}}
	for _, id := range []string{"helm", "terraform", "cloudformation"} {
		setFact(input, id, "deps", rule{fact: fact{State: "unmeasured", Reason: "T12-R5 closing evidence is pending"}})
		debt = append(debt, debtEntry{Dialect: id, Capability: "deps", Row: "LX-31"})
	}
	root := fixtureTree(t, input, debt)
	root[planPath].Data = append(root[planPath].Data, []byte("- [ ] LX-31 Remaining tool evidence {id: LX-31}\n")...)
	if got, err := CheckParity(root); err != nil || got != len(debt) {
		t.Fatalf("T22 parity count = %d, err = %v, want %d", got, err, len(debt))
	}
	for _, id := range stopped {
		rows := append(slices.Clone(debt), debtEntry{Dialect: id, Capability: "deps", Row: "LX-31"})
		root[debtPath] = fixtureJSON(t, rows)
		expectParityError(t, root, id+"/deps: debt does not name an applicable unmeasured pair")
	}
}

func fixtureTree(t *testing.T, input registry, rows any) fstest.MapFS {
	t.Helper()
	root := fstest.MapFS{
		planPath:        {Data: []byte("- [ ] LX-3 Syntax {id: LX-3}\n- [ ] LX-4 Tree {id: LX-4}\n")},
		fixtureTestPath: {Data: []byte("package lang\nfunc TestFixture() {}\n")},
	}
	root[inputPath] = fixtureJSON(t, input)
	root[debtPath] = fixtureJSON(t, rows)
	if matrix, err := Generate(root); err == nil {
		root[matrixPath] = &fstest.MapFile{Data: matrix}
	}
	return root
}

func fixtureJSON(t *testing.T, v any) *fstest.MapFile {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: b}
}

func TestParity(t *testing.T) {
	initial := []debtEntry{{Dialect: "c", Capability: "check", Row: "LX-3"}}
	root := fixtureTree(t, fixtureRegistry(), initial)
	count, err := CheckParity(root)
	if err != nil || count != 1 {
		t.Fatalf("synthetic initial debt: %d, err: %v", count, err)
	}
	t.Run("unlisted", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "go", "read", rule{fact: fact{State: "unmeasured", Reason: "injected"}})
		expectParityError(t, fixtureTree(t, input, initial), "go/read: unlisted")
	})
	t.Run("new fact missing one state", func(t *testing.T) {
		input := fixtureRegistry()
		input.Defaults["new-fact"] = "default is insufficient"
		for _, id := range input.Rings[0].Dialects {
			if id != "github-actions" {
				input.Evidence = append(input.Evidence, rule{
					fact:     fact{Name: "new-fact", State: "not-applicable", Reason: "synthetic"},
					Dialects: []string{id},
				})
			}
		}
		expectParityError(t, fixtureTree(t, input, initial), "github-actions/new-fact: missing explicit state")
	})
	for _, tc := range []struct {
		name string
		row  debtEntry
		want string
	}{
		{"wrong closure", debtEntry{Dialect: "c", Capability: "check", Row: "LX-4"}, "c/check: closing row LX-4, want LX-3"},
		{"missing closure", debtEntry{Dialect: "c", Capability: "check", Row: "LX-404"}, "LX-404 is not an open closing row"},
		{"no covered debt", debtEntry{Dialect: "go", Capability: "check", Row: "LX-3"}, "go/check: debt does not name an applicable unmeasured pair"},
		{"no module debt", debtEntry{Dialect: "go", Capability: "module", Row: "LX-3"}, "go/module: debt does not name an applicable unmeasured pair"},
		{"no inactive ring debt", debtEntry{Dialect: "swift", Capability: "check", Row: "LX-3"}, "swift/check: debt does not name an applicable unmeasured pair"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := maps.Clone(root)
			entries := []debtEntry{tc.row}
			if tc.row.Dialect != "c" {
				entries = append(entries, initial...)
			}
			copy[debtPath] = fixtureJSON(t, entries)
			expectParityError(t, copy, tc.want)
		})
	}
	t.Run("deferred closure", func(t *testing.T) {
		copy := maps.Clone(root)
		copy[planPath] = &fstest.MapFile{Data: []byte("- [-] LX-3 Syntax {id: LX-3, disposition: deferred}\n")}
		expectParityError(t, copy, "LX-3 is not an open closing row")
	})
	t.Run("false inapplicability", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "go", "check", rule{fact: fact{State: "not-applicable", Reason: "injected"}})
		expectParityError(t, fixtureTree(t, input, initial), "go/check: F2 requires an applicable state")
	})
	t.Run("partial without reading", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "go", "check", rule{fact: fact{
			State: "partial", Reason: "injected", Scope: "fixture",
			Evidence: []citation{{Path: fixtureTestPath, Test: "TestFixture"}},
		}})
		expectParityError(t, fixtureTree(t, input, initial), "partial needs a primary committed reading")
	})
	t.Run("ceiling without deciding input", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "go", "check", rule{fact: fact{State: "ceiling", Reason: "injected"}})
		expectParityError(t, fixtureTree(t, input, initial), "ceiling needs a deciding input")
	})
	t.Run("ring two activates", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "c", "check", rule{
			fact:          fact{State: "ceiling", Reason: "the fixture lacks a parser"},
			DecidingInput: "a parser that reports positions",
		})
		t.Run("unlisted debt", func(t *testing.T) {
			expectParityError(t, fixtureTree(t, input, []debtEntry{}), "ansible/check: unlisted unmeasured pair")
		})
		for _, id := range ringTwo {
			for _, name := range slices.Sorted(maps.Keys(input.Defaults)) {
				if name != "module" && name != "read" {
					input.Evidence = append(input.Evidence, rule{
						fact:          fact{Name: name, State: "ceiling", Reason: "the fixture lacks a parser"},
						DecidingInput: "a parser that emits " + name, Dialects: []string{id},
					})
				}
			}
		}
		setFact(input, "ansible", "check", rule{fact: fact{State: "unmeasured", Reason: "fixture gap"}})
		rows := []debtEntry{{Dialect: "ansible", Capability: "check", Row: "LX-33"}}
		root := fixtureTree(t, input, rows)
		openRow := "- [ ] LX-33 Syntax for ansible [parity: ansible/check] {id: LX-33}\n"
		t.Run("exact authorization", func(t *testing.T) {
			root[planPath] = &fstest.MapFile{Data: []byte(openRow)}
			if count, err := CheckParity(root); err != nil || count != 1 {
				t.Fatalf("ring 2 exact debt: %d, %v", count, err)
			}
		})
		t.Run("wildcard authorization", func(t *testing.T) {
			root[planPath] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(openRow, "ansible/check", "*/check"))}
			expectParityError(t, root, "ansible/check: no approved closing row")
		})
		t.Run("blanket exemption", func(t *testing.T) {
			setFact(input, "ansible", "check", rule{fact: fact{State: "not-applicable", Reason: "blanket exemption"}})
			expectParityError(t, fixtureTree(t, input, []debtEntry{}), "ansible/check: ring 2 requires an applicable state")
		})
	})
}

func TestParityReflineToolClosers(t *testing.T) {
	input := fixtureRegistry()
	rows := []debtEntry{
		{Dialect: "c", Capability: "check", Row: "LX-3"},
		{Dialect: "kubernetes", Capability: "refline", Row: "LX-21"},
		{Dialect: "helm", Capability: "refline", Row: "LX-24"},
	}
	for _, row := range rows[1:] {
		setFact(input, row.Dialect, row.Capability, rule{fact: fact{State: "unmeasured", Reason: "route pending"}})
	}
	root := fixtureTree(t, input, rows)
	root[planPath] = &fstest.MapFile{Data: []byte("- [ ] LX-3 Syntax {id: LX-3}\n" +
		"- [ ] LX-10 Reference lines {id: LX-10}\n- [ ] LX-21 Kubernetes {id: LX-21}\n- [ ] LX-24 Helm {id: LX-24}\n")}
	if count, err := CheckParity(root); err != nil || count != len(rows) {
		t.Fatalf("tool debt count = %d, error = %v", count, err)
	}
	for i, row := range rows[1:] {
		incorrect := slices.Clone(rows)
		incorrect[i+1].Row = "LX-10"
		root[debtPath] = fixtureJSON(t, incorrect)
		expectParityError(t, root, row.Dialect+"/refline: closing row LX-10, want "+row.Row)
	}
}

func TestParityEvidenceBinding(t *testing.T) {
	const rangePath = "docs/bench/readings/lang/c.json"
	const readingDir = "docs/bench/readings/library-excellence/"
	t.Run("copied range evidence", func(t *testing.T) {
		input := fixtureRegistry()
		setFact(input, "c", "check", rule{fact: fact{
			State: "partial", Reason: "synthetic range counts", Scope: "symbol ranges",
			Evidence: []citation{{Path: rangePath}},
		}, Reading: "range_counts"})
		setFact(input, "go", "check", rule{fact: fact{State: "unmeasured", Reason: "other open debt"}})
		root := fixtureTree(t, input, []debtEntry{{Dialect: "go", Capability: "check", Row: "LX-3"}})
		root[rangePath] = &fstest.MapFile{Data: []byte(`{"dialect":"c","counts":{"range_ok":1,"range_eligible":2}}`)}
		if matrix, err := Generate(root); err == nil {
			root[matrixPath] = &fstest.MapFile{Data: matrix}
		}
		expectParityError(t, root, "range_counts measures span, not check")
	})
	for _, tc := range []struct{ dialect, capability, row, path string }{
		{"java", "deps", "LX-15", "lx-15-java-deps.md"},
		{"helm", "deps", "LX-31", "lx-31-tool-deps.md"},
		{"kubernetes", "resources", "LX-32", "lx-32-kubernetes-resources.md"},
	} {
		t.Run(tc.row, func(t *testing.T) {
			input := fixtureRegistry()
			ceiling := rule{fact: fact{
				State: "ceiling", Reason: "synthetic limits",
				Evidence: []citation{{Path: fixtureTestPath, Test: "TestFixture"}},
			}, DecidingInput: "additional source evidence"}
			setFact(input, tc.dialect, tc.capability, ceiling)
			rows := []debtEntry{{Dialect: "c", Capability: "check", Row: "LX-3"}}
			want := "ceiling needs " + tc.row + " census evidence"
			expectParityError(t, fixtureTree(t, input, rows), want)

			ceiling.Evidence = []citation{{Path: readingDir + tc.path}}
			setFact(input, tc.dialect, tc.capability, ceiling)
			root := fixtureTree(t, input, rows)
			root[readingDir+tc.path] = &fstest.MapFile{Data: []byte("Draft census.")}
			regenerateFixture(t, root)
			expectParityError(t, root, want)
			root[readingDir+tc.path].Data = []byte(tc.row + " verdict: CEILING\n")
			regenerateFixture(t, root)
			if n, err := CheckParity(root); n != 1 || err != nil {
				t.Fatalf("expected accepted census, got %d, %v", n, err)
			}
		})
	}
}

func regenerateFixture(t *testing.T, root fstest.MapFS) {
	t.Helper()
	matrix, err := Generate(root)
	if err != nil {
		t.Fatal(err)
	}
	root[matrixPath] = &fstest.MapFile{Data: matrix}
}

func expectParityError(t *testing.T, root fs.FS, want string) {
	t.Helper()
	_, err := CheckParity(root)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

var releaseFixture = flag.String("release-fixture", "", "write the synthetic release gate fixture here")

func TestWriteReleaseFixture(t *testing.T) {
	if *releaseFixture == "" {
		t.Skip("the shell integration test requests this fixture")
	}
	root := fixtureTree(t, fixtureRegistry(), []debtEntry{{Dialect: "c", Capability: "check", Row: "LX-3"}})
	if _, err := CheckParity(root); err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(root)) {
		file := root[name]
		path := filepath.Join(*releaseFixture, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestParityEntryWithoutSignature(t *testing.T) {
	input := fixtureRegistry()
	// Ring 2 is checked only when ring 1 has no unmeasured fact.
	setFact(input, "c", "check", rule{fact: fact{State: "ceiling", Reason: "the fixture lacks a parser"}, DecidingInput: "a parser"})
	for _, id := range ringTwo {
		for _, name := range slices.Sorted(maps.Keys(input.Defaults)) {
			if name != "module" && name != "read" {
				input.Evidence = append(input.Evidence, rule{
					fact:          fact{Name: name, State: "ceiling", Reason: "the fixture lacks a parser"},
					DecidingInput: "a parser that emits " + name, Dialects: []string{id},
				})
			}
		}
	}
	exempt := rule{fact: fact{Name: "signature", State: "not-applicable", Reason: noEntrySignature}}
	setFact(input, "taskfile", "signature", exempt)
	if _, err := CheckParity(fixtureTree(t, input, []debtEntry{})); err != nil {
		t.Fatalf("signature of a Taskfile entry: %v", err)
	}
	for _, tc := range []struct{ id, name, reason string }{
		{"taskfile", "check", noEntrySignature},
		{"taskfile", "signature", "another reason"},
		{"justfile", "signature", noEntrySignature},
	} {
		setFact(input, "taskfile", "signature", exempt)
		setFact(input, tc.id, tc.name, rule{fact: fact{State: "not-applicable", Reason: tc.reason}})
		expectParityError(t, fixtureTree(t, input, []debtEntry{}), tc.id+"/"+tc.name+": ring 2 requires an applicable state")
		setFact(input, tc.id, tc.name, rule{fact: fact{State: "ceiling", Reason: "the fixture lacks a parser"}, DecidingInput: "a parser"})
	}
}

func TestParityDocspanWithoutBinder(t *testing.T) {
	inapplicable := func(name, reason string) rule {
		return rule{fact: fact{Name: name, State: "not-applicable", Reason: reason}}
	}
	debt := []debtEntry{{Dialect: "c", Capability: "check", Row: "LX-3"}}
	input := fixtureRegistry()
	setFact(input, "github-actions", "docspan", inapplicable("docspan", noDocBinder))
	if _, err := CheckParity(fixtureTree(t, input, debt)); err != nil {
		t.Fatalf("docspan without a binder: %v", err)
	}
	for _, tc := range []struct{ id, name, reason string }{
		{"github-actions", "check", noDocBinder},
		{"github-actions", "span", noDocBinder},
		{"github-actions", "docspan", "another reason"},
		{"helm", "docspan", noDocBinder},
		{"terraform", "docspan", noDocBinder},
	} {
		input := fixtureRegistry()
		setFact(input, tc.id, tc.name, inapplicable(tc.name, tc.reason))
		expectParityError(t, fixtureTree(t, input, debt), tc.id+"/"+tc.name+": F2 requires an applicable state")
	}
}
