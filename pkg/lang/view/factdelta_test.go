package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func factFiles(t *testing.T, r *lang.Reader, path, src string) []view.FileResult {
	t.Helper()
	if src == "" {
		return nil
	}
	result, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return []view.FileResult{{Path: path, Result: result}}
}

// factRows renders a delta as one line per row.
func factRows(d view.FactDelta) string {
	var b strings.Builder
	for _, c := range d.Changes {
		fmt.Fprintf(&b, "%s %s %s %d %d\n", c.Change, c.Entity, c.Key, c.OldLine, c.NewLine)
	}
	for _, u := range d.Unknown {
		fmt.Fprintf(&b, "unknown %s %s %s\n", u.Entity, u.Template, u.Reason)
	}
	return b.String()
}

func TestDiffFacts(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const wf = ".github/workflows/a.yml"
	job := func(perms string, uses ...string) string {
		s := "on: push\njobs:\n  b:\n    permissions:\n" + perms + "    runs-on: x\n    steps:\n"
		for _, u := range uses {
			s += "      - uses: " + u + "\n"
		}
		return s
	}
	read := "      contents: read\n"
	action := func(name, use string) string {
		return "name: " + name + "\ndescription: d\nruns:\n  using: composite\n  steps:\n    - uses: " + use + "\n"
	}
	compose := func(env string) string {
		return "services:\n  w:\n    image: nginx:1\n    environment:\n" + env
	}
	pod := func(env string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nspec:\n  containers:\n    - name: c\n      env:\n" + env
	}
	envFrom := func(name string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nspec:\n  containers:\n    - name: c\n      envFrom: [{secretRef: {name: " + name + "}}]\n"
	}
	stepped := func(field, value string) string {
		return "on: push\njobs:\n  b:\n    runs-on: x\n    steps:\n      - run: x\n        " + field + ": " + value + "\n"
	}
	jobEnv := func(value string) string {
		return "on: push\njobs:\n  b:\n    runs-on: x\n    env: " + value + "\n"
	}
	images := func(one, two string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nspec:\n  containers:\n    - name: c\n      image: " + one + "\n    - name: d\n      image: " + two + "\n"
	}
	for _, tc := range []struct{ name, path, old, new, want string }{
		{"equal facts", wf, job(read, "a/b@v1"), "# c\n" + job(read, "a/b@v1"), ""},
		{"head insert", wf, job(read, "a/b@v1", "c/d@v1"), job(read, "e/f@v1", "a/b@v1", "c/d@v1"),
			"added a.b gha.uses.reference 0 8\nunknown a.b gha.uses.pin_class tag-or-branch\n"},
		{"one for one", wf, job(read, "a/b@v1"), job("      contents: write\n", "a/b@v2"),
			"changed a.b gha.job.permissions.contents.grant 5 5\nchanged a.b gha.uses.reference 8 8\nunknown a.b gha.uses.pin_class tag-or-branch\n"},
		{"expression", wf, job(read, "a/b@v1"), job(read, "${{ x }}"),
			"unknown a.b gha.uses.pin_class expression\nunknown a.b gha.uses.pin_class tag-or-branch\nunknown a.b gha.uses.reference expression\n"},
		{"container expression", wf, "on: push\njobs:\n  b:\n    runs-on: x\n    container: ${{ a }}\n", "on: push\njobs:\n  b:\n    runs-on: x\n    container: ${{ c }}\n",
			"unknown a.b image.* image-expression\n"},
		{"container reference", wf, "on: push\njobs:\n  b:\n    runs-on: x\n    container: A::1\n", "on: push\njobs:\n  b:\n    runs-on: x\n    container: B::2\n",
			"unknown a.b image.* invalid-image-reference\n"},
		{"workflow renamed", wf, "name: One\non:\n  workflow_call:\njobs: {}\n", "name: Two\non:\n  workflow_call:\njobs: {}\n", ""},
		{"action renamed", "x/action.yml", action("One", "a/b@v1"), action("Two", "a/b@v1"), ""},
		{"action reference", "x/action.yml", action("One", "a/b@v1"), action("Two", "a/b@v2"),
			"changed  gha.uses.reference 6 6\nunknown  gha.uses.pin_class tag-or-branch\n"},
		{"base image", "Dockerfile", "FROM a:1\n", "FROM z:9\nFROM a:1\n",
			"added  docker.stage.index 0 2\nadded  image.pin_class 0 1\nadded  image.repository 0 1\nadded  image.tag 0 1\nadded  image.value_class 0 1\n"},
		{"read stage beside an unread one", "Dockerfile", "FROM $B\nFROM a:1\n", "FROM $B\nFROM a:2\n",
			"changed  image.tag 2 2\nunknown  image.* build-arg-value\n"},
		{"stages swapped", "Dockerfile", "FROM a:1\nRUN m\nFROM z:2\nCOPY --from=0 /a /a\n", "FROM z:2\nRUN m\nFROM a:1\nCOPY --from=0 /a /a\n",
			"unknown  image.* order-changed\n"},
		{"first of two equal stages changed", "Dockerfile", "FROM a:1\nFROM z:2\nFROM a:1\n", "FROM a:3\nFROM z:2\nFROM a:1\n",
			"changed  image.tag 3 1\n"},
		{"container images swapped", "p.yaml", images("a:1", "z:2"), images("z:2", "a:1"), "unknown p.Pod/p image.* order-changed\n"},
		{"stages swapped beside an added one", "Dockerfile", "FROM a:1\nFROM z:2\n", "FROM z:2\nFROM a:1\nFROM c:3\n",
			"added  docker.stage.index 0 3\nadded  image.pin_class 0 3\nadded  image.repository 0 3\nadded  image.tag 0 3\nadded  image.value_class 0 3\nunknown  image.* order-changed\n"},
		{"tag bump", "Dockerfile", "FROM a:1\n", "FROM a:2\n", "changed  image.tag 1 1\n"},
		{"build argument", "Dockerfile", "FROM a:1\n", "ARG B\nFROM $B\n", "added  docker.arg.B.value_class 0 1\nunknown  image.* build-arg-value\n"},
		{"compose env added", "compose.yaml", compose("      A: x\n"), compose("      A: x\n      B: x\n"),
			"added compose.w compose.env[].B.value_class 0 6\n"},
		{"kubernetes env added", "p.yaml", pod("      - name: A\n        value: x\n"), pod("      - name: A\n        value: x\n      - name: B\n        value: x\n"),
			"added p.Pod/p k8s.env.containers.c[].B.value_class 0 10\n"},
		{"step with added", wf, stepped("with", "{A: x}"), stepped("with", "{A: x, B: x}"),
			"added a.b gha.step[].with.B.value_class 0 7\n"},
		{"step env expression", wf, stepped("env", "{A: x}"), stepped("env", "${{ fromJSON(vars.E) }}"),
			"unknown a.b gha.step[].env.* env-expression\n"},
		{"job env expression", wf, jobEnv("{A: x}"), jobEnv("${{ fromJSON(vars.E) }}"),
			"unknown a.b gha.job.env.* env-expression\n"},
		{"workflow env expression", wf, "on: push\nenv: {A: x}\njobs: {}\n", "on: push\nenv: ${{ fromJSON(vars.E) }}\njobs: {}\n",
			"unknown  gha.workflow.env.* env-expression\n"},
		{"envFrom name withheld", "p.yaml", envFrom("Bad_A"), envFrom("Bad_B"),
			"changed p.Pod/p k8s.reference.incumbent[][].target.name 7 7\nunknown p.Pod/p k8s.envfrom.containers.c[].* name-withheld\n"},
		{"computed secret", wf, jobEnv("{A: '${{ secrets.S }}'}"), jobEnv("{A: '${{ secrets[matrix.s] }}'}"),
			"changed a.b gha.job.env.A.value_class 5 5\nunknown a.b gha.job.env.A.* computed-secret-name\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := view.DiffFacts(factFiles(t, reader, tc.path, tc.old), factFiles(t, reader, tc.path, tc.new))
			if rows := factRows(got); rows != tc.want {
				t.Errorf("rows:\n%swant:\n%s", rows, tc.want)
			}
			out, err := json.Marshal(got)
			if err != nil || strings.Contains(string(out), "a/b") || strings.Contains(string(out), "read\"") {
				t.Errorf("value in output: %s %v", out, err)
			}
		})
	}
}

