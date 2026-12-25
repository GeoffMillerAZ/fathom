package langcapgen

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var allStates = []string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}

// anyOfOracle states the F22 rule independently of the implementation: the
// group takes its worst applicable member and is inapplicable only when no
// member applies. The view takes the worst of its prerequisites, where an
// inapplicable prerequisite or group makes the view inapplicable.
func anyOfOracle(read, deps, links string) string {
	badness := map[string]int{"proven": 0, "partial": 1, "unmeasured": 2, "ceiling": 3}
	group := "not-applicable"
	for _, s := range []string{deps, links} {
		if s == "not-applicable" {
			continue
		}
		if group == "not-applicable" || badness[s] > badness[group] {
			group = s
		}
	}
	if read == "not-applicable" {
		return group
	}
	if group != "not-applicable" && badness[group] > badness[read] {
		return group
	}
	return read
}

func TestViewStateAnyOf(t *testing.T) {
	v := view{Name: "closure", Needs: []string{"read"}, AnyOf: [][]string{{"deps", "links"}}}
	for _, read := range allStates {
		for _, deps := range allStates {
			for _, links := range allStates {
				states := map[string]string{"read": read, "deps": deps, "links": links}
				got := ViewState(v.Needs, v.AnyOf, func(name string) string { return states[name] })
				if want := anyOfOracle(read, deps, links); got != want {
					t.Errorf("read=%s deps=%s links=%s: got %s, want %s", read, deps, links, got, want)
				}
			}
		}
	}
	for _, tc := range []struct{ read, deps, links, want string }{
		{"proven", "partial", "not-applicable", "partial"},       // Python
		{"proven", "not-applicable", "partial", "partial"},       // Kubernetes
		{"proven", "unmeasured", "not-applicable", "unmeasured"}, // Go
		{"proven", "proven", "partial", "partial"},               // lowest applicable member
		{"proven", "not-applicable", "not-applicable", "proven"},
		{"not-applicable", "not-applicable", "not-applicable", "not-applicable"},
		{"proven", "ceiling", "proven", "ceiling"},
	} {
		states := map[string]string{"read": tc.read, "deps": tc.deps, "links": tc.links}
		if got := ViewState(v.Needs, v.AnyOf, func(name string) string { return states[name] }); got != tc.want {
			t.Errorf("%v: got %s, want %s", tc, got, tc.want)
		}
	}
	// A view without groups keeps the all-of rule and its blocker order.
	plain := ViewState([]string{"read", "deps"}, nil, func(name string) string {
		return map[string]string{"read": "proven", "deps": "not-applicable"}[name]
	})
	if plain != "proven" {
		t.Fatalf("all-of view with an inapplicable member: %s", plain)
	}
}

func TestCapViewStateOnlyLowers(t *testing.T) {
	rank := map[string]int{"proven": 0, "partial": 1, "unmeasured": 2}
	for _, derived := range allStates {
		for _, cap := range append(slices.Clone(allStates), "", "junk") {
			got := CapViewState(derived, cap)
			if cap != "partial" && cap != "unmeasured" {
				if got != derived {
					t.Errorf("cap %q changed %s to %s", cap, derived, got)
				}
				continue
			}
			r, measured := rank[derived]
			if !measured {
				if got != derived {
					t.Errorf("cap %s changed %s to %s", cap, derived, got)
				}
				continue
			}
			if rank[got] < r {
				t.Errorf("cap %s raised %s to %s", cap, derived, got)
			}
			if rank[got] < rank[cap] && derived != got {
				t.Errorf("cap %s on %s gave %s", cap, derived, got)
			}
			if derived == "unmeasured" && got != "unmeasured" {
				t.Errorf("cap %s promoted unmeasured to %s", cap, got)
			}
		}
		if got := CapViewState(derived, ""); got != derived {
			t.Errorf("no cap changed %s to %s", derived, got)
		}
	}
	if got := CapViewState("proven", "partial"); got != "partial" {
		t.Fatalf("cap did not lower proven: %s", got)
	}
}

