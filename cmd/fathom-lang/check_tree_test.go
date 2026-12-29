package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// F160-R3(T): a file whose classification reads the tree reads unobserved.
func TestCheckNeedsTreeContext(t *testing.T) {
	root := t.TempDir()
	const (
		configMap = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sample}\n# {{ .Release.Name\n"
		compose   = "services:\n  web:\n    image: alpine:3\n# {{ .Release.Name\n"
		plain     = "mode: safe\n"
		manifest  = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sample}\n"
	)
	files := map[string]string{
		"chart/Chart.yaml":             "apiVersion: v2\nname: chart\nversion: 0.1.0\n",
		"chart/values.yaml":            plain,
		"chart/templates/cm.yaml":      configMap,
		"chart/templates/compose.yaml": compose,
		"chart/templates/values.yaml":  plain + "# {{ .Release.Name\n",
		"web/vars/main.yml":            "greeting: hello\n",
		"mod/templates/config.cue":     "package config\nname: \"x\"\n",
		"deploy/app.yaml":              manifest,
		"compose.yaml":                 "services:\n  web:\n    image: alpine:3\n",
		"main.go":                      "package p\n",
	}
	for name, src := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The markers are on disk, and check must not look: it is decided by the file alone.
	for _, marker := range []string{"web/tasks/main.yml", "mod/timoni.cue"} {
		full := filepath.Join(root, filepath.FromSlash(marker))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x: 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	unobserved := []string{"chart/templates/cm.yaml", "chart/templates/compose.yaml", "chart/templates/values.yaml",
		"web/vars/main.yml"}
	observed := []string{"chart/Chart.yaml", "chart/values.yaml", "deploy/app.yaml", "compose.yaml", "main.go",
		"mod/templates/config.cue"}
	read := func(args ...string) []checkFile {
		t.Helper()
		out, stderr, code := runCmd(t, append([]string{"check", "-strict"}, args...)...)
		var report struct{ Files []checkFile }
		if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || stderr != "" || len(report.Files) != len(args)-2 {
			t.Fatalf("check exited %d: %s %s (%v)", code, out, stderr, err)
		}
		return report.Files
	}
	for _, spelling := range []struct {
		name   string
		prefix string
		root   string
	}{{"relative", "", root}, {"absolute", root, t.TempDir()}} {
		t.Run(spelling.name, func(t *testing.T) {
			args := []string{"-root", spelling.root}
			for _, name := range append(append([]string{}, unobserved...), observed...) {
				args = append(args, filepath.Join(spelling.prefix, filepath.FromSlash(name)))
			}
			rows := read(args...)
			out, _, _ := runCmd(t, append([]string{"check"}, args...)...)
			if err := validator(t, "check")([]byte(out)); err != nil {
				t.Errorf("check output does not validate against its schema: %v", err)
			}
			for _, row := range rows[:len(unobserved)] {
				if row.Checked || row.CheckState != "unobserved" || row.Reason != "needs-tree-context" || row.Clean ||
					!row.Incomplete || !row.Advisory || row.SyntaxErrorCount != 0 || row.SyntaxErrors == nil || len(row.SyntaxErrors) != 0 {
					t.Errorf("tree-context file was not reported unobserved: %+v", row)
				}
			}
			for _, row := range rows[len(unobserved):] {
				if !row.Checked || row.Reason != "" || row.CheckState == "unobserved" || !row.Clean {
					t.Errorf("file decided by itself lost its observation: %+v", row)
				}
			}
		})
	}
}

// The dialects the door reads as tree-dependent are listed from the door's own
// reading of probe files, one per mechanism, and a test pins the list. A probe
// the door reads the same with or without the tree, and carries no
// siblings-empty note, is not in it.
const cloudFormation = "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  Bucket:\n    Type: AWS::S3::Bucket\n"

