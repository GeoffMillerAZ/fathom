package compose

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unitKeys(t *testing.T, root string, opts UnitKeyOptions) UnitKeys {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	out, err := ComputeUnitKeys(context.Background(), repo, opts, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func unitOf(t *testing.T, out UnitKeys, dir string) UnitKey {
	t.Helper()
	for _, u := range out.Units {
		if u.Path == dir {
			return u
		}
	}
	t.Fatalf("no unit %s in %+v", dir, out.Units)
	return UnitKey{}
}

func TestAffectedKeys(t *testing.T) {
	files := map[string]string{
		"go.mod":          "module example.test/m\n\nreplace example.test/r => ./r\n",
		"r/go.mod":        "module example.test/r\n",
		"r/go.sum":        "one\n",
		"used/go.mod":     "module example.test/used\n",
		"used/go.sum":     "one\n",
		"go.sum":          "one\n",
		"go.work":         "go 1.25\n\nuse (\n\t.\n\t./used\n)\n",
		"go.work.sum":     "one\n",
		"a/a.go":          "package a\n\nimport (\n\t_ \"embed\"\n\t\"example.test/m/b\"\n)\n\n//go:embed t.txt\nvar T string\n\nvar _ = b.B\n",
		"a/a_test.go":     "package a\n",
		"a/t.txt":         "one",
		"a/x.s":           "// one\n",
		"b/b.go":          "package b\n\nimport \"example.test/m/c\"\n\nvar B = c.C\n",
		"b/b_test.go":     "package b\n",
		"c/c.go":          "package c\n\nvar C = 1\n",
		"data/read.txt":   "one",
		"data/decl/x.txt": "one",
		"data/list/x.txt": "one",
		"other/o.go":      "package other\n",
		"notes.txt":       "one",
	}
	log := "open ../data/read.txt\nopen ../data/list\nstat ../data/gone\ngetenv MODE\n"
	declared := func(pin string) []byte {
		data, err := json.Marshal(map[string]any{"schema_version": 1, "packages": map[string]any{
			"a": map[string]any{"reads": []string{"data/decl/"}, "programs": map[string]string{"tool": pin}, "env": []string{"MODE"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	observed := observation(t, map[string]int{}, map[string]string{"a": log, "b": ""})
	mode := "one"
	base := func() UnitKeyOptions {
		return UnitKeyOptions{
			Inputs: TestInputs{ObservedDir: observed, Declared: declared("1")}, Toolchain: "go1", Reader: "r1",
			LookupEnv: func(string) (string, bool) { return mode, true },
		}
	}
	root := writeTree(t, files)
	whole := unitOf(t, unitKeys(t, root, base()), "a")
	if whole.Partial || len(whole.Unknown) != 0 || len(whole.Key) != 64 {
		t.Fatalf("whole: %+v", whole)
	}
	if again := unitOf(t, unitKeys(t, root, base()), "a"); again.Key != whole.Key {
		t.Error("a rerun differs")
	}

	write := func(name, body string) {
		t.Helper()
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	key := func() string { return unitOf(t, unitKeys(t, root, base()), "a").Key }
	for name, body := range map[string]string{
		"go.mod": files["go.mod"] + "\n", "go.sum": "two\n", "go.work": files["go.work"] + "\n",
		// No import names these modules, and their requirements still count.
		"used/go.mod": files["used/go.mod"] + "\n", "used/go.sum": "two\n", "r/go.mod": files["r/go.mod"] + "\n", "r/go.sum": "two\n", "go.work.sum": "two\n",
		"a/a.go": files["a/a.go"] + "\n", "a/a_test.go": "package a\n\n", "a/t.txt": "two", "a/x.s": "// two\n",
		"b/b.go": files["b/b.go"] + "\n", "c/c.go": "package c\n\nvar C = 2\n",
		"data/read.txt": "two", "data/decl/x.txt": "two", "data/list/added": "", "data/gone": "",
	} {
		write(name, body)
		if key() == whole.Key {
			t.Errorf("%s changed and the key did not", name)
		}
		if old, ok := files[name]; ok {
			write(name, old)
		} else if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
		if key() != whole.Key {
			t.Fatalf("%s restored and the key differs", name)
		}
	}
	// A listed folder counts by its names, and these files by nothing.
	for _, name := range []string{"notes.txt", "other/o.go", "data/list/x.txt", "b/b_test.go"} {
		write(name, files[name]+"\n")
		if key() != whole.Key {
			t.Errorf("unrelated %s changed the key", name)
		}
	}

	for part, change := range map[string]func(*UnitKeyOptions){
		"toolchain": func(o *UnitKeyOptions) { o.Toolchain = "go2" },
		"reader":    func(o *UnitKeyOptions) { o.Reader = "r2" },
		"program":   func(o *UnitKeyOptions) { o.Inputs.Declared = declared("2") },
		"platform":  func(o *UnitKeyOptions) { o.GoConfig = "linux/amd64/cgo0" },
		"env":       func(o *UnitKeyOptions) { o.LookupEnv = func(string) (string, bool) { return "two", true } },
		"unset":     func(o *UnitKeyOptions) { o.LookupEnv = func(string) (string, bool) { return "", false } },
	} {
		opts := base()
		change(&opts)
		if unitOf(t, unitKeys(t, root, opts), "a").Key == whole.Key {
			t.Errorf("%s changed and the key did not", part)
		}
	}

	for want, change := range map[string]func(*UnitKeyOptions){
		"toolchain": func(o *UnitKeyOptions) { o.Toolchain = "" },
		"reader":    func(o *UnitKeyOptions) { o.Reader = "" },
		"observed":  func(o *UnitKeyOptions) { o.Inputs.ObservedDir = "" },
		"program":   func(o *UnitKeyOptions) { o.Inputs.Declared = declared("") },
		"env":       func(o *UnitKeyOptions) { o.Inputs.Declared = nil },
	} {
		opts := base()
		change(&opts)
		got := unitOf(t, unitKeys(t, root, opts), "a")
		if !got.Partial || got.Key == whole.Key || !hasPart(got, want) {
			t.Errorf("%s: %+v", want, got)
		}
		encoded, _ := json.Marshal(got)
		if strings.Contains(string(encoded), `"one"`) {
			t.Errorf("an env value is printed: %s", encoded)
		}
	}

	// The same log in a partial record: only the unknown part differs, so the
	// domain alone keeps the keys apart.
	cut := base()
	cut.Inputs.ObservedDir = observation(t, map[string]int{"a": 2}, map[string]string{"a": log, "b": ""})
	if got := unitOf(t, unitKeys(t, root, cut), "a"); !got.Partial || got.Key == whole.Key || !hasPart(got, "observed-partial") {
		t.Errorf("observed-partial: %+v", got)
	}

	for want, extra := range map[string][2]string{
		"stop":    {"c/bad.go", "not go"},
		"replace": {"go.mod", "module example.test/m\n\nreplace example.test/x => ../outside\n"},
		"cgo":     {"c/cgo.go", "package c\n\nimport \"C\"\n"},
	} {
		write(extra[0], extra[1])
		got := unitOf(t, unitKeys(t, root, base()), "a")
		if !got.Partial || got.Key == whole.Key || !hasPart(got, want) {
			t.Errorf("%s: %+v", want, got)
		}
		if old, ok := files[extra[0]]; ok {
			write(extra[0], old)
		} else if err := os.Remove(filepath.Join(root, filepath.FromSlash(extra[0]))); err != nil {
			t.Fatal(err)
		}
	}
}

func hasPart(u UnitKey, part string) bool {
	for _, p := range u.Unknown {
		if p.Part == part {
			return true
		}
	}
	return false
}