const (
	viewReading = "docs/bench/readings/library-excellence/view-fixture.md"
	debtRow     = "LX-4"
)

func viewFixture() registry {
	input := fixtureRegistry()
	input.Views = []view{
		{Name: "closure", Needs: []string{"read"}, AnyOf: [][]string{{"deps", "links"}}, Delivery: "planned"},
		{Name: "depsonly", Needs: []string{"deps"}, Delivery: "planned"},
	}
	input.ViewFallback = []viewFallback{
		{View: "closure", Cap: "unmeasured", Reason: "fixture fallback", Row: "LX-40"},
		{View: "depsonly", Cap: "unmeasured", Reason: "fixture fallback", Row: "LX-40"},
	}
	return input
}

func viewTree(t *testing.T, input registry, rows any) fstest.MapFS {
	t.Helper()
	root := fixtureTree(t, input, rows)
	root[viewReading] = &fstest.MapFile{Data: []byte("reading\n")}
	root[planPath].Data = append(root[planPath].Data, []byte("- [ ] LX-40 Graph {id: LX-40}\n")...)
	if matrix, err := Generate(root); err == nil {
		root[matrixPath] = &fstest.MapFile{Data: matrix}
	}
	return root
}

func withEvidence(input registry, entries ...viewEvidence) registry {
	input.ViewEvidence = entries
	return input
}

func capped(view, dialect, cap string) viewEvidence {
	return viewEvidence{View: view, Dialect: dialect, Reading: viewReading, Reason: "fixture cap", Cap: cap}
}

func TestViewEvidenceCapRequiresFallback(t *testing.T) {
	input := viewFixture()
	input.Views = append(input.Views, view{Name: "occurrences", Needs: []string{"read"}, Delivery: "shipped"})
	input.ViewEvidence = []viewEvidence{capped("occurrences", "dockerfile", "unmeasured")}
	_, err := Generate(viewTree(t, input, nil))
	if err == nil || !strings.Contains(err.Error(), "occurrences: a dialect evidence cap needs a view fallback") {
		t.Fatalf("a capped dialect without a fallback must be refused, got %v", err)
	}
}

func TestViewFallbackValidation(t *testing.T) {
	input := viewFixture()
	input.Views = append(input.Views, view{Name: "rows", Needs: []string{"read"}, Delivery: "shipped"})
	good := viewFallback{View: "rows", Cap: "unmeasured", Reason: "fixture fallback", Row: "LX-40"}
	for _, tc := range []struct {
		name string
		edit func(*viewFallback)
		want string
	}{
		{"unknown view", func(f *viewFallback) { f.View = "unknown" }, "unknown view"},
		{"missing reason", func(f *viewFallback) { f.Reason = " " }, "missing reason"},
		{"missing cap", func(f *viewFallback) { f.Cap = "" }, "cap must be"},
		{"proven cap", func(f *viewFallback) { f.Cap = "proven" }, "cap must be"},
		{"missing row", func(f *viewFallback) { f.Row = "" }, "needs a closing row"},
		{"duplicate", func(f *viewFallback) { f.View = "closure" }, "duplicate view fallback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := good
			tc.edit(&f)
			in := input
			in.ViewFallback = append(slices.Clone(input.ViewFallback), f)
			if _, err := Generate(viewTree(t, in, initialDebt())); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("fallback error = %v, want %q", err, tc.want)
			}
		})
	}
	input.ViewFallback = append(input.ViewFallback, good)
	root := viewTree(t, input, initialDebt())
	if _, err := CheckParity(root); err != nil {
		t.Fatal(err)
	}
	matrix, err := decodeTable(root[matrixPath].Data)
	if err != nil {
		t.Fatal(err)
	}
	if got := matrix.FinalViewState("unregistered", "rows"); got != "unmeasured" {
		t.Fatalf("unregistered rows = %s", got)
	}
	if got := matrix.FinalViewState("go", "rows"); got != "proven" {
		t.Fatalf("registered rows = %s", got)
	}
	input.ViewFallback[len(input.ViewFallback)-1].Row = "LX-404"
	expectParityError(t, viewTree(t, input, initialDebt()), "rows: view fallback row LX-404 is not an open closing row")
}

