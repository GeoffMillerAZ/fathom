package change

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestListMaskTasks(t *testing.T) {
	got, err := ListMaskTasks(context.Background(), os.DirFS("testdata/tasks"), TaskLimits{})
	if err != nil {
		t.Fatal(err)
	}
	var tasks, left []string
	for _, task := range got.Tasks {
		row := task.Name + " " + strings.Join(task.Tests, ",")
		for _, imp := range task.Imports {
			row += " -" + imp.Path
		}
		tasks = append(tasks, row)
	}
	for _, l := range got.LeftOut {
		left = append(left, l.Name+" "+l.Reason)
	}
	want := []string{"Upper TestUpper -strings", "double TestDouble -strconv", "Box.Add TestBox", "Max TestMax"}
	if !slices.Equal(tasks, want) {
		t.Errorf("tasks = %q, want %q", tasks, want)
	}
	wantLeft := []string{"Box.Name ambiguous-method", "Other.Name ambiguous-method", "Made generated-file", "Native cgo-package", "Extern no-body"}
	if !slices.Equal(left, wantLeft) {
		t.Errorf("left out = %q, want %q", left, wantLeft)
	}
	again, err := ListMaskTasks(context.Background(), os.DirFS("testdata/tasks"), TaskLimits{})
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(again)
	if err != nil || string(a) != string(b) {
		t.Errorf("a rerun differs: %v", err)
	}
}

// A gap is named: an unread or unparsed file takes its package with it.
func TestListMaskTasksGaps(t *testing.T) {
	fsys := fstest.MapFS{
		"go.mod":      {Data: []byte("module m\n")},
		"a.go":        {Data: []byte("package m\n\nimport \"x/odd-name.v9/thing_impl\"\n\nfunc F() { other.Do() }\n\nfunc G() {}\n")},
		"a_test.go":   {Data: []byte("package m\nimport \"testing\"\nfunc TestF(t *testing.T) { F(); G() }\n")},
		"b/b.go":      {Data: []byte("package b\nfunc F() {}\n")},
		"b/bad.go":    {Data: []byte("package b\nfunc {")},
		"b/b_test.go": {Data: []byte("package b\nimport \"testing\"\nfunc TestF(t *testing.T) { F() }\n")},
	}
	got, err := ListMaskTasks(context.Background(), fsys, TaskLimits{})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, l := range got.LeftOut {
		rows = append(rows, l.Path+" "+l.Name+" "+l.Reason)
	}
	for _, s := range got.Skipped {
		rows = append(rows, s.Path+" "+s.Reason)
	}
	want := []string{"a.go F import-name-unknown", "b/b.go F package-not-read", "b/bad.go unparsed"}
	if !slices.Equal(rows, want) || len(got.Tasks) != 1 || got.Tasks[0].Name != "G" {
		t.Errorf("rows = %q, tasks = %+v", rows, got.Tasks)
	}

	// Without a module path an external test's use cannot be placed, whether
	// no go.mod is in the tree or the nearest one is not read.
	ext := fstest.MapFS{
		"a.go":        {Data: []byte("package m\nfunc F() {}\nfunc G() {}\nfunc H() {}\n")},
		"a_test.go":   {Data: []byte("package m\nimport \"testing\"\nfunc TestIn(t *testing.T) { F(); H() }\n")},
		"ext_test.go": {Data: []byte("package m_test\nimport (\n\"testing\"\n\"m\"\n)\nfunc TestOut(t *testing.T) { m.F(); m.G() }\n")},
	}
	nested := fstest.MapFS{"go.mod": {Data: []byte("module up\n")}, "d/go.mod": {Data: []byte("module m\n\x00\xff")}}
	for name, file := range ext {
		nested["d/"+name] = file
	}
	for _, tree := range []fstest.MapFS{ext, nested} {
		got, err := ListMaskTasks(context.Background(), tree, TaskLimits{})
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		for _, l := range got.LeftOut {
			rows = append(rows, l.Name+" "+l.Reason)
		}
		want := []string{"F import-path-unknown", "G import-path-unknown"}
		if !slices.Equal(rows, want) || len(got.Tasks) != 1 || got.Tasks[0].Name != "H" {
			t.Errorf("rows = %q, tasks = %+v", rows, got.Tasks)
		}
	}
}

