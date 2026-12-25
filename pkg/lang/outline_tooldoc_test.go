package lang_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// LP2-162: outline lists every task and every package.json script, bin and export of the recorded fixtures, on the
// lines libyaml gives.
func TestOutlineSpanListsToolDocumentEntries(t *testing.T) {
	const dir = "../../internal/extractor/testdata/lp2-162"
	record, err := os.ReadFile(filepath.Join(dir, "libyaml.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	sections := map[string]string{"tasks": "TaskfileTask", "scripts": "PackageJSONScript", "bin": "PackageJSONBin", "exports": "PackageJSONExport"}
	r := newReader(t)
	listed := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var rec struct {
			Path     string
			Sections map[string][][2]int
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		want := map[string][][2]int{}
		for section, kind := range sections {
			want[kind] = append(want[kind], rec.Sections[section]...)
		}
		src, err := os.ReadFile(filepath.Join(dir, rec.Path))
		if err != nil {
			t.Fatal(err)
		}
		result, err := r.Extract(context.Background(), lang.File{Path: rec.Path, Src: src})
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][][2]int{}
		queue := view.Outline(rec.Path, result, view.OutlineOptions{}).Nodes
		for len(queue) > 0 {
			n := queue[0]
			queue = append(queue[1:], n.Children...)
			if _, ok := want[string(n.Kind)]; ok {
				got[string(n.Kind)] = append(got[string(n.Kind)], [2]int{n.Line, n.EndLine})
			}
		}
		for kind, ranges := range want {
			byStart := func(a, b [2]int) int { return slices.Compare(a[:], b[:]) }
			slices.SortFunc(ranges, byStart)
			slices.SortFunc(got[kind], byStart)
			if !slices.Equal(got[kind], ranges) {
				t.Errorf("%s: %s lines %v, libyaml has %v", rec.Path, kind, got[kind], ranges)
			}
			listed[kind] += len(got[kind])
		}
	}
	for _, kind := range sections {
		if listed[kind] == 0 {
			t.Errorf("no %s listed", kind)
		}
	}
}