func TestTreeContextDialectsPinned(t *testing.T) {
	probes := []struct{ path, src string }{
		{"chart/templates/cm.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: x}\n"},
		{"chart/templates/compose.yaml", "services:\n  web:\n    image: alpine:3\n"},
		{"chart/templates/values.yaml", "mode: safe\n"},
		{"web/tasks/main.yml", "- name: say\n  debug: msg=hi\n"},
		{"web/vars/main.yml", "greeting: hello\n"},
		{"roles/web/vars/main.yml", "greeting: hello\n"},
		{"templates/t.yaml", cloudFormation},
		{"svc/config.cue", "package svc\nname: \"x\"\n"},
		{"mod/templates/config.cue", "package config\nname: \"x\"\n"},
		// Controls the file alone decides.
		{"main.go", "package p\n"},
		{"deploy/app.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: x}\n"},
		{"chart/Chart.yaml", "apiVersion: v2\nname: chart\nversion: 0.1.0\n"},
		{"chart/values.yaml", "mode: safe\n"},
		{"compose.yaml", "services:\n  web:\n    image: alpine:3\n"},
		{"main.tf", "variable \"x\" {}\n"},
		{"stacks/t.yaml", cloudFormation},
	}
	root := t.TempDir()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := map[string]bool{}
	var decided []string
	for _, p := range probes {
		full := filepath.Join(root, filepath.FromSlash(p.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(p.src), 0o600); err != nil {
			t.Fatal(err)
		}
		first, src, err := readOneSource(context.Background(), r, root, nil, p.path)
		if err != nil || first.Result == nil {
			t.Fatalf("%s: %v %+v", p.path, err, first)
		}
		tree, operational, err := treeDependent(context.Background(), r, root, p.path, src, *first.Result)
		if err != nil || operational {
			t.Fatalf("%s: %v (operational %v)", p.path, err, operational)
		}
		if tree {
			if d := first.Result.Dialect; d != "" { // an unclassified file names no dialect
				got[d] = true
			}
		} else {
			decided = append(decided, p.path)
		}
	}
	var list []string
	for d := range got {
		list = append(list, d)
	}
	slices.Sort(list)
	want := []string{"ansible", "cloudformation", "docker-compose", "helm", "kubernetes"}
	if !slices.Equal(list, want) {
		t.Errorf("tree-context dialects %v, pinned %v", list, want)
	}
	wantDecided := []string{"svc/config.cue", "mod/templates/config.cue", "main.go", "deploy/app.yaml", "chart/Chart.yaml", "chart/values.yaml", "compose.yaml", "main.tf", "stacks/t.yaml"}
	if !slices.Equal(decided, wantDecided) {
		t.Errorf("files decided alone %v, want %v", decided, wantDecided)
	}
}

// The directory names that make a YAML file tree dependent are pinned beside
// pkg/lang's siblingDirs (TestSiblingDirsPinned there pins the same list). A
// file under each reads unobserved whatever its content, and the same file
// under a name outside the list is decided alone, so removing a name from the
// door's list fails here and adding one fails there.
var treeDirectoryNames = []string{
	"defaults", "group_vars", "handlers", "host_vars", "inventory", "meta", "roles", "tasks", "templates", "vars",
}

func TestTreeContextDirectoryNamesPinned(t *testing.T) {
	root := t.TempDir()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	probe := func(name string) bool {
		rel := name + "/t.yaml"
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(cloudFormation), 0o600); err != nil {
			t.Fatal(err)
		}
		first, src, err := readOneSource(context.Background(), r, root, nil, rel)
		if err != nil || first.Result == nil {
			t.Fatalf("%s: %v %+v", rel, err, first)
		}
		tree, operational, err := treeDependent(context.Background(), r, root, rel, src, *first.Result)
		if err != nil || operational {
			t.Fatalf("%s: %v (operational %v)", rel, err, operational)
		}
		return tree
	}
	for _, name := range treeDirectoryNames {
		if !probe(name) {
			t.Errorf("a file under %s/ is decided alone, but the door reads %s as a tree directory", name, name)
		}
	}
	for _, name := range []string{"stacks", "deploy"} {
		if probe(name) {
			t.Errorf("a file under %s/ reads as tree dependent, but %s is not in the pinned list", name, name)
		}
	}
}

