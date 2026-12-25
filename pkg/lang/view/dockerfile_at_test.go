package view_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// A line below a FROM is in its stage, and a comment between stages is in none.
func TestDockerfileStageAtWindowOutline(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	src := "FROM alpine AS build\nRUN one \\\n  two\n\n# between\nFROM alpine AS ship\nCOPY . .\n"
	got, err := r.Extract(t.Context(), lang.File{Path: "Dockerfile", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	ix := view.NewIndex(got)
	if s, status := ix.Enclosing(3); status != view.StatusFound || s.Name != "build" {
		t.Errorf("at line 3: %+v %s", s, status)
	}
	if _, status := ix.Enclosing(5); status != view.StatusNone {
		t.Errorf("at line 5: %s", status)
	}
	if p := view.Window(ix, 7, 10); p.Snapped == nil || p.Snapped.Name != "ship" || p.Start != 6 || p.End != 7 {
		t.Errorf("window: %+v", p)
	}
	nodes := view.Outline("Dockerfile", got, view.OutlineOptions{}).Nodes
	if len(nodes) != 2 || nodes[0].EndLine != 3 || nodes[1].EndLine != 7 {
		t.Errorf("outline: %+v", nodes)
	}
}
