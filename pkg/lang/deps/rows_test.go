package deps_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/internal/langrowtest"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func linesOfRows(t testing.TB, rows []deps.Row) []string {
	t.Helper()
	var b bytes.Buffer
	if err := view.WriteLines(&b, rows); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if out == "" || !strings.HasSuffix(out, "\n") {
		t.Fatalf("lines %q do not end in a newline", out)
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

func sampleFile() deps.FileDeps {
	return deps.FileDeps{
		Path: "a.go", Dialect: "go", Measured: false, Trusted: true, Complete: false,
		CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport},
		Edges: []deps.Edge{
			{From: "a.go", Kind: deps.KindImport, Raw: "b", To: "b.go", Resolution: deps.ResolvedFile, Line: 3, Provenance: deps.ProvenanceBuiltin},
			{From: "a.go", Kind: deps.KindImport, Raw: "x/y", To: "go:x/y", Resolution: deps.ResolvedExternal, Version: "v1.2.3", Line: 4, Provenance: deps.ProvenanceBuiltin},
		},
		Unknowns: []deps.Unknown{
			{From: "a.go", Code: deps.UnknownDynamicImport, Raw: "***", Line: 9, DecidableBy: []deps.DecidableBy{deps.DecideObservation, deps.DecideDeclaration}},
			{From: "a.go", Code: deps.UnknownUnmeasuredReader},
		},
	}
}