// F165 delta: a second reading that ends in a deadline is an operational outcome. The file keeps its first
// observation, read as incomplete, and is never reported as needing the tree.
func TestCheckSecondReadOperationalIsNotATreeVerdict(t *testing.T) {
	root := t.TempDir()
	write(t, root, "fault-second-dirty.go", "package p\nfunc bad( {\n")
	write(t, root, "fault-second-clean.go", "package p\n")
	write(t, root, "after.go", "package p\nfunc OK() {}\n")
	write(t, root, "dirty.go", "package p\nfunc bad( {\n")
	read := func(code int, args ...string) []checkFile {
		t.Helper()
		out, stderr, got := runCmd(t, append([]string{"check", "-root", root}, args...)...)
		var report struct{ Files []checkFile }
		if err := json.Unmarshal([]byte(out), &report); err != nil || got != code || stderr != "" || len(report.Files) != len(args)-boolArgs(args) {
			t.Fatalf("check exited %d, want %d: %s %s (%v)", got, code, out, stderr, err)
		}
		return report.Files
	}
	rows := read(1, "-strict", "fault-second-dirty.go", "fault-second-clean.go", "after.go")
	for _, row := range rows[:2] {
		if row.Reason == "needs-tree-context" || row.CheckState != "proven" || row.Clean || !row.Incomplete || !row.Checked {
			t.Errorf("a refused second reading changed the first observation into a tree verdict: %+v", row)
		}
	}
	if rows[0].SyntaxErrorCount == 0 || len(rows[0].SyntaxErrors) == 0 {
		t.Errorf("the proven dirty first observation lost its diagnostics: %+v", rows[0])
	}
	if !rows[2].Clean || !rows[2].Checked || rows[2].Reason != "" {
		t.Errorf("the file after the abandoned read was not read afresh: %+v", rows[2])
	}
	// -strict fails on the proven dirty first observation, with the dirty file alone and with nothing else.
	read(1, "-strict", "fault-second-dirty.go")
	// The same bytes with no refused reading read dirty, with a diagnostic, and fail -strict.
	if got := read(1, "-strict", "dirty.go")[0]; got.SyntaxErrorCount != rows[0].SyntaxErrorCount {
		t.Errorf("the control and the refused reading disagree on the first observation: %+v %+v", got, rows[0])
	}
	read(0, "-strict", "after.go")
}

// boolArgs counts the flags in a check argument list, which are not files.
func boolArgs(args []string) int {
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			n++
		}
	}
	return n
}

// F165 delta: the supervisor recycles the child when the second reading is abandoned, as it does for the first.
func TestCheckRecyclesTheChildWhenTheSecondReadIsAbandoned(t *testing.T) {
	root := t.TempDir()
	write(t, root, "fault-second.go", "package p\nfunc bad( {\n")
	write(t, root, "after.go", "package p\nfunc OK() {}\n")
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		t.Fatal(err)
	}
	sup := &supervisor[*checkChildResult]{root: root, deadline: lang.DefaultReadDeadline, memory: memory, task: checkTask("")}
	defer sup.stop()
	if f, err := sup.read(t.Context(), "after.go"); err != nil || f.Result == nil || f.Result.Abandoned || sup.pid() == 0 {
		t.Fatalf("an ordinary read abandoned or ended the child: %+v %v", f, err)
	}
	pid := sup.pid()
	f, err := sup.read(t.Context(), "fault-second.go")
	if err != nil || f.Result == nil || !f.Result.Abandoned {
		t.Fatalf("the abandoned second reading was not reported abandoned: %+v %v", f, err)
	}
	if sup.pid() != 0 {
		t.Fatal("the child that abandoned the second reading was not recycled")
	}
	if f, err := sup.read(t.Context(), "after.go"); err != nil || f.Result == nil || !f.Result.Observation.Clean || sup.pid() == 0 || sup.pid() == pid {
		t.Fatalf("the next read did not run in a fresh child: %+v %v", f, err)
	}
}