func TestDiffFactsGaps(t *testing.T) {
	fact := func(value string) lang.Fact {
		return lang.Fact{Entity: "e", Key: "gha.uses.reference", Value: value, Line: 1}
	}
	side := func(edit func(*lang.Result), values ...string) []view.FileResult {
		result := lang.Result{Dialect: "github-actions"}
		for _, v := range values {
			result.Facts = append(result.Facts, fact(v))
		}
		if edit != nil {
			edit(&result)
		}
		return []view.FileResult{{Path: "p", Result: result}}
	}
	for _, tc := range []struct {
		name     string
		old, new []view.FileResult
		want     string
	}{
		{"redacted", side(nil, "***"), side(nil, "***"), "unknown e gha.uses.reference value-withheld\n"},
		{"incomplete", side(nil, "a"), side(func(r *lang.Result) { r.Incomplete = true }), "unknown   incomplete\n"},
		{"syntax", side(func(r *lang.Result) { r.SyntaxErrorCount, r.SyntaxErrors = 1, []lang.SyntaxError{{Line: 1}} }), side(nil, "a"), "unknown   syntax-error\n"},
		{"withheld grammar", side(func(r *lang.Result) { r.SyntaxErrorCount = 1 }, "a"), side(nil, "a"), ""},
		{"skipped", side(nil, "a"), []view.FileResult{{Path: "p", Result: lang.Result{Skipped: lang.SkipOversize}}}, "unknown   oversize\n"},
		{"unread", side(nil, "a"), []view.FileResult{{Path: "p", Err: "unreadable"}}, "unknown   unreadable\n"},
		{"unclassified", side(nil, "a"), []view.FileResult{{Path: "p", Result: lang.Result{Skipped: lang.SkipUnclassified}}}, "unknown   unclassified\n"},
		{"removed", side(nil, "a"), nil, "removed e gha.uses.reference 1 0\n"},
		{"reordered", side(nil, "a", "b"), side(nil, "b", "a"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rows := factRows(view.DiffFacts(tc.old, tc.new)); rows != tc.want {
				t.Errorf("rows:\n%swant:\n%s", rows, tc.want)
			}
		})
	}
}
