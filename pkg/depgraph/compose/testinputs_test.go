package compose

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// observation writes a test-inputs directory: each package folder's log lines
// and exit code.
func observation(t *testing.T, exits map[string]int, logs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	packages := map[string]any{}
	for pkg, log := range logs {
		packages[pkg] = map[string]int{"exit": exits[pkg]}
		at := filepath.Join(dir, "pkg", filepath.FromSlash(pkg))
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(at, "_package.log"), []byte("# test log\n"+log), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	meta, err := json.Marshal(map[string]any{"commit": "0123456789abcdef", "packages": packages})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func inputsAnswer(t *testing.T, root string, in TestInputs, changed ...string) AffectedGo {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	out, err := AffectedGoWithTestInputs(context.Background(), repo, "", changed, nil, in, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func stopCodes(a AffectedGo) []string {
	var out []string
	for _, s := range a.Stoppers {
		for _, stop := range s.Stops {
			out = append(out, s.ID+" "+stop.Code)
		}
	}
	return out
}

func TestAffectedTestInputs(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":           "module example.test/m\n",
		"a/a.go":           "package a\n",
		"a/a_test.go":      "package a\n",
		"b/b.go":           "package b\n",
		"data/one.txt":     "",
		"data/list/x.txt":  "",
		"data/new/y.txt":   "",
		"data/deep/in/z":   "",
		"data/declared.md": "",
		"data/other.md":    "",
		"data/c.c":         "",
	})
	reads := func(log string) TestInputs {
		return TestInputs{ObservedDir: observation(t, nil, map[string]string{"a": log})}
	}
	declared := func(entry string) TestInputs {
		return TestInputs{Declared: []byte(`{"schema_version":1,"env_ignored":["HOME"],"packages":{"a":` + entry + `}}`)}
	}
	for _, c := range []struct {
		name, changed, source string
		in                    TestInputs
	}{
		{"open", "data/one.txt", "observed", reads("open ../data/one.txt\n")},
		{"listing", "data/list/x.txt", "observed", reads("open ../data/list\n")},
		{"new folder", "data/new/y.txt", "observed", reads("open ../data\n")},
		{"deleted", "data/gone/q.txt", "observed", reads("open ../data\n")},
		{"missing path", "data/gone.txt", "observed", reads("stat ../data/gone.txt\n")},
		{"declared file", "data/declared.md", "declared", declared(`{"reads":["data/declared.md"]}`)},
		{"declared listing", "data/list/x.txt", "declared", declared(`{"reads":["data/list"]}`)},
		{"declared new folder", "data/new/y.txt", "declared", declared(`{"reads":["data"]}`)},
		{"declared deleted", "data/gone/q.txt", "declared", declared(`{"reads":["data"]}`)},
		{"declared folder", "data/deep/in/z", "declared", declared(`{"reads":["data/deep/"]}`)},
	} {
		got := inputsAnswer(t, root, c.in, c.changed)
		if !slices.ContainsFunc(got.TestInputs.Arcs, func(a TestInputArc) bool {
			return a.Package == "a" && a.Changed == c.changed && a.Source == c.source
		}) || !slices.Contains(filePaths(got.Core), "a/a_test.go") || slices.Contains(filePaths(got.Core), "a/a.go") {
			t.Errorf("%s: core %v arcs %+v", c.name, filePaths(got.Core), got.TestInputs.Arcs)
		}
		if codes := stopCodes(got); len(codes) != 0 {
			t.Errorf("%s: stops %v", c.name, codes)
		}
		// Without the record the package is a stopper.
		without := TestInputs{Declared: []byte(`{"schema_version":1,"packages":{}}`)}
		bare := inputsAnswer(t, root, without, c.changed)
		if !slices.Contains(stopCodes(bare), "f:a no-test-record") || !slices.Contains(filePaths(bare.Widened), "a/a_test.go") {
			t.Errorf("%s: without the record: %v", c.name, stopCodes(bare))
		}
	}

	miss := inputsAnswer(t, root, reads("open ../data/one.txt\ngetenv HOME\ngetenv MODE\n"), "data/other.md")
	if len(miss.TestInputs.Arcs) != 0 || slices.Contains(filePaths(miss.Core), "a/a_test.go") {
		t.Errorf("unread path: %v", filePaths(miss.Core))
	}
	if len(miss.TestInputs.Env) != 1 || !slices.Equal(miss.TestInputs.Env[0].Names, []string{"HOME", "MODE"}) || miss.TestInputs.ObservedCommit != "0123456789abcdef" || len(miss.TestInputs.NotSeen) == 0 {
		t.Errorf("observed env: %+v", miss.TestInputs)
	}
	env := inputsAnswer(t, root, declared(`{"env":["HOME","MODE"]}`), "data/other.md")
	if len(env.TestInputs.Env) != 1 || !slices.Equal(env.TestInputs.Env[0].Names, []string{"MODE"}) || !slices.Equal(env.TestInputs.EnvIgnored, []string{"HOME"}) {
		t.Errorf("declared env: %+v", env.TestInputs)
	}

	partial := TestInputs{ObservedDir: observation(t, map[string]int{"a": 2}, map[string]string{"a": ""})}
	if got := inputsAnswer(t, root, partial, "data/other.md"); !slices.Contains(stopCodes(got), "f:a partial-test-record") {
		t.Errorf("partial: %v", stopCodes(got))
	}
	for _, p := range []string{"go.mod", "go.sum", "go.work", "data/c.c", "a/x_amd64.s"} {
		got := inputsAnswer(t, root, reads(""), p)
		if !slices.Contains(filePaths(got.Widened), "b/b.go") || !slices.Contains(stopCodes(got), "f:"+p+" build-file") {
			t.Errorf("%s: widened %v stops %v", p, filePaths(got.Widened), stopCodes(got))
		}
	}
}

func TestAffectedTestInputsProgramStart(t *testing.T) {
	for name, source := range map[string]string{
		"exec":    "package s\nimport _ \"os/exec\"\n",
		"os":      "package s\nimport o \"os\"\nvar _ = o.StartProcess\n",
		"syscall": "package s\nimport \"syscall\"\nvar _ = syscall.ForkExec\n",
		"build":   "package s\nimport _ \"go/build\"\n",
		"cgi":     "package s\nimport _ \"net/http/cgi\"\n",
	} {
		root := writeTree(t, map[string]string{
			"go.mod":      "module example.test/m\n",
			"s/s.go":      source,
			"a/a_test.go": "package a\nimport _ \"example.test/m/s\"\n",
			"n.txt":       "",
		})
		observed := observation(t, nil, map[string]string{"a": ""})
		if got := inputsAnswer(t, root, TestInputs{ObservedDir: observed}, "n.txt"); !slices.Contains(stopCodes(got), "f:a undeclared-program-start") {
			t.Errorf("%s: %v", name, stopCodes(got))
		}
		in := TestInputs{ObservedDir: observed, Declared: []byte(`{"schema_version":1,"packages":{"a":{"programs":{}}}}`)}
		if got := inputsAnswer(t, root, in, "n.txt"); len(stopCodes(got)) != 0 {
			t.Errorf("%s declared: %v", name, stopCodes(got))
		}
	}
}

// The listed standard packages are the public ones that reach os/exec.
func TestAffectedTestInputsStandardStarters(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{$p := .ImportPath}}{{range .Deps}}{{if eq . "os/exec"}}{{$p}}{{end}}{{end}}`, "std").Output()
	if err != nil {
		t.Fatal(err)
	}
	got := []string{"os/exec"}
	for _, p := range strings.Fields(string(out)) {
		if !slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return s == "internal" || s == "vendor" || s == "cmd" }) {
			got = append(got, p)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, standardStarters) {
		t.Errorf("standardStarters is %v, the toolchain says %v", standardStarters, got)
	}
}

func TestAffectedTestInputsRefusals(t *testing.T) {
	root := writeTree(t, map[string]string{"go.mod": "module example.test/m\n", "a/a_test.go": "package a\n"})
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	for _, declared := range []string{
		``, `{}`, `{"schema_version":2,"packages":{}}`, `{"schema_version":1,"packages":{},"x":1}`,
		`{"schema_version":1,"packages":{"a":{"x":1}}}`, `{"schema_version":1,"packages":{"nope":{}}}`,
		`{"schema_version":1,"packages":{"a":{"reads":["../x"]}}}`, `{"schema_version":1,"packages":{"a":{"env":["A=b"]}}}`,
		`{"schema_version":1,"packages":{}} {}`,
	} {
		_, err := AffectedGoWithTestInputs(context.Background(), repo, "", []string{"go.mod"}, nil, TestInputs{Declared: []byte(declared)}, defaultLimits())
		var input InputError
		if !errors.As(err, &input) || strings.Contains(err.Error(), path.Clean(root)) {
			t.Errorf("%s: %v", declared, err)
		}
	}
	for _, in := range []TestInputs{{ObservedDir: t.TempDir()}} {
		_, err := AffectedGoWithTestInputs(context.Background(), repo, "", []string{"go.mod"}, nil, in, defaultLimits())
		var input InputError
		if !errors.As(err, &input) || strings.Contains(err.Error(), in.ObservedDir) {
			t.Errorf("unreadable observation: %v", err)
		}
	}
}
