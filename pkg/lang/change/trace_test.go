package change

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func traceFS(names ...string) fstest.MapFS {
	out := fstest.MapFS{}
	for _, n := range names {
		out[n] = &fstest.MapFile{Data: []byte(strings.Repeat("x\n", 50))}
	}
	return out
}

func traced(t *testing.T, tree fstest.MapFS, trace string) (TraceResult, string) {
	t.Helper()
	got, err := ReadTraceAnchors(context.Background(), tree, []byte(trace))
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, f := range got.Frames {
		at = append(at, fmt.Sprintf("%s:%d", f.Path, f.Line))
	}
	return got, strings.Join(at, " ")
}

func TestReadTraceAnchorsFormats(t *testing.T) {
	tree := traceFS("a/b.go", "context.go", "p/m.py", "p/n.py", "src/pkg/json/__init__.py", "lib/x y.js", "lib/u.js", "index.js")
	tree["go.mod"] = &fstest.MapFile{Data: []byte("module example.com/m\n")}
	for _, c := range []struct {
		name, trace, want string
		external          int
	}{
		{"go", "panic: secret\n\ngoroutine 7 [running]:\n" +
			"context.(*cancelCtx).Done(0x1)\n\t/opt/go/src/context/context.go:4 +0x1\n" +
			"example.com/m/a.F(...)\n\t/w/m/a/b.go:3\n" +
			"example.com/m.G()\n\texample.com/m/context.go:9 +0x2\n" +
			"example.org/dep.H()\n\t/g/pkg/mod/example.org/dep@v1.0.0/context.go:2 +0x2\n" +
			"created by example.com/m/a.F in goroutine 1\n\t/w/m/a/b.go:8 +0x3\n", "a/b.go:3 context.go:9", 2},
		{"python", "Traceback (most recent call last):\n  File \"/w/p/m.py\", line 1, in <module>\n    f()\n    ^^^\n" +
			"  File \"/w/p/n.py\", line 2, in f\n  [Previous line repeated 3 more times]\nValueError: secret\n\n" +
			"During handling of the above exception, another exception occurred:\n\n" +
			"Traceback (most recent call last):\n  File \"C:\\w\\p\\m.py\", line 5, in <module>\n" +
			"  File \"/usr/lib/python3.12/json/__init__.py\", line 6, in loads\n" +
			"  File \"/v/lib/python3.12/site-packages/pkg/json/__init__.py\", line 7, in loads\nKeyError: 1\n",
			"p/n.py:2 p/m.py:1 src/pkg/json/__init__.py:7 p/m.py:5", 1},
		{"group", "  + Exception Group Traceback (most recent call last):\n  |   File \"/w/p/m.py\", line 1, in <module>\n" +
			"  | ExceptionGroup: g (1 sub-exception)\n  +-+---------------- 1 ----------------\n" +
			"    | Traceback (most recent call last):\n    |   File \"/w/p/m.py\", line 2, in f\n    |   File \"/w/p/n.py\", line 3, in g\n" +
			"    | ValueError: secret\n    +------------------------------------\n", "p/m.py:1 p/n.py:3 p/m.py:2", 0},
		{"node", "Error: secret\n    at new T (file:///w/lib/x%20y.js:2:1)\n    at async C:\\w\\lib\\u.js:3:9\n" +
			"    at Array.map (<anonymous>)\n    at node:internal/main:4:5\n    at o (/w/node_modules/d/index.js:1:1)\n" +
			"    at Object.<anonymous> (/w/index.js:6:1) {\n", "lib/x y.js:2 lib/u.js:3 index.js:6", 2},
		{"two formats", "    at /w/lib/u.js:1:1\nTraceback (most recent call last):\n  File \"/w/p/m.py\", line 2, in f\n",
			"lib/u.js:1 p/m.py:2", 0},
	} {
		got, at := traced(t, tree, c.trace)
		if at != c.want || got.External != c.external || got.Ambiguous+got.Stale != 0 {
			t.Errorf("%s: %q external %d, want %q %d (%v)", c.name, at, got.External, c.want, c.external, got.Gaps)
		}
		if strings.Contains(fmt.Sprintf("%+v", got), "secret") {
			t.Errorf("%s: trace text left", c.name)
		}
	}
}

func TestReadTraceAnchorsGapsAndRefusals(t *testing.T) {
	tree := traceFS("one/p/m.py", "two/p/m.py", "q/n.py")
	got, at := traced(t, tree, "  File \"/w/q/n.py\", line 51, in f\n  File \"/w/p/m.py\", line 2, in f\n  File \"n.py\", line 1, in f\n")
	want := []PackGap{{"one/p/m.py", 2, "ambiguous"}, {"q/n.py", 51, "stale"}, {"two/p/m.py", 2, "ambiguous"}}
	if at != "" || got.Read != 3 || got.External != 1 || got.Ambiguous != 1 || got.Stale != 1 || !slices.Equal(got.Gaps, want) {
		t.Errorf("gaps: %+v", got)
	}
	for _, trace := range []string{"", "ok  \texample.com/m\t0.1s\n    b_test.go:3: boom\n"} {
		var refusal *TraceRefusal
		if _, err := ReadTraceAnchors(context.Background(), tree, []byte(trace)); !errors.As(err, &refusal) || refusal.Reason != "no-frame" {
			t.Errorf("%q: %v", trace, err)
		}
	}
}

func TestReadTraceAnchorsKeepFrameOrderInPack(t *testing.T) {
	root := t.TempDir()
	writeTraceFixture(t, root)
	plan := planTrace(t, root, "goroutine 1 [running]:\nmain.z()\n\t/w/r/z.go:3\nmain.a()\n\t/w/r/a.go:3\n")
	if got := spanned(plan.Spans, PackAnchorStep); len(plan.Spans) < 2 || plan.Spans[0].Path != "z.go" {
		t.Errorf("anchor order: %v %+v", got, plan.Spans)
	}
}

func writeTraceFixture(t *testing.T, root string) {
	t.Helper()
	for name, src := range map[string]string{"a.go": "package main\n\nfunc a() {}\n", "z.go": "package main\n\nfunc z() { a() }\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func planTrace(t *testing.T, root, trace string) PackPlanResult {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	got, err := ReadTraceAnchors(context.Background(), repo.FS(), []byte(trace))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanPack(context.Background(), repo, got.Anchors, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}