// HLP-15: the rows of one file are its file row, then its edges, then its unknowns, each in array order, and the
// file row carries every field of FileDeps except the two arrays.
func TestRowsOrderAndShape(t *testing.T) {
	got := linesOfRows(t, append([]deps.Row{deps.Header(1)}, deps.Rows(sampleFile())...))
	want := []string{
		`{"row":"header","rows_version":2,"schema_version":1,"schema":"deps-rows","tier":"provisional"}`,
		`{"row":"file","path":"a.go","dialect":"go","measured":false,"trusted":true,"complete":false,"complete_kinds":["embed","import"]}`,
		`{"row":"edge","path":"a.go","i":0,"from":"a.go","kind":"import","raw":"b","to":"b.go","resolution":"file","version":"","line":3,"provenance":"builtin"}`,
		`{"row":"edge","path":"a.go","i":1,"from":"a.go","kind":"import","raw":"x/y","to":"go:x/y","resolution":"external","version":"v1.2.3","line":4,"provenance":"builtin"}`,
		`{"row":"unknown","path":"a.go","i":0,"from":"a.go","code":"dynamic-import","raw":"***","line":9,"decidable_by":["observation","declaration"]}`,
		`{"row":"unknown","path":"a.go","i":1,"from":"a.go","code":"unmeasured-reader","raw":"","line":0,"decidable_by":[]}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows differ\n--- got\n%s\n--- want\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// decidable_by is always an array in a row, also when the Unknown holds none (a nil slice).
func TestRowsDecidableByIsAnArray(t *testing.T) {
	f := deps.FileDeps{Path: "a.go", Unknowns: []deps.Unknown{{From: "a.go", Code: deps.UnknownParseError}}}
	lines := linesOfRows(t, deps.Rows(f))
	if !strings.Contains(lines[1], `"decidable_by":[]`) {
		t.Errorf("unknown row %s lacks an empty decidable_by array", lines[1])
	}
}

// Rows hold copies: changing the FileDeps afterwards changes no row already returned.
func TestRowsAreCopies(t *testing.T) {
	f := sampleFile()
	rows := deps.Rows(f)
	before := linesOfRows(t, rows)
	f.Edges[0].To = "changed"
	f.Unknowns[0].DecidableBy[0] = deps.DecideLockfile
	f.Path = "changed"
	f.CompleteKinds[0] = deps.KindExec
	if after := linesOfRows(t, rows); !reflect.DeepEqual(before, after) {
		t.Errorf("rows changed with their source\n%v\n%v", before, after)
	}
}

// Equal input gives equal bytes.
func TestRowsAreDeterministic(t *testing.T) {
	a := linesOfRows(t, deps.Rows(sampleFile()))
	b := linesOfRows(t, deps.Rows(sampleFile()))
	if !reflect.DeepEqual(a, b) {
		t.Error("equal inputs gave different rows")
	}
}

// fill sets every field of the struct v points to a non-zero value: a string, a bool, an integer or a slice of
// those. It fails on a kind it cannot fill, so a new field of another kind makes the drift test say so.
func fill(t *testing.T, v reflect.Value) {
	t.Helper()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if !v.Type().Field(i).IsExported() {
			continue
		}
		switch f.Kind() {
		case reflect.String:
			f.SetString("x")
		case reflect.Bool:
			f.SetBool(true)
		case reflect.Int:
			f.SetInt(7)
		case reflect.Slice:
			s := reflect.MakeSlice(f.Type(), 1, 1)
			if s.Index(0).Kind() == reflect.String {
				s.Index(0).SetString("y")
			} else if s.Index(0).Kind() == reflect.Struct {
				fill(t, s.Index(0))
			} else {
				t.Fatalf("field %s: cannot fill a slice of %s", v.Type().Field(i).Name, s.Index(0).Kind())
			}
			f.Set(s)
		default:
			t.Fatalf("field %s of %s: cannot fill kind %s: extend the rows, the schemas and this guard", v.Type().Field(i).Name, v.Type(), f.Kind())
		}
	}
}

func keysOf(t *testing.T, line string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func tagsOf(rt reflect.Type) []string {
	var out []string
	for i := 0; i < rt.NumField(); i++ {
		if tag, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ","); tag != "" && tag != "-" {
			out = append(out, tag)
		}
	}
	return out
}

// HLP-15 drift guard, rows side: every JSON tag of FileDeps (the two arrays apart), Edge and Unknown is a key of
// its row. A new field of FileDeps needs a FileRow field and a copy in Rows. The compiler does not enforce that (the
// positional literal in Rows fails only when a FileRow field has no copy), so this test and TestFileDepsTagsPinned
// carry the guarantee. Values are checked by TestFileRowValues. The schema side of the guard is in cmd/fathom-lang:
// a field a schema lacks fails there.
func TestRowsCarryEveryJSONTag(t *testing.T) {
	var f deps.FileDeps
	fill(t, reflect.ValueOf(&f).Elem())
	rows := deps.Rows(f)
	if len(rows) != 3 {
		t.Fatalf("%d rows, want a file row, an edge row and an unknown row", len(rows))
	}
	lines := linesOfRows(t, rows)
	check := func(kind string, line string, rt reflect.Type, skip ...string) {
		keys := keysOf(t, line)
		want := []string{"row"}
		if kind != "file" {
			want = append(want, "path", "i")
		}
		for _, tag := range tagsOf(rt) {
			if !contains(skip, tag) {
				want = append(want, tag)
			}
		}
		for _, tag := range want {
			if _, ok := keys[tag]; !ok {
				t.Errorf("%s row lacks %q", kind, tag)
			}
		}
		if len(keys) != len(want) {
			t.Errorf("%s row has %d keys, want the %d of its row key and its struct: %v", kind, len(keys), len(want), want)
		}
	}
	check("file", lines[0], reflect.TypeOf(deps.FileDeps{}), "edges", "unknowns")
	check("edge", lines[1], reflect.TypeOf(deps.Edge{}))
	check("unknown", lines[2], reflect.TypeOf(deps.Unknown{}))
	if _, ok := keysOf(t, lines[0])["edges"]; ok {
		t.Error("the file row carries edges")
	}
	if _, ok := keysOf(t, lines[0])["unknowns"]; ok {
		t.Error("the file row carries unknowns")
	}
}

// Each scalar of FileDeps and CompleteKinds, set alone, shows in the file row under its own key with its own value, so a swap of two
// copies in Rows fails here (TestRowsCarryEveryJSONTag sets every bool alike and cannot see one).
func TestFileRowValues(t *testing.T) {
	rt := reflect.TypeOf(deps.FileDeps{})
	for i := 0; i < rt.NumField(); i++ {
		var f deps.FileDeps
		f.Path, f.Dialect = "p", "d"
		fv := reflect.ValueOf(&f).Elem().Field(i)
		switch name := rt.Field(i).Name; {
		case rt.Field(i).Type.Kind() == reflect.Bool:
			fv.SetBool(true)
		case name == "CompleteKinds":
			fv.Set(reflect.ValueOf([]deps.Kind{deps.KindEmbed, deps.KindImport}))
		default:
			continue
		}
		nested, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		var want map[string]any
		if err := json.Unmarshal(nested, &want); err != nil {
			t.Fatal(err)
		}
		delete(want, "edges")
		delete(want, "unknowns")
		want["row"] = "file"
		rows := deps.Rows(f)
		var got map[string]any
		if err := json.Unmarshal([]byte(linesOfRows(t, rows)[0]), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s alone: file row %v, want %v", rt.Field(i).Name, got, want)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// The JSON tags of FileDeps are pinned here as well: a new field makes this fail until the rows, both schemas and
// the guards are extended on purpose.
func TestFileDepsTagsPinned(t *testing.T) {
	want := []string{"path", "dialect", "measured", "trusted", "complete", "complete_kinds", "edges", "unknowns", "supplied_resolver"}
	if got := tagsOf(reflect.TypeOf(deps.FileDeps{})); !reflect.DeepEqual(got, want) {
		t.Errorf("deps.FileDeps JSON tags are %v, want %v: extend the schemas deps and deps-rows, and this pin", got, want)
	}
}

// HLP-15 lossless: the nested document rebuilds from the rows alone, byte for byte, for the reader's output on
// the control tree and the other testdata trees, and for the pinned FileDeps golden.
func TestRowsLossless(t *testing.T) {
	roots := map[string][]string{
		"testdata/control":    {"app/main.go", "app/companion.go", "lib/lib.go", "data/data.go", "go.mod"},
		"testdata/python":     {"app/main.py", "app/core.py", "app/child.py", "app/__init__.py", "top.py"},
		"testdata/tsjs":       {"forms.ts", "forms.js"},
		"testdata/dockerfile": {"multistage.Dockerfile", "absent.Dockerfile"},
	}
	total := 0
	for root, paths := range roots {
		reader, err := deps.New(deps.TrustUnmeasured("go"))
		if err != nil {
			t.Fatal(err)
		}
		inputs := make([]deps.Input, len(paths))
		for i, p := range paths {
			inputs[i] = deps.Input{Path: p}
		}
		files, _ := reader.ReadFiles(t.Context(), os.DirFS(root), inputs) // an absent file is an error and an entry
		if len(files) != len(paths) {
			t.Fatalf("%s: read %d files, want %d", root, len(files), len(paths))
		}
		assertLossless(t, root, files)
		total += len(files)
	}
	var golden deps.FileDeps
	b, err := os.ReadFile("testdata/go-module-local-replacement.golden.json")
	if err != nil || json.Unmarshal(b, &golden) != nil {
		t.Fatalf("golden: %v", err)
	}
	assertLossless(t, "golden", []deps.FileDeps{golden})
	supplied := golden
	supplied.SuppliedResolver = true
	assertLossless(t, "golden supplied_resolver", []deps.FileDeps{supplied})
	kinds := golden
	kinds.CompleteKinds = []deps.Kind{deps.KindEmbed, deps.KindImport}
	assertLossless(t, "golden complete_kinds", []deps.FileDeps{kinds})
	implied := golden
	implied.Edges = append([]deps.Edge(nil), golden.Edges...)
	if len(implied.Edges) == 0 {
		t.Fatal("golden has no edge to mark implied")
	}
	implied.Edges[0].Implied = true
	assertLossless(t, "golden implied", []deps.FileDeps{implied})
	if total < 10 {
		t.Errorf("only %d files measured", total)
	}
}

func assertLossless(t *testing.T, name string, files []deps.FileDeps) {
	t.Helper()
	rows := []deps.Row{deps.Header(1)}
	for _, f := range files {
		rows = append(rows, deps.Rows(f)...)
	}
	want, err := langrowtest.DepsNested(1, files)
	if err != nil {
		t.Fatal(err)
	}
	got, err := langrowtest.DepsRebuild(linesOfRows(t, rows))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s: the rebuilt document differs from the nested one\n--- rebuilt\n%s\n--- nested\n%s", name, got, want)
	}
}

// A file read that failed is a file with one unknown, and its rows say so, so no consumer reads it as a file with
// no dependencies.
func TestRowsOfUnreadableFile(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	files, readErr := reader.ReadFiles(t.Context(), fstest.MapFS{}, []deps.Input{{Path: "absent.go"}})
	if readErr == nil || len(files) != 1 || files[0].Complete {
		t.Fatalf("setup: %v %+v", readErr, files)
	}
	lines := linesOfRows(t, deps.Rows(files[0]))
	if !strings.Contains(lines[0], `"complete":false`) || !strings.Contains(strings.Join(lines[1:], "\n"), `"code":"missing-config"`) {
		t.Errorf("rows of an unreadable file: %v", lines)
	}
}

// HLP-15: Rows prints a nil array as an empty one, so the rebuild is exact only while the readers never return a
// nil Edges, Unknowns or DecidableBy. This pins that assumption, for a read file and for an unreadable one.
func TestReadersNeverReturnNilArrays(t *testing.T) {
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"app/main.go", "lib/lib.go", "go.mod", "absent.go"}
	inputs := make([]deps.Input, len(paths))
	for i, p := range paths {
		inputs[i] = deps.Input{Path: p}
	}
	files, _ := reader.ReadFiles(t.Context(), os.DirFS("testdata/control"), inputs)
	if len(files) != len(paths) {
		t.Fatalf("read %d files, want %d", len(files), len(paths))
	}
	for _, f := range files {
		if f.Edges == nil || f.Unknowns == nil {
			t.Errorf("%s: nil Edges or Unknowns", f.Path)
		}
		for _, u := range f.Unknowns {
			if u.DecidableBy == nil {
				t.Errorf("%s: unknown %s has nil DecidableBy", f.Path, u.Code)
			}
		}
	}
}

// T110-R6 and T112-R6 authorize the dependency rows v2 change for tree skip rows; extract rows keep their own version.
func TestRowsVersionPinned(t *testing.T) {
	if deps.RowsVersion != 2 {
		t.Errorf("deps.RowsVersion = %d, want 2", deps.RowsVersion)
	}
	if h := deps.Header(1); h.Header.RowsVersion != 2 {
		t.Errorf("deps header rows_version = %d, want 2", h.Header.RowsVersion)
	}
}