func factDebt(dialect, capability, row string) debtFileEntry {
	return debtFileEntry{debtEntry: debtEntry{Dialect: dialect, Capability: capability, Row: row}}
}

func viewDebt(dialect, view, row string) debtFileEntry {
	return debtFileEntry{debtEntry: debtEntry{Dialect: dialect, Row: row}, View: view}
}

func initialDebt(extra ...debtFileEntry) []debtFileEntry {
	return append([]debtFileEntry{factDebt("c", "check", "LX-3")}, extra...)
}

func TestViewEvidenceGrammar(t *testing.T) {
	good := capped("closure", "dockerfile", "partial")
	input := withEvidence(viewFixture(), good)
	root := viewTree(t, input, initialDebt(viewDebt("dockerfile", "closure", "LX-40")))
	if _, err := CheckParity(root); err != nil {
		t.Fatalf("accepted entry refused: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(e *viewEvidence)
		want   string
	}{
		{"unknown view", func(e *viewEvidence) { e.View = "nonesuch" }, "unknown view"},
		{"unknown dialect", func(e *viewEvidence) { e.Dialect = "nonesuch" }, "unknown dialect"},
		{"empty reason", func(e *viewEvidence) { e.Reason = " " }, "missing reason"},
		{"missing reading", func(e *viewEvidence) { e.Reading = "docs/bench/readings/library-excellence/absent.md" }, "absent.md"},
		{"not a reading path", func(e *viewEvidence) { e.Reading = "pkg/lang/lx_fixture_test.go" }, "invalid reading path"},
		{"cap cannot raise", func(e *viewEvidence) { e.Cap = "proven" }, "invalid cap"},
		{"cap is a state", func(e *viewEvidence) { e.Cap = "complete" }, "invalid cap"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := good
			tc.mutate(&e)
			_, err := Generate(viewTree(t, withEvidence(viewFixture(), e), nil))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("duplicate", func(t *testing.T) {
		_, err := Generate(viewTree(t, withEvidence(viewFixture(), good, capped("closure", "dockerfile", "unmeasured")), nil))
		if err == nil || !strings.Contains(err.Error(), "duplicate view evidence") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestViewEvidenceUnmeasuredNotPromoted(t *testing.T) {
	// dockerfile deps and links are proven in the fixture, so derive an
	// unmeasured view from a fact left unmeasured instead.
	input := viewFixture()
	setFact(input, "go", "deps", rule{fact: fact{State: "unmeasured", Reason: "fixture gap"}})
	rows := initialDebt(factDebt("go", "deps", "LX-13"))
	root := fixtureTree(t, input, rows)
	root[planPath].Data = append(root[planPath].Data, []byte("- [ ] LX-13 Go deps {id: LX-13}\n")...)
	for _, cap := range []string{"", "partial", "unmeasured"} {
		input2 := withEvidence(input, viewEvidence{View: "closure", Dialect: "go", Reading: viewReading, Reason: "claims a measurement", Cap: cap})
		root2 := maps.Clone(root)
		root2[inputPath] = fixtureJSON(t, input2)
		root2[viewReading] = &fstest.MapFile{Data: []byte("reading\n")}
		matrix, err := Generate(root2)
		if err != nil {
			t.Fatal(err)
		}
		tbl, err := decodeTable(matrix)
		if err != nil {
			t.Fatal(err)
		}
		if got := tbl.FinalViewState("go", "closure"); got != "unmeasured" {
			t.Errorf("cap %q promoted an unmeasured view to %s", cap, got)
		}
	}
}

func TestViewDebtGrammar(t *testing.T) {
	input := withEvidence(viewFixture(), capped("closure", "dockerfile", "partial"))
	debt := viewDebt("dockerfile", "closure", "LX-40")
	root := viewTree(t, input, initialDebt(debt))
	if n, err := CheckParity(root); err != nil || n != 1 {
		t.Fatalf("accepted view debt: %d, %v (fact debt count must exclude view debt)", n, err)
	}
	for _, tc := range []struct {
		name string
		rows []debtFileEntry
		want string
	}{
		{"unknown view", initialDebt(viewDebt("dockerfile", "nonesuch", "LX-40")), "unknown view"},
		{"unknown dialect", initialDebt(viewDebt("nonesuch", "closure", "LX-40")), "unknown dialect"},
		{"missing row", initialDebt(viewDebt("dockerfile", "closure", "")), "needs a closing row"},
		{"row not open", initialDebt(viewDebt("dockerfile", "closure", "LX-404")), "LX-404 is not an open closing row"},
		{"proven view", initialDebt(debt, viewDebt("c", "closure", "LX-40")), "c/closure: view debt on a proven view"},
		{"not applicable view", initialDebt(debt, viewDebt("kubernetes", "depsonly", "LX-40")), "kubernetes/depsonly: view debt on a not-applicable view"},
		{"duplicate", initialDebt(debt, debt), "dockerfile/closure: duplicate view debt"},
		{"capability and view", initialDebt(debtFileEntry{debtEntry{Dialect: "dockerfile", Capability: "deps", Row: "LX-40"}, "closure"}), "names both a capability and a view"},
		{"cap without debt", initialDebt(), "dockerfile/closure: a capped view needs view debt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := maps.Clone(root)
			r[debtPath] = fixtureJSON(t, tc.rows)
			expectParityError(t, r, tc.want)
		})
	}
	t.Run("fact debt checks stay enforced", func(t *testing.T) {
		r := maps.Clone(root)
		r[debtPath] = fixtureJSON(t, []debtFileEntry{debt})
		expectParityError(t, r, "c/check: unlisted unmeasured pair")
		r[debtPath] = fixtureJSON(t, initialDebt(debt, factDebt("go", "check", "LX-3")))
		expectParityError(t, r, "go/check: debt does not name an applicable unmeasured pair")
	})
}

func TestViewGenerationDeterministic(t *testing.T) {
	a := capped("closure", "dockerfile", "partial")
	b := capped("closure", "kubernetes", "unmeasured")
	c := capped("depsonly", "dockerfile", "partial")
	var first []byte
	for _, order := range [][]viewEvidence{{a, b, c}, {c, b, a}, {b, a, c}} {
		root := viewTree(t, withEvidence(viewFixture(), slices.Clone(order)...), nil)
		got, err := Generate(root)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := Generate(root)
		if string(got) != string(again) {
			t.Fatal("two generations differ")
		}
		if first == nil {
			first = got
		} else if string(first) != string(got) {
			t.Fatal("generation depends on evidence order")
		}
	}
}

func TestViewAnyOfGrammar(t *testing.T) {
	for _, tc := range []struct {
		name  string
		anyOf [][]string
		needs []string
		want  string
	}{
		{"one member", [][]string{{"deps"}}, []string{"read"}, "any-of group needs two"},
		{"unknown fact", [][]string{{"deps", "nonesuch"}}, []string{"read"}, "unknown fact"},
		{"repeats a need", [][]string{{"deps", "read"}}, []string{"read"}, "repeats"},
		{"repeated member", [][]string{{"deps", "deps"}}, []string{"read"}, "repeats"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := fixtureRegistry()
			input.Views = []view{{Name: "closure", Needs: tc.needs, AnyOf: tc.anyOf, Delivery: "planned"}}
			_, err := Generate(fixtureTree(t, input, initialDebt()))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestViewDebtRefusedOnCeilingView(t *testing.T) {
	input := viewFixture()
	input.Views = append(input.Views, view{Name: "checkonly", Needs: []string{"read", "check"}, Delivery: "planned"})
	setFact(input, "go", "check", rule{fact: fact{State: "ceiling", Reason: "fixture limit"}, DecidingInput: "a checker"})
	root := viewTree(t, input, initialDebt(viewDebt("go", "checkonly", "LX-40")))
	expectParityError(t, root, "go/checkonly: view debt on a ceiling view")
}

func TestViewEvidenceRefusedOnNotApplicableView(t *testing.T) {
	input := withEvidence(viewFixture(), capped("depsonly", "kubernetes", "partial"))
	root := viewTree(t, input, initialDebt())
	expectParityError(t, root, "kubernetes/depsonly: view evidence on a not-applicable view")
}

// TestViewCapNeedsDebtEvenWhenUnchanged is the F22-R2 removed-entry control: a
// capped cell owes view debt whether or not the cap changes its state, so no
// reading's limit loses its owner when the derived state already sits at the cap.
func TestViewCapNeedsDebtEvenWhenUnchanged(t *testing.T) {
	input := viewFixture()
	setFact(input, "go", "deps", rule{fact: fact{State: "unmeasured", Reason: "fixture gap"}})
	input = withEvidence(input, viewEvidence{View: "closure", Dialect: "go", Reading: viewReading, Reason: "fixture cap", Cap: "unmeasured"})
	debt := initialDebt(factDebt("go", "deps", "LX-13"), viewDebt("go", "closure", "LX-40"))
	root := viewTree(t, input, debt)
	root[planPath].Data = append(root[planPath].Data, []byte("- [ ] LX-13 Go deps {id: LX-13}\n")...)
	if _, err := CheckParity(root); err != nil {
		t.Fatalf("capped cell with debt refused: %v", err)
	}
	r := maps.Clone(root)
	r[debtPath] = fixtureJSON(t, debt[:2])
	expectParityError(t, r, "go/closure: a capped view needs view debt")
}

// TestViewShippedAnyOfNeedsEvidence is the K71 control: an any-of view that
// ships and reads proven or partial must cite a reading. Planned cells and
// shipped cells that stay unmeasured need none.
func TestViewShippedAnyOfNeedsEvidence(t *testing.T) {
	input := viewFixture()
	setFact(input, "go", "deps", rule{fact: fact{State: "unmeasured", Reason: "fixture gap"}})
	debt := initialDebt(factDebt("go", "deps", "LX-13"))
	tree := func(in registry) fstest.MapFS {
		t.Helper()
		root := viewTree(t, in, debt)
		root[planPath].Data = append(root[planPath].Data, []byte("- [ ] LX-13 Go deps {id: LX-13}\n")...)
		return root
	}
	if _, err := CheckParity(tree(input)); err != nil {
		t.Fatalf("planned cells refused: %v", err)
	}
	input.Views[0].Delivery = "shipped"
	tbl := func(in registry) table {
		t.Helper()
		matrix, err := Generate(tree(in))
		if err != nil {
			t.Fatal(err)
		}
		out, err := decodeTable(matrix)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}(input)
	var measured []string
	for _, id := range slices.Sorted(maps.Keys(tbl.Dialects)) {
		switch tbl.FinalViewState(id, "closure") {
		case "proven", "partial":
			measured = append(measured, id)
		}
	}
	if slices.Contains(measured, "go") || len(measured) < 2 {
		t.Fatalf("fixture must hold an unmeasured go cell and measured cells: %v", measured)
	}
	cite := func(ids []string) registry {
		in := input
		in.ViewEvidence = nil
		for _, id := range ids {
			in.ViewEvidence = append(in.ViewEvidence, viewEvidence{View: "closure", Dialect: id, Reading: viewReading, Reason: "fixture reading"})
		}
		return in
	}
	if _, err := CheckParity(tree(cite(measured))); err != nil {
		t.Fatalf("every measured shipped cell cited (go unmeasured, uncited), refused: %v", err)
	}
	for _, missing := range measured {
		rest := slices.DeleteFunc(slices.Clone(measured), func(id string) bool { return id == missing })
		want := missing + "/closure: a shipped any-of view at " + tbl.FinalViewState(missing, "closure") + " needs view evidence"
		t.Run(missing, func(t *testing.T) { expectParityError(t, tree(cite(rest)), want) })
	}
}

// TestViewFactsT22 pins the T22 rule the generator shares with
// Reader.CapabilityMatrix: only planned views of the three link-load tool
// dialects read an inapplicable deps as unmeasured.
func TestViewFactsT22(t *testing.T) {
	state := func(name string) string {
		if name == "deps" {
			return "not-applicable"
		}
		return "proven"
	}
	for _, tc := range []struct {
		dialect, delivery, deps, links string
	}{
		{"docker-compose", "planned", "unmeasured", "proven"},
		{"github-actions", "planned", "unmeasured", "proven"},
		{"kustomize", "planned", "unmeasured", "proven"},
		{"kustomize", "shipped", "not-applicable", "proven"},
		{"helm", "planned", "not-applicable", "proven"},
		{"kubernetes", "planned", "not-applicable", "proven"},
	} {
		got := ViewFacts(tc.dialect, tc.delivery, state)
		if got("deps") != tc.deps || got("links") != tc.links {
			t.Errorf("%s %s: deps %s links %s, want %s %s", tc.dialect, tc.delivery, got("deps"), got("links"), tc.deps, tc.links)
		}
	}
	tbl := table{
		Views:    []view{{Name: "sbom", Needs: []string{"read", "deps"}, Delivery: "planned"}},
		Dialects: map[string][]fact{"kustomize": {{Name: "deps", State: "not-applicable"}, {Name: "read", State: "proven"}}},
	}
	if got := tbl.FinalViewState("kustomize", "sbom"); got != "unmeasured" {
		t.Errorf("generator kustomize sbom = %s, want unmeasured as the runtime reads it", got)
	}
}

// TestViewRealRegistryDebtControls removes each real capped cell's view debt
// in turn: parity must refuse every removal, Python's LX-56 entries included
// once their cells carry a cap.
func TestViewRealRegistryDebtControls(t *testing.T) {
	base := func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	}
	if _, err := checkParity(base); err != nil {
		t.Fatalf("real registry: %v", err)
	}
	rows, err := decodeFile[[]debtFileEntry](base, debtPath)
	if err != nil {
		t.Fatal(err)
	}
	input, err := decodeFile[registry](base, inputPath)
	if err != nil {
		t.Fatal(err)
	}
	cappedCells := map[pair]bool{}
	for _, e := range input.ViewEvidence {
		if e.Cap != "" {
			cappedCells[pair{e.Dialect, e.View}] = true
		}
	}
	if len(cappedCells) == 0 {
		t.Fatal("the real registry holds no capped cell to control")
	}
	removed := 0
	for i, row := range rows {
		key := pair{row.Dialect, row.View}
		if row.View == "" || !cappedCells[key] {
			continue
		}
		rest := append(slices.Clone(rows[:i]), rows[i+1:]...)
		read := func(path string) ([]byte, error) {
			if path == debtPath {
				return json.Marshal(rest)
			}
			return base(path)
		}
		_, err := checkParity(read)
		if want := fmt.Sprintf("%s: a capped view needs view debt", key); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("removing %s debt: error = %v, want %q", key, err, want)
		}
		removed++
	}
	if removed != len(cappedCells) {
		t.Errorf("controlled %d removals, want one per capped cell (%d)", removed, len(cappedCells))
	}
}

// realRead reads the repository's own registry, debt, plan, matrix and
// readings. A non-nil input replaces the registry's raw JSON, and the matrix is
// then regenerated from it, so only the rule under test can fail.
func realRead(t *testing.T, input map[string]any, debt []debtFileEntry) readSource {
	t.Helper()
	base := func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	}
	var read readSource
	read = func(path string) ([]byte, error) {
		switch {
		case path == inputPath && input != nil:
			return json.Marshal(input)
		case path == debtPath && debt != nil:
			return json.Marshal(debt)
		case path == matrixPath && input != nil:
			reg, err := decodeFile[registry](read, inputPath)
			if err != nil {
				return nil, err
			}
			generated, err := build(read, reg)
			if err != nil {
				return nil, err
			}
			return marshalTable(generated)
		}
		return base(path)
	}
	return read
}

func isPythonGraphDebt(row debtFileEntry) bool {
	return row.Dialect == "python" && slices.Contains([]string{"closure", "cycles", "paths"}, row.View)
}

// pythonGraphDebt pins the Python view debt after the LX-40 reread. LX-40d
// owns the remaining Python closure, cycles and paths measurement.
func pythonGraphDebt(rows []debtFileEntry) error {
	got := map[string]string{}
	for _, row := range rows {
		if isPythonGraphDebt(row) {
			if prev, dup := got[row.View]; dup {
				return fmt.Errorf("python/%s: two debts (%s, %s)", row.View, prev, row.Row)
			}
			got[row.View] = row.Row
		}
	}
	want := map[string]string{"closure": "LX-40d", "cycles": "LX-40d", "paths": "LX-40d"}
	if !maps.Equal(got, want) {
		return fmt.Errorf("python graph view debt = %v, want %v", got, want)
	}
	return nil
}

// TestViewPythonGraphDebtPinned is FIX 2's registry control: the real registry
// holds exactly Python's three graph debts owned by LX-40d, and removing any one
// or substituting another open row for its owner is caught, although parity
// alone accepts the substitution.
func TestViewPythonGraphDebtPinned(t *testing.T) {
	read := realRead(t, nil, nil)
	rows, err := decodeFile[[]debtFileEntry](read, debtPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := pythonGraphDebt(rows); err != nil {
		t.Fatalf("real registry: %v", err)
	}
	if _, err := checkParity(read); err != nil {
		t.Fatalf("real registry parity: %v", err)
	}
	others := []string{"LX-40c", "LX-40"}
	checked := 0
	for i, row := range rows {
		if !isPythonGraphDebt(row) {
			continue
		}
		removed := append(slices.Clone(rows[:i]), rows[i+1:]...)
		if pythonGraphDebt(removed) == nil {
			t.Errorf("removing python/%s debt not caught", row.View)
		}
		for _, other := range others {
			swapped := slices.Clone(rows)
			swapped[i].Row = other
			if _, err := checkParity(realRead(t, nil, swapped)); err != nil {
				t.Fatalf("substituting %s for python/%s: parity refused (%v); the control must not rest on parity", other, row.View, err)
			}
			if pythonGraphDebt(swapped) == nil {
				t.Errorf("substituting %s for python/%s debt not caught", other, row.View)
			}
		}
		checked++
	}
	if checked != 3 {
		t.Fatalf("controlled %d python graph debts, want 3", checked)
	}
}

// TestViewNeedsNonGoCappedOnLX67f is F219's registry control: the needs verb
// reads Go imports only, so on the real registry no other dialect reads needs
// as proven or partial, and every dialect whose needs view is capped at
// unmeasured owes a view debt on LX-67f.
func TestViewNeedsNonGoCappedOnLX67f(t *testing.T) {
	read := realRead(t, nil, nil)
	matrix, err := decodeFile[table](read, matrixPath)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decodeFile[[]debtFileEntry](read, debtPath)
	if err != nil {
		t.Fatal(err)
	}
	needs, ok := matrix.viewByName("needs")
	if !ok {
		t.Fatal("no needs view in the registry")
	}
	capped := 0
	for _, dialect := range slices.Sorted(maps.Keys(matrix.Dialects)) {
		if dialect == "go" {
			continue
		}
		switch state := matrix.FinalViewState(dialect, "needs"); state {
		case "proven", "partial":
			t.Errorf("%s/needs reads %s, but the needs verb reads Go imports only", dialect, state)
		case "unmeasured":
			if matrix.derivedViewState(dialect, needs) == "unmeasured" {
				continue // uncapped: no cap to owe a debt
			}
			capped++
			if !slices.ContainsFunc(rows, func(r debtFileEntry) bool {
				return r.Dialect == dialect && r.View == "needs" && r.Row == "LX-67f"
			}) {
				t.Errorf("%s/needs is capped at unmeasured with no view debt on LX-67f", dialect)
			}
		}
	}
	if capped == 0 {
		t.Fatal("no capped needs cell found: the control saw nothing")
	}
}

// TestViewDeltaCUECappedOnLX74h is F222's registry control: the delta verb
// compares CUE only in part (fields written once and reached through plain
// struct braces), so the CUE delta cell is capped at partial and owes a view
// debt on the open row LX-74h.
func TestViewDeltaCUECappedOnLX74h(t *testing.T) {
	read := realRead(t, nil, nil)
	matrix, err := decodeFile[table](read, matrixPath)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decodeFile[[]debtFileEntry](read, debtPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := matrix.FinalViewState("cue", "delta"); got != "partial" {
		t.Errorf("cue/delta reads %s, want partial", got)
	}
	if !slices.ContainsFunc(rows, func(r debtFileEntry) bool {
		return r.Dialect == "cue" && r.View == "delta" && r.Row == "LX-74h"
	}) {
		t.Error("cue/delta has no view debt on LX-74h")
	}
}

// TestViewShippedPartialNeedsEvidence is FIX 2's K71 partial case on the real
// registry: Python reads read proven and deps partial, so shipping closure
// derives partial; without a Python citation parity refuses it, and the cited
// reading clears it.
func TestViewShippedPartialNeedsEvidence(t *testing.T) {
	raw, err := realRead(t, nil, nil)(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	shipped := false
	for _, v := range input["views"].([]any) {
		if v := v.(map[string]any); v["name"] == "closure" {
			v["delivery"] = "shipped"
			shipped = true
		}
	}
	if !shipped {
		t.Fatal("no closure view in the registry")
	}
	const reading = "docs/bench/readings/dependency-edges/dep-m2.md"
	isPythonClosure := func(e any) bool {
		m := e.(map[string]any)
		return m["dialect"] == "python" && m["view"] == "closure"
	}
	// cite adds a citation for a cell that has none, so the test holds whether
	// or not the registry already cites the reading.
	cite := func(dialect string) {
		ev, _ := input["view_evidence"].([]any)
		if slices.ContainsFunc(ev, func(e any) bool {
			m := e.(map[string]any)
			return m["dialect"] == dialect && m["view"] == "closure"
		}) {
			return
		}
		input["view_evidence"] = append(ev, map[string]any{"view": "closure", "dialect": dialect, "reading": reading, "reason": "fixture citation"})
	}
	// Cite Python, then every other cell parity asks for, until parity passes.
	cite("python")
	var perr error
	for range 64 {
		if _, perr = checkParity(realRead(t, input, nil)); perr == nil {
			break
		}
		head, _, _ := strings.Cut(perr.Error(), " ")
		dialect, ok := strings.CutSuffix(head, "/closure:")
		if !ok || dialect == "python" || !strings.Contains(perr.Error(), "needs view evidence") {
			t.Fatalf("unexpected parity error: %v", perr)
		}
		cite(dialect)
	}
	if perr != nil {
		t.Fatalf("fully cited registry refused: %v", perr)
	}
	// Withdraw Python's citations alone: its partial cell is the one refused.
	ev := input["view_evidence"].([]any)
	if !slices.ContainsFunc(ev, isPythonClosure) {
		t.Fatal("no python closure citation to withdraw")
	}
	input["view_evidence"] = slices.DeleteFunc(slices.Clone(ev), isPythonClosure)
	want := "python/closure: a shipped any-of view at partial needs view evidence"
	if _, err := checkParity(realRead(t, input, nil)); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
	input["view_evidence"] = ev
	if _, err := checkParity(realRead(t, input, nil)); err != nil {
		t.Fatalf("cited python closure still refused: %v", err)
	}
}
