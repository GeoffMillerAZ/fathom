package compose

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRollupPythonProjects(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"pyproject.toml":            "[project]\nname='Main_Pkg'\nversion='1'\n",
		"lib.py":                    "VALUE = 1\n",
		"entry.py":                  "import lib\n",
		"examples/a/pyproject.toml": "[project]\nname='First..Example'\nversion='2'\n",
		"examples/a/app.py":         "import lib\n",
		"examples/a/test_app.py":    "import lib\nimport missing_dependency\n",
	})
	r := runRollupTest(t, root, "-dependents", "python-project:main-pkg")
	main := rollupUnitByID(t, r, "python-project:main-pkg")
	sub := rollupUnitByID(t, r, "python-project:first-example")
	if main.Dir != "." || main.Kind != "python-project" || !slices.Equal(main.Members, []string{"entry.py", "lib.py"}) {
		t.Errorf("root %+v", main)
	}
	if sub.Dir != "examples/a" || sub.Key != "first-example" || !slices.Equal(sub.Members, []string{"examples/a/app.py", "examples/a/test_app.py"}) || sub.Complete || !rollupHasCause(sub, "member-incomplete") {
		t.Errorf("nested %+v", sub)
	}
	if !slices.Equal(r.Edges, []RollupEdge{{From: sub.ID, To: main.ID, Kind: "import", FileEdges: 2, Files: 2}}) ||
		!slices.Equal(r.WithinUnit, []RollupCount{{Unit: main.ID, Kind: "import", FileEdges: 1, Files: 1}}) {
		t.Errorf("edges %v internal %v", r.Edges, r.WithinUnit)
	}
	if r.Dependents.Complete || !slices.Equal(r.Dependents.Units, []string{sub.ID}) {
		t.Errorf("reverse %+v", r.Dependents)
	}
}

func TestRollupPythonBoundary(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"src/pyproject.toml":         "[project]\nname='owner'\n",
		"src/main.py":                "pass\n",
		"src/bad/pyproject.toml":     "[project",
		"src/bad/a.py":               "",
		"src/named/pyproject.toml":   "[PROJECT]\nname='case'\n",
		"src/named/b.py":             "",
		"src/linked/c.py":            "",
		"src/first/pyproject.toml":   "[project]\nname='Dup_Name'\n",
		"src/first/d.py":             "",
		"src/second/pyproject.toml":  "[project]\nname='dup.name'\n",
		"src/second/e.py":            "",
		"src/invalid/pyproject.toml": "[project]\nname='../outside'\n",
		"src/invalid/f.py":           "",
		"src/venv/pyvenv.cfg":        "",
		"src/venv/g.py":              "",
		"setup.py":                   "raise Exception('never run')\n",
	})
	if err := os.Symlink("../pyproject.toml", filepath.Join(root, "src/linked/pyproject.toml")); err != nil {
		t.Fatal(err)
	}
	r := runRollupTest(t, root, "-max-files", "1")
	main := rollupUnitByID(t, r, "python-project:owner")
	if !slices.Equal(main.Members, []string{"src/main.py"}) || main.Complete || !rollupHasCause(main, "not-read") {
		t.Errorf("owner %+v", main)
	}
	for name, reason := range map[string]string{
		"setup.py": "no-python-project", "src/venv/g.py": "python-environment",
		"src/bad/a.py": "invalid-pyproject", "src/named/b.py": "no-project-name", "src/linked/c.py": "unreadable-pyproject",
		"src/first/d.py": "duplicate-project-name", "src/second/e.py": "duplicate-project-name", "src/invalid/f.py": "invalid-project-name",
	} {
		u := rollupUnitByID(t, r, "file:"+name)
		if u.Complete || u.Reason != reason || !slices.Equal(u.Members, []string{name}) {
			t.Errorf("%s %+v", name, u)
		}
	}
}

func TestRollupPythonKeepsGoEdges(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":         "module example.org/app\n",
		"a.go":           "package app\nimport _ \"embed\"\n//go:embed lib.py\nvar lib string\n",
		"pyproject.toml": "[project]\nname='app'\n",
		"lib.py":         "import unavailable\n",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go")
	target := rollupUnitByID(t, doc, "file:lib.py")
	if len(target.Members) != 0 || target.Reason != "not-go-source" || !slices.Contains(doc.Edges, RollupEdge{From: "go-package:example.org/app", To: target.ID, Kind: "embed", FileEdges: 1, Files: 1}) {
		t.Errorf("embed target %+v, edges %v", target, doc.Edges)
	}
	if u := rollupUnitByID(t, doc, "python-project:app"); !slices.Equal(u.Members, []string{"lib.py"}) || u.Complete {
		t.Error(u)
	}
	if d := RollupDependents(doc, "go-package:example.org/app"); !d.Complete {
		t.Errorf("Python uncertainty leaked into Go %+v", d)
	}
}

func TestRollupPythonSkippedSourceStopsReverseAnswer(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"p/pyproject.toml": "[project]\nname='app'\n",
		"p/main.py":        "pass\n",
	})
	if err := os.Symlink("p/main.py", filepath.Join(root, "outside.py")); err != nil {
		t.Fatal(err)
	}
	r := runRollupTest(t, root, "-dependents", "python-project:app")
	if !rollupUnitByID(t, r, "python-project:app").Complete {
		t.Fatal("unrelated skip changed project membership")
	}
	if r.Dependents.Complete || !slices.Contains(r.Dependents.Incomplete, RollupCause{Code: "skipped-member", Path: "outside.py"}) {
		t.Errorf("reverse %+v", r.Dependents)
	}
}

func TestRollupPythonReadBudget(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"z.go":           "package root\n",
		"go.mod":         "module example.org/one\n",
		"pyproject.toml": "[project]\nname='app'\n",
		"first.py":       "pass\n",
		"second.py":      "pass\n",
		"package.json":   `{"workspaces":["a"]}`,
		"a/package.json": `{"name":"a"}`,
		"a/app.js":       "",
	})
	r := runRollupTest(t, root, "-max-files", "2")
	u := rollupUnitByID(t, r, "python-project:app")
	if !slices.Equal(u.Members, []string{"first.py", "second.py"}) || u.Complete || !slices.Contains(u.Incomplete, RollupCause{Code: "not-read", Path: "second.py"}) {
		t.Errorf("python %+v", u)
	}
	if !slices.Equal(r.Skipped, []RollupSkip{{Path: "a/app.js", Reason: "file-limit"}, {Path: "second.py", Reason: "file-limit"}}) {
		t.Errorf("budget skips %v", r.Skipped)
	}
}
