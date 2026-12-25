package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDepsJSONGolden(t *testing.T) {
	root := filepath.Join("testdata", "deps")
	for _, c := range []struct {
		golden string
		args   []string
	}{
		{"deps.json", []string{"-dialect", "go", "lib/lib.go", "main.go"}},
		{"deps-declared.json", []string{"-dialect", "go", "-export", "main.go"}},
	} {
		var out, errw bytes.Buffer
		args := append([]string{"deps", "-root", root}, c.args...)
		if code := run(context.Background(), args, strings.NewReader(""), &out, &errw); code != 0 || errw.Len() != 0 {
			t.Fatalf("exit %d: %s", code, &errw)
		}
		checkGolden(t, c.golden, out.Bytes())
		if c.golden == "deps-declared.json" {
			// Independent mirror of the consumer's data-only decoder.
			type unit struct{ Ecosystem, Name string }
			type pair struct{ From, To unit }
			var edges []pair
			if err := json.Unmarshal(out.Bytes(), &edges); err != nil {
				t.Fatal(err)
			}
			want := pair{From: unit{"repo", "main.go"}, To: unit{"repo", "lib"}}
			if len(edges) != 2 || edges[1] != want {
				t.Fatalf("declared pair: %+v", edges)
			}
		}
	}
}

func TestDepsUsageRefusal(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside-sentinel.go")
	if err := os.WriteFile(outside, []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args   []string
		code   int
		stdout string
	}{
		{[]string{"-h"}, 0, "fathom-lang deps"},
		{nil, 2, ""},
		{[]string{"-invalid=" + outside}, 2, ""},
		{[]string{"-dialect", outside, "local.go"}, 2, ""},
		{[]string{outside}, 2, ""},
		{[]string{"../outside-sentinel.go"}, 2, ""},
		{[]string{"linked.go"}, 1, `"files"`},
		{[]string{"linked-dir/outside-sentinel.go"}, 1, `"files"`},
		{[]string{"-export", "linked.go"}, 1, ""},
		{[]string{"absent.go"}, 1, `"files"`},
	} {
		var out, errw bytes.Buffer
		args := append([]string{"deps", "-root", root}, c.args...)
		if code := run(context.Background(), args, strings.NewReader(""), &out, &errw); code != c.code ||
			(c.stdout == "" && out.Len() != 0) || !strings.Contains(out.String(), c.stdout) ||
			strings.Contains(out.String()+errw.String(), outside) {
			t.Fatalf("deps exit %d, want %d; stdout=%q stderr=%q", code, c.code, &out, &errw)
		}
	}
}

func TestDepsNarrowOutput(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/demo\n")
	write(t, root, "main.go", "package app\nimport _ \"example.org/lib\"\n")
	write(t, root, "other.txt", "private-source-sentinel")
	t.Setenv("COLUMNS", "36")
	t.Setenv("NO_COLOR", "1")
	runDeps := func(args ...string) []byte {
		t.Helper()
		var out, errw bytes.Buffer
		all := append([]string{"deps", "-root", root}, args...)
		if code := run(context.Background(), all, strings.NewReader(""), &out, &errw); code != 0 || errw.Len() != 0 {
			t.Fatalf("exit %d: %s", code, &errw)
		}
		if strings.Contains(out.String(), "\x1b") || strings.Contains(out.String(), "private-source-sentinel") ||
			!json.Valid(out.Bytes()) {
			t.Fatalf("output is not a clean JSON stream: %q", &out)
		}
		return out.Bytes()
	}
	full := runDeps("other.txt", "main.go")
	if !bytes.Contains(full, []byte(`"unsupported-construct"`)) ||
		!bytes.Contains(full, []byte(`"external-unpinned"`)) ||
		bytes.Count(full, []byte(`"complete": true`)) != 1 { // other.txt alone
		t.Fatalf("uncertainty missing from %s", full)
	}

	type unit struct{ Ecosystem, Name string }
	var pairs []struct{ From, To unit }
	if err := json.Unmarshal(runDeps("-export", "main.go"), &pairs); err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 || pairs[0].From != (unit{"repo", "main.go"}) || pairs[0].To != (unit{"go", "example.org/lib"}) {
		t.Fatalf("external unit mapping: %+v", pairs)
	}
	if got := string(runDeps("-export", "other.txt")); got != "[]\n" {
		t.Fatalf("empty export: %q", got)
	}
}