// The listed body and imports, applied by a caller, leave a package that
// builds, a named test that fails, and passing tests once restored.
func TestMaskedBodiesFailTheirNamedTests(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/tasks")); err != nil {
		t.Fatal(err)
	}
	got, err := ListMaskTasks(context.Background(), os.DirFS(root), TaskLimits{})
	if err != nil || len(got.Tasks) == 0 {
		t.Fatalf("no tasks: %v", err)
	}
	run := func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off")
		return cmd.Run()
	}
	for _, task := range got.Tasks {
		file := filepath.Join(root, filepath.FromSlash(task.Path))
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		pkg := "./" + path.Dir(task.Path)
		test := []string{"test", "-count=1", "-run", "^(" + strings.Join(task.Tests, "|") + ")$", pkg}
		// Separate runs, so a test that fails by chance on the unchanged module is caught.
		for range 10 {
			if err := run(test...); err != nil {
				t.Fatalf("%s: tests fail before the change: %v", task.Name, err)
			}
		}
		if err := os.WriteFile(file, masked(src, task), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := run("test", "-count=1", "-run", "^$", pkg); err != nil {
			t.Errorf("%s: masked package does not build: %v", task.Name, err)
		}
		if run(test...) == nil {
			t.Errorf("%s: no named test fails", task.Name)
		}
		if err := os.WriteFile(file, src, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := run(test...); err != nil {
			t.Errorf("%s: tests fail after restore: %v", task.Name, err)
		}
	}
}

// masked replaces the body with a panic and drops the listed imports.
func masked(src []byte, task MaskTask) []byte {
	out := slices.Concat(src[:task.Body.Start], []byte(`{ panic("masked") }`), src[task.Body.End:])
	for _, imp := range slices.Backward(task.Imports) {
		out = slices.Delete(out, imp.Start, imp.End)
	}
	return out
}

// A tested function of a build-constrained file is left out with its reason, also where every file of the folder is
// constrained. A dot import hides which names a body takes from it.
func TestListMaskTasksNeverDropsATestedFunctionSilently(t *testing.T) {
	fsys := fstest.MapFS{
		"go.mod":            {Data: []byte("module m\n")},
		"a.go":              {Data: []byte("//go:build unix\n\npackage a\n\nfunc F() {}\n")},
		"a_test.go":         {Data: []byte("package a\nimport \"testing\"\nfunc TestF(t *testing.T) { F() }\n")},
		"c/c_linux.go":      {Data: []byte("package c\n\nfunc H() {}\n")},
		"c/c_linux_test.go": {Data: []byte("package c\nimport \"testing\"\nfunc TestH(t *testing.T) { H() }\n")},
		"c/gen.go":          {Data: []byte("//go:build ignore\n\npackage main\n\nfunc main() {}\n")},
		"b/b.go":            {Data: []byte("package b\n\nimport . \"strings\"\n\nfunc G() string { return ToUpper(\"a\") }\n")},
		"b/b_test.go":       {Data: []byte("package b\nimport \"testing\"\nfunc TestG(t *testing.T) { G() }\n")},
	}
	got, err := ListMaskTasks(context.Background(), fsys, TaskLimits{})
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, l := range got.LeftOut {
		left = append(left, l.Path+" "+l.Name+" "+l.Reason)
	}
	want := []string{"a.go F build-constrained", "b/b.go G import-name-unknown", "c/c_linux.go H build-constrained"}
	if len(got.Tasks) != 0 || !slices.Equal(left, want) {
		t.Errorf("tasks %+v, left out %q, want %q", got.Tasks, left, want)
	}
}
