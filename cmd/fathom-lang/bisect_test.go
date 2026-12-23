package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

var _ = registerVerbTest(verbTest{
	Name:   "bisect",
	Recipe: "bisect",
	Cases: map[string]recipeCase{"bisect": {0, "bisect", "jsonl", func(t *testing.T, out, _ string) {
		for _, want := range []string{
			`"path":".github/workflows/ci.yml","entity":"ci.web","name":"actions/checkout","occurrence":1,"last_known":"no","flips":[],"unknown":[]}`,
			`"row":"summary","predicate":"pinned","steps":[".","."],`,
			`"files_read":3,"files_reused":3}`,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("bisect output lacks %s:\n%s", want, out)
			}
		}
	}}},
	Schemas: map[string][]verbShape{"bisect": {
		{"Site", append(jsonTags(bisectSiteRow{}), jsonTags(change.Site{})...)},
		{"Flip", jsonTags(change.Flip{})},
		{"Span", jsonTags(change.UnknownSpan{})},
		{"Gap", append(jsonTags(bisectGapRow{}), jsonTags(change.Gap{})...)},
		{"Summary", jsonTags(bisectSummaryRow{})},
	}},
})

func TestBisectGolden(t *testing.T) {
	runBisect := func(args ...string) (int, string, string) {
		var out, errw bytes.Buffer
		code := run(context.Background(), append([]string{"bisect"}, args...), strings.NewReader(""), &out, &errw)
		return code, out.String(), errw.String()
	}
	trees := []string{"testdata/bisect/1", "testdata/bisect/2", "testdata/bisect/3"}
	code, out, errw := runBisect(trees...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "bisect.jsonl", []byte(out))
	if _, again, _ := runBisect(trees...); again != out {
		t.Errorf("a second run differs:\n%s", again)
	}
	// A step that cannot be opened is kept, and the run says so.
	code, out, _ = runBisect("testdata/bisect/1", "testdata/bisect/none", "testdata/bisect/2")
	if code != 1 || !strings.Contains(out, `"step":1,"path":".","reason":"tree-unreadable"`) ||
		!strings.Contains(out, `{"from":"no","to":"yes","after":0,"at":2,"line":6}`) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if code, _, _ := runBisect(); code != 2 {
		t.Errorf("no directory: exit %d, want 2", code)
	}
}
