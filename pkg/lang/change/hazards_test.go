package change_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func hazardRead(t *testing.T, reader *lang.Reader, path string, src []byte) *view.ReviewRead {
	t.Helper()
	result, err := reader.Extract(context.Background(), lang.File{Path: path, Src: src})
	if err != nil {
		t.Fatal(err)
	}
	return &view.ReviewRead{Result: result, Source: src}
}

func hazardReader(t *testing.T) *lang.Reader {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	return reader
}

// hazardLines is one line per row of the section.
func hazardLines(h change.Hazards) string {
	var out strings.Builder
	for _, f := range h.Findings {
		fmt.Fprintf(&out, "%s %s %d %d\n", f.Class, f.Job, f.OldLine, f.NewLine)
	}
	for _, u := range h.Unknown {
		fmt.Fprintf(&out, "unknown %s %s %d %d %s\n", u.Class, u.Job, u.OldLine, u.NewLine, u.Reason)
	}
	for _, j := range h.NewJobs {
		fmt.Fprintf(&out, "new %s %d\n", j.Job, j.Line)
	}
	return out.String()
}

func TestReadHazards(t *testing.T) {
	const (
		ci   = ".github/workflows/ci.yml"
		sha  = "1111111111111111111111111111111111111111"
		sha2 = "2222222222222222222222222222222222222222"
		dig  = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	)
	// wf writes "on: push", the workflow block at line 2 and jobs from line 3.
	wf := func(block string, jobs ...string) string {
		return "on: push\n" + block + "\njobs:\n" + strings.Join(jobs, "")
	}
	job := func(id, body string) string { return "  " + id + ":\n    runs-on: x\n" + body }
	perm := func(value string) string { return "    permissions: " + value + "\n" }
	use := func(refs ...string) string {
		out := "    steps:\n"
		for _, ref := range refs {
			out += "      - uses: " + ref + "\n"
		}
		return out
	}
	for _, c := range []struct{ name, path, old, new, want string }{
		{"a job block widens", ci, wf("", job("a", perm("{contents: read}"))), wf("", job("a", perm("{contents: write}"))),
			"permission-widened a 6 6\n"},
		{"the workflow block widens a job without one", ci,
			wf("permissions: {contents: read}", job("a", ""), job("b", perm("{}"))),
			wf("permissions: {contents: read, issues: write}", job("a", ""), job("b", perm("{}"))),
			"permission-widened a 2 2\n"},
		{"a job block replaces the workflow block", ci,
			wf("permissions: write-all", job("a", "")), wf("permissions: write-all", job("a", perm("{contents: read}"))), ""},
		{"an unlisted scope is none", ci,
			wf("", job("a", perm("{contents: write}"))), wf("", job("a", perm("{issues: read}"))), "permission-widened a 6 6\n"},
		{"read-all over a map", ci,
			wf("", job("a", perm("{contents: read}"))), wf("", job("a", perm("read-all"))), "permission-widened a 6 6\n"},
		{"write-all to read-all", ci, wf("", job("a", perm("write-all"))), wf("", job("a", perm("read-all"))), ""},
		{"empty map to read-all", ci, wf("", job("a", perm("{}"))), wf("", job("a", perm("read-all"))), "permission-widened a 6 6\n"},
		{"no block", ci, wf("", job("a", "")), wf("", job("a", perm("write-all"))),
			"unknown permission-widened a 4 6 repository-default\n"},
		{"an expression grant", ci, wf("", job("a", perm("{}"))), wf("", job("a", perm("{contents: '${{ x }}'}"))),
			"unknown permission-widened a 6 6 unsupported-permission-grant\n"},
		{"a renamed job is new", ci, wf("", job("a", perm("{}"))), wf("", job("b", perm("write-all"))), "new b 4\n"},
		{"a commit pin to a tag", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha, "o/s@"+sha))),
			wf("permissions: {}", job("a", use("o/r@v4", "o/s@"+sha2))), "pin-weakened a 7 7\n"},
		{"refs that leave no commit", ci,
			wf("permissions: {}", job("a", use("o/r@v3", "o/s@v1"))),
			wf("permissions: {}", job("a", use("o/r@v4", "o/s@main"))), ""},
		{"a commit pin in a renamed job", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha))),
			wf("permissions: {}", job("b", use("o/r@main"))), "pin-weakened b 7 7\nnew b 4\n"},
		{"an expression use", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha))),
			wf("permissions: {}", job("a", use("o/r@${{ x }}"))), "unknown pin-weakened a 0 7 expression\n"},
		{"unlike pins of unequal count", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha, "o/r@v1"))),
			wf("permissions: {}", job("a", use("o/r@v2"))), "unknown pin-weakened a 7 7 ambiguous-pair\n"},
		{"unlike pins that may have swapped places", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha, "o/r@v3"))),
			wf("permissions: {}", job("a", use("o/r@v4", "o/r@"+sha2))), "unknown pin-weakened a 7 7 ambiguous-pair\n"},
		{"two commit pins, one now a tag", ci,
			wf("permissions: {}", job("a", use("o/r@"+sha, "o/r@"+sha2))),
			wf("permissions: {}", job("a", use("o/r@v4", "o/r@3333333333333333333333333333333333333333"))),
			"pin-weakened a 7 7\n"},
		{"a base image digest dropped", "Dockerfile", "FROM golang:1@" + dig + "\nFROM alpine:3\n",
			"FROM golang:1\nFROM alpine\n", "pin-weakened  1 1\npin-weakened  2 2\n"},
		{"a base image build argument", "Dockerfile", "FROM golang@" + dig + "\n", "ARG B\nFROM ${B}\n",
			"unknown pin-weakened  0 2 build-arg-value\n"},
		{"a file that is not read", ci, wf("", job("a", "")), "jobs: [\n",
			"unknown permission-widened  0 0 incomplete\nunknown pin-weakened  0 0 incomplete\n"},
		{"a suffixed Dockerfile is not read", "Dockerfile.ci", "FROM a\n", "FROM b\n",
			"unknown pin-weakened  0 0 unclassified\n"},
		{"another file", "a.go", "package a\n", "package b\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			reader := hazardReader(t)
			got := change.ReadHazards(view.ReviewInput{Delta: view.DeltaResult{Complete: true},
				Files: []view.ReviewFile{{Path: c.path,
					Old: hazardRead(t, reader, c.path, []byte(c.old)), New: hazardRead(t, reader, c.path, []byte(c.new))}}})
			if lines := hazardLines(got); lines != c.want {
				t.Errorf("got:\n%swant:\n%s", lines, c.want)
			}
		})
	}
	incomplete := change.ReadHazards(view.ReviewInput{})
	want := "unknown permission-widened  0 0 tree-incomplete\nunknown pin-weakened  0 0 tree-incomplete\nunknown replacement-forecast  0 0 tree-incomplete\nunknown suppression-added  0 0 tree-incomplete\n"
	if lines := hazardLines(incomplete); lines != want {
		t.Errorf("an incomplete tree delta: got:\n%swant:\n%s", lines, want)
	}
}

// A file bisect reads as a Dockerfile by its name is never silently without pins in review.
func TestReadHazardsSaysADashedDockerfileWasNotRead(t *testing.T) {
	reader := hazardReader(t)
	const name = "Dockerfile-alpine"
	before := hazardRead(t, reader, name, []byte("FROM alpine@sha256:"+strings.Repeat("0", 64)+"\n"))
	after := hazardRead(t, reader, name, []byte("FROM alpine:latest\n"))
	got := hazardLines(change.ReadHazards(view.ReviewInput{
		Delta: view.DeltaResult{Complete: true, Entries: []view.DeltaEntry{{Path: name, Status: view.DeltaChanged}}},
		Files: []view.ReviewFile{{Path: name, Old: before, New: after}},
	}))
	if !strings.Contains(got, "pin-weakened") {
		t.Errorf("hazards:\n%q", got)
	}
}
