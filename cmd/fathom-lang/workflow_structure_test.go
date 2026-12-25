package main

import (
	"context"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestWorkflowStructureErrorKeepsFacts(t *testing.T) {
	const wf = ".github/workflows/a.yml"
	workflow := func(permission, pin string) string {
		return "on: push\nextra: 1\npermissions:\n  contents: " + permission +
			"\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: owner/repo@" + pin + "\n"
	}
	oldSrc, newSrc := workflow("read", "v1"), workflow("write", "v2")

	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) []view.FileResult {
		r, err := reader.Extract(context.Background(), lang.File{Path: wf, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		if r.SyntaxErrorCount != 0 || r.Structure == nil || r.Structure.Count != 1 {
			t.Fatalf("syntax %d, structure %+v", r.SyntaxErrorCount, r.Structure)
		}
		if o := observeSyntax(r, checkCapabilities(reader)[r.Dialect]); o.Clean || o.Incomplete || o.Structure == nil {
			t.Fatalf("check %+v", o)
		}
		return []view.FileResult{{Path: wf, Result: r}}
	}
	delta := view.DiffFacts(read(oldSrc), read(newSrc))
	var keys []string
	for _, c := range delta.Changes {
		keys = append(keys, c.Key)
	}
	if !slices.Equal(keys, []string{"gha.workflow.permissions.contents.grant", "gha.uses.reference"}) {
		t.Fatalf("keys %v, unknown %+v", keys, delta.Unknown)
	}

	// Review keeps the widened permission and the added pinned action.
	added := newSrc + "      - uses: owner/other@0123456789012345678901234567890123456789\n"
	report, raw, _ := runReview(t, map[string]string{wf: oldSrc}, map[string]string{wf: added})
	if len(report.Inputs) != 1 || len(report.Syntax) != 0 || len(report.Hazards.Findings) != 1 {
		t.Fatalf("review %s", raw)
	}
}
