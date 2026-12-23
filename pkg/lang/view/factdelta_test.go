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
		{"tag bump", "Dockerfile", "FROM a:1\n", "FROM a:2\n", "changed  image.tag 1 1\n"},
		{"build argument", "Dockerfile", "FROM a:1\n", "ARG B\nFROM $B\n", "added  docker.arg.B.value_class 0 1\nunknown  image.* build-arg-value\n"},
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