func TestDepsExportMarksImpliedPairs(t *testing.T) {
	export := func(root string, paths ...string) string {
		t.Helper()
		var out, errw bytes.Buffer
		args := append([]string{"deps", "-root", root, "-export"}, paths...)
		if code := run(context.Background(), args, strings.NewReader(""), &out, &errw); code != 0 || errw.Len() != 0 {
			t.Fatalf("exit %d: %s", code, &errw)
		}
		return out.String()
	}
	type marked struct {
		From, To struct{ Ecosystem, Name string }
		Implied  bool
	}
	decode := func(doc string) map[string]bool {
		t.Helper()
		var pairs []marked
		if err := json.Unmarshal([]byte(doc), &pairs); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, p := range pairs {
			out[p.From.Name+" -> "+p.To.Name] = p.Implied
		}
		return out
	}
	// Regular packages: the own initializers are kept and marked; a written
	// import of the same target carries no mark.
	pkg := t.TempDir()
	write(t, pkg, "app/__init__.py", "")
	write(t, pkg, "app/domain/__init__.py", "")
	write(t, pkg, "app/domain/a.py", "x = 1\n")
	write(t, pkg, "app/domain/b.py", "import app\n")
	got := export(pkg, "app/domain/a.py", "app/domain/b.py")
	want := map[string]bool{
		"app/domain/a.py -> app/__init__.py":        true,
		"app/domain/a.py -> app/domain/__init__.py": true,
		"app/domain/b.py -> app/__init__.py":        false,
		"app/domain/b.py -> app/domain/__init__.py": true,
	}
	if have := decode(got); !maps.Equal(have, want) {
		t.Errorf("pairs %v, want %v", have, want)
	}
	if strings.Count(got, `"implied": true`) != 3 || strings.Contains(got, `"implied": false`) {
		t.Errorf("marks: %s", got)
	}
	if again := export(pkg, "app/domain/b.py", "app/domain/a.py"); again != got {
		t.Errorf("export depends on input order:\n%s\n%s", got, again)
	}
	// A Python tree without packages and a non-Python tree export no mark.
	flat := t.TempDir()
	write(t, flat, "m.py", "import os\n")
	write(t, flat, "n.py", "import m\n")
	if got := export(flat, "m.py", "n.py"); strings.Contains(got, "implied") {
		t.Errorf("flat Python export marked: %s", got)
	}
	goTree := t.TempDir()
	write(t, goTree, "go.mod", "module example.com/demo\n")
	write(t, goTree, "main.go", "package app\nimport _ \"example.org/lib\"\n")
	if got := export(goTree, "main.go"); strings.Contains(got, "implied") {
		t.Errorf("Go export marked: %s", got)
	}
}

func TestDepsBuildContext(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"build/Dockerfile": "FROM scratch\nCOPY a.txt /d\n",
		"svc/a.txt":        "",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"-root", root, "-build-context", "svc", "build/Dockerfile"}
	var out bytes.Buffer
	if err := cmdDeps(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if err := validator(t, "deps")(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"context":"svc"`, `"ignore_file":""`, `"to":"svc/a.txt"`, `"code":"unmeasured-reader"`} {
		if !strings.Contains(strings.ReplaceAll(strings.ReplaceAll(out.String(), " ", ""), "\n", ""), want) {
			t.Errorf("output lacks %s: %s", want, out.String())
		}
	}
	for _, bad := range [][]string{
		{"-build-context", "svc", "-rows", "build/Dockerfile"},
		{"-build-context", "svc", "build/Dockerfile", "svc/a.txt"},
		{"-build-context", "..", "build/Dockerfile"},
	} {
		var usage usageError
		if err := cmdDeps(context.Background(), append([]string{"-root", root}, bad...), io.Discard); !errors.As(err, &usage) {
			t.Errorf("%v: err %v", bad, err)
		}
	}
}
