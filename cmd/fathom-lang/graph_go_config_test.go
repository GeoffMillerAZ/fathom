package main

import (
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClosureConfiguredGoScope(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":               "module example.com/p\n\ngo 1.27\n",
		"p.go":                 "package p\nimport \"example.com/p/dep\"\nvar _ = dep.A\n",
		"dep/base.go":          "package dep\nconst A = 1\n",
		"dep/a_gen.go":         "//go:build windows\n\npackage main\n",
		"dep/z_linux_amd64.go": "//go:build linux\n// +build linux\n\npackage dep\n",
		"dep/z_cgo.go":         "//go:build cgo\n\npackage dep\n",
		"dep/dep_test.go":      "package dep\n",
	})
	args := []string{"closure", "-root", root, "-kinds", "deps", "-deps-kinds", "import,embed"}
	variant := append(slices.Clone(args), "-go-config", "linux/amd64/cgo0")

	t.Run("configured complete", func(t *testing.T) {
		pinProvenanceForGolden(t)
		wire, stderr, code := runGraph(t, append(slices.Clone(variant), "p.go")...)
		if code != 0 || stderr != "" {
			t.Fatalf("closure exited %d: %s", code, stderr)
		}
		var report closureReport
		if err := json.Unmarshal([]byte(wire), &report); err != nil {
			t.Fatal(err)
		}
		schema, stderr, code := runGraph(t, "schema", "closure")
		if code != 0 || stderr != "" {
			t.Fatalf("closure schema exited %d: %s", code, stderr)
		}
		validate := schemaChecker(t, "closure", []byte(schema))
		if err := validate([]byte(wire)); err != nil {
			t.Fatalf("configured output fails its schema: %v", err)
		}
		invalid := strings.Replace(wire, `"linux/amd64/cgo0"`, `"linux/386/cgo0"`, 1)
		if err := validate([]byte(invalid)); err == nil {
			t.Fatal("closure schema accepted an unlisted Go configuration")
		}
		checkGolden(t, "graph-closure-go-config.json", []byte(wire))
		if report.GoConfig != "linux/amd64/cgo0" || !report.Complete {
			t.Fatalf("configured closure not complete: %s", wire)
		}
		var members []string
		for _, arc := range report.Arcs {
			if arc.Detail == "package-member" {
				members = append(members, arc.To)
			}
		}
		slices.Sort(members)
		if !slices.Equal(members, []string{"f:dep/base.go", "f:dep/z_linux_amd64.go"}) {
			t.Fatalf("package members %v", members)
		}
		dot, stderr, code := runGraph(t, append(slices.Clone(variant), "-format", "dot", "p.go")...)
		if code != 0 || stderr != "" || !strings.Contains(dot, "// go_config=linux/amd64/cgo0\n") {
			t.Fatalf("configured DOT exited %d: %s\n%s", code, stderr, dot)
		}
		checkGolden(t, "graph-closure-go-config.dot", []byte(dot))
	})

	t.Run("out and test seeds", func(t *testing.T) {
		for _, seed := range []string{"dep/a_gen.go", "dep/dep_test.go"} {
			wire, stderr, code := runGraph(t, append(slices.Clone(variant), seed)...)
			if code != 0 || stderr != "" {
				t.Fatalf("%s closure exited %d: %s", seed, code, stderr)
			}
			var report closureReport
			if err := json.Unmarshal([]byte(wire), &report); err != nil {
				t.Fatal(err)
			}
			if report.Complete || !slices.ContainsFunc(report.Stoppers, func(s compose.StopperOut) bool {
				return s.ID == "f:"+seed && slices.ContainsFunc(s.Stops, func(stop compose.StopOut) bool {
					return stop.Code == "unsupported-construct" && stop.Line == 0
				})
			}) {
				t.Fatalf("%s missing its configured seed stopper: %s", seed, wire)
			}
		}
	})

	t.Run("default", func(t *testing.T) {
		wire, stderr, code := runGraph(t, append(slices.Clone(args), "p.go")...)
		if code != 0 || stderr != "" {
			t.Fatalf("default closure exited %d: %s", code, stderr)
		}
		var report closureReport
		if err := json.Unmarshal([]byte(wire), &report); err != nil {
			t.Fatal(err)
		}
		if report.Complete || strings.Contains(wire, "\"go_config\"") {
			t.Fatalf("default closure changed scope: %s", wire)
		}
	})

	t.Run("explicit configuration ignores the environment", func(t *testing.T) {
		command := append(slices.Clone(variant), "p.go")
		before, stderr, code := runGraph(t, command...)
		if code != 0 || stderr != "" {
			t.Fatalf("configured closure exited %d: %s", code, stderr)
		}
		t.Setenv("GOOS", "windows")
		t.Setenv("GOARCH", "arm64")
		t.Setenv("CGO_ENABLED", "1")
		after, stderr, code := runGraph(t, command...)
		if code != 0 || stderr != "" || before != after {
			t.Fatalf("environment changed configured closure, exit %d: %s\n%s\n%s", code, stderr, before, after)
		}
	})

	t.Run("refused walk scope", func(t *testing.T) {
		for _, flags := range [][]string{
			{"-kinds", "deps", "-deps-kinds", "import", "-reverse"},
			{"-kinds", "deps"},
			{"-kinds", "deps", "-deps-kinds", "embed"},
			{"-kinds", "deps,links", "-deps-kinds", "import"},
		} {
			command := []string{"closure", "-root", root, "-go-config", "linux/amd64/cgo0"}
			command = append(command, flags...)
			_, stderr, code := runGraph(t, append(command, "p.go")...)
			if code != 2 || !strings.Contains(stderr, "requires forward closure") {
				t.Errorf("configured scope %v: exit %d: %s", flags, code, stderr)
			}
		}
	})

	t.Run("invalid configuration", func(t *testing.T) {
		for _, value := range []string{"linux/386/cgo0", ""} {
			_, stderr, code := runGraph(t, append(slices.Clone(args), "-go-config", value, "p.go")...)
			if code != 2 || !strings.Contains(stderr, "darwin/amd64/cgo0") || !strings.Contains(stderr, "windows/amd64/cgo1") {
				t.Errorf("invalid configuration %q exited %d: %s", value, code, stderr)
			}
		}
	})
}

