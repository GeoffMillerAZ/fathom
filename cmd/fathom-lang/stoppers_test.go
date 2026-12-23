package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

var stoppersTargets = []string{"main.go", "py/a.py", "py/b.py", "py/c.py", "ts/index.ts", "ts/util.ts"}

var _ = registerVerbTest(verbTest{
	Name:   "stoppers",
	Recipe: "stoppers",
	Cases: map[string]recipeCase{"stoppers": {0, "stoppers", "json", func(t *testing.T, out, _ string) {
		var d stoppersReport
		cookbookDecode(t, "stoppers", out, &d)
		if d.Verdicts != 3 || d.CompleteVerdicts != 1 || len(d.Stoppers) != 2 {
			t.Fatalf("stoppers recipe: %s", out)
		}
		for _, s := range d.Stoppers {
			if s.Kind != "directory" || !slices.Equal(s.Codes, []string{"directory-dependency"}) || s.Blocks != 1 || s.Unblocks != 1 {
				t.Errorf("unexpected stopper: %+v", s)
			}
		}
	}}},
	Schemas: map[string][]verbShape{"stoppers": {
		{"RankedStopper", jsonTags(compose.RankedStopper{})},
	}},
	Goldens: []verbGolden{
		{"stoppers", append([]string{"stoppers", "-root", graphRoot}, stoppersTargets...)},
		{"stoppers", append([]string{"stoppers", "-reverse", "-root", graphRoot}, stoppersTargets...)},
	},
})

func TestStoppersGolden(t *testing.T) {
	for golden, args := range map[string][]string{
		"graph-stoppers.json":         {"stoppers", "-root", graphRoot},
		"graph-stoppers-reverse.json": {"stoppers", "-reverse", "-root", graphRoot},
	} {
		out, errw, code := runGraph(t, append(args, stoppersTargets...)...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errw)
		}
		checkGolden(t, golden, []byte(out))
	}
}

// Each verdict is the answer of closure with the same flags, so the counts
// equal one closure run per target.
func TestStoppersCountsEqualClosureRuns(t *testing.T) {
	for _, flags := range [][]string{nil, {"-reverse"}, {"-deps-kinds", "import"}} {
		args := append([]string{"-root", graphRoot}, flags...)
		out, errw, code := runGraph(t, slices.Concat([]string{"stoppers"}, args, stoppersTargets)...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", flags, code, errw)
		}
		var got stoppersReport
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		complete, blocks, sole := 0, map[string]int{}, map[string]int{}
		for _, target := range stoppersTargets {
			out, _, _ := runGraph(t, slices.Concat([]string{"closure"}, args, []string{target})...)
			d := decodeGraph(t, out)
			if d.Complete {
				complete++
			}
			for _, s := range d.Stoppers {
				blocks[s.ID]++
				if len(d.Stoppers) == 1 {
					sole[s.ID]++
				}
			}
		}
		if got.Verdicts != len(stoppersTargets) || got.CompleteVerdicts != complete || len(got.Stoppers) != len(blocks) {
			t.Errorf("%v: %d of %d complete with %d stoppers, closure says %d with %d", flags, got.CompleteVerdicts, got.Verdicts, len(got.Stoppers), complete, len(blocks))
		}
		for _, s := range got.Stoppers {
			if s.Blocks != blocks[s.ID] || s.Unblocks != sole[s.ID] {
				t.Errorf("%v %s: blocks %d unblocks %d, closure says %d and %d", flags, s.ID, s.Blocks, s.Unblocks, blocks[s.ID], sole[s.ID])
			}
		}
	}
}

func TestStoppersUsage(t *testing.T) {
	if _, _, code := runGraph(t, "stoppers", "-root", graphRoot); code != 2 {
		t.Errorf("no PATH: exit %d, want 2", code)
	}
	if out, _, code := runGraph(t, "stoppers", "-h"); code != 0 || out != stoppersUsage {
		t.Errorf("-h: exit %d, %q", code, out)
	}
	out, errw, code := runGraph(t, "stoppers", "-root", graphRoot, "ts/util.ts", "gone.ts")
	if code != 1 || !strings.Contains(errw, "gone.ts was not read") || !strings.Contains(out, `"not-read"`) {
		t.Errorf("an unread PATH: exit %d, %s", code, errw)
	}
}