func TestConfiguredGoClosureDirectories(t *testing.T) {
	const dep = "package dep\n"
	const p = "package p\nimport _ \"example.com/p/dep\"\n"
	const mod = "module example.com/p\n\ngo 1.27\n"
	const cgo = "package dep\nimport \"C\"\n"
	for _, example := range []struct {
		name, file, source, config string
		members                    []string
		complete, alias            bool
		symlink                    bool
	}{
		{"ignore source sorts before the binder", "gen.go", "//go:build ignore\n\npackage main\n", "linux/amd64/cgo0", []string{"base.go"}, true, false, false},
		{"ignore source sorts after the binder", "zgen.go", "//go:build ignore\n\npackage main\n", "linux/amd64/cgo0", []string{"base.go"}, true, false, false},
		{"in files disagree on package", "other.go", "package other\n", "linux/amd64/cgo0", nil, false, true, false},
		{"no in file", "other_windows.go", dep, "linux/amd64/cgo0", nil, false, true, false},
		{"dotted tag", "extra.go", "//go:build go1.21\n\n" + dep, "linux/amd64/cgo0", nil, false, false, false},
		{"cgo off", "native.go", cgo, "linux/amd64/cgo0", []string{"base.go"}, false, false, false},
		{"cgo on", "native.go", cgo, "linux/amd64/cgo1", []string{"base.go", "native.go"}, false, false, false},
		{"cgo off with another clause", "native.go", "package other\nimport \"C\"\n", "linux/amd64/cgo0", nil, false, false, false},
		{"cgo off with a directive", "native.go", "package dep\n/*\n#cgo CFLAGS: -O2\n*/\nimport \"C\"\n", "linux/amd64/cgo0", nil, false, false, false},
		{"cgo with invalid imports", "native.go", "package dep\nimport (\"C\"\n", "linux/amd64/cgo0", nil, false, false, false},
		{"symlink in", "link.go", "", "linux/amd64/cgo0", nil, false, false, true},
		{"symlink out", "link_windows.go", "", "linux/amd64/cgo0", []string{"base.go"}, false, false, true},
	} {
		t.Run(example.name, func(t *testing.T) {
			tree := map[string]string{"go.mod": mod, "p.go": p}
			if !example.symlink {
				tree["dep/"+example.file] = example.source
			} else {
				tree["source.txt"] = dep
			}
			if example.name != "no in file" {
				tree["dep/base.go"] = dep
			}
			root := writeTree(t, tree)
			if example.symlink {
				if err := os.Symlink("../source.txt", filepath.Join(root, "dep", example.file)); err != nil {
					t.Fatal(err)
				}
			}
			wire, stderr, code := runGraph(t, "closure", "-root", root, "-kinds", "deps",
				"-deps-kinds", "import", "-go-config", example.config, "p.go")
			if code != 0 && !(example.symlink && code == 1) {
				t.Fatalf("closure exited %d: %s", code, stderr)
			}
			var report closureReport
			if err := json.Unmarshal([]byte(wire), &report); err != nil {
				t.Fatal(err)
			}
			var members []string
			for _, arc := range report.Arcs {
				if arc.Detail == "package-member" {
					members = append(members, strings.TrimPrefix(arc.To, "f:dep/"))
				}
			}
			slices.Sort(members)
			hadAlias := slices.ContainsFunc(report.Stoppers, func(s compose.StopperOut) bool {
				return s.ID == "f:p.go" && slices.ContainsFunc(s.Stops, func(s compose.StopOut) bool {
					return s.Code == "unresolved-alias"
				})
			})
			if report.Complete != example.complete || !slices.Equal(members, example.members) || hadAlias != example.alias {
				t.Fatalf("complete %t, members %v, unresolved alias %t:\n%s", report.Complete, members, hadAlias, wire)
			}
			directoryStopped := slices.ContainsFunc(report.Stoppers, func(s compose.StopperOut) bool {
				return s.ID == "d:dep/" && slices.ContainsFunc(s.Stops, func(s compose.StopOut) bool {
					return s.Code == "directory-dependency"
				})
			})
			if directoryStopped != (!example.alias && len(example.members) == 0) {
				t.Fatalf("directory stopper %t with members %v and alias %t:\n%s", directoryStopped, members, hadAlias, wire)
			}
		})
	}
}

func TestConfiguredGoClosureFileSeeds(t *testing.T) {
	source := map[string]string{
		"x_windows.go":           "package p\n",
		"x_windows_test.go":      "package p\n",
		"x_test.go":              "package p\n",
		"off_header.go":          "//go:build windows\n\npackage p\n",
		"cgo.go":                 "package p\nimport \"C\"\n",
		"undecided.go":           "//go:build go1.21\n\npackage p\n",
		"outside_header.go":      "package p\n//go:build linux\n",
		"legacy_after_block.go":  "/* c */\n\n// +build linux\n\npackage p\n",
		"legacy_before_blank.go": "// +build linux\n\npackage p\n",
	}
	tree := map[string]string{"go.mod": "module example.com/p\n\ngo 1.27\n"}
	for file, body := range source {
		tree[strings.TrimSuffix(file, ".go")+"/"+file] = body
	}
	root := writeTree(t, tree)
	for _, example := range []struct {
		file, config string
		complete     bool
		lines        []int
	}{
		{"x_windows.go", "linux/amd64/cgo0", false, []int{0}},
		{"x_windows.go", "windows/amd64/cgo0", true, nil},
		{"x_windows_test.go", "linux/amd64/cgo0", false, []int{0}},
		{"x_test.go", "linux/amd64/cgo0", false, []int{0}},
		{"off_header.go", "linux/amd64/cgo0", false, []int{0, 1}},
		{"cgo.go", "linux/amd64/cgo0", false, []int{0, 2}},
		{"undecided.go", "linux/amd64/cgo0", false, []int{0, 1}},
		{"outside_header.go", "linux/amd64/cgo0", false, []int{2}},
		{"legacy_after_block.go", "linux/amd64/cgo0", false, []int{3}},
		{"legacy_before_blank.go", "linux/amd64/cgo0", true, nil},
	} {
		t.Run(example.file+"/"+example.config, func(t *testing.T) {
			wire, stderr, code := runGraph(t, "closure", "-root", root, "-kinds", "deps",
				"-deps-kinds", "import,embed", "-go-config", example.config, strings.TrimSuffix(example.file, ".go")+"/"+example.file)
			if code != 0 || stderr != "" {
				t.Fatalf("closure exited %d: %s", code, stderr)
			}
			var report closureReport
			if err := json.Unmarshal([]byte(wire), &report); err != nil {
				t.Fatal(err)
			}
			var lines []int
			for _, stopper := range report.Stoppers {
				for _, stop := range stopper.Stops {
					if stop.Code == "unsupported-construct" {
						lines = append(lines, stop.Line)
					}
				}
			}
			slices.Sort(lines)
			for _, line := range example.lines {
				if !slices.Contains(lines, line) {
					t.Errorf("missing stopper at line %d from %v:\n%s", line, lines, wire)
				}
			}
			if report.Complete != example.complete || slices.Contains(lines, 0) != slices.Contains(example.lines, 0) {
				t.Errorf("complete %t, stopper lines %v:\n%s", report.Complete, lines, wire)
			}
		})
	}
}
