package supervise

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestServeStdioProtocol(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte("package a\n")}}
	digest, err := lang.DigestTree(tree)
	if err != nil {
		t.Fatal(err)
	}
	opts := ServeOptions{
		Tree:  tree,
		Tools: []byte(`{"tools": []}`),
		Methods: map[string]ServeMethod{
			"echo": func(_ context.Context, args []string) (ServeAnswer, error) {
				if len(args) > 0 && args[0] == "bad" {
					return ServeAnswer{}, &ServeRefusal{Reason: "outside_tree"}
				}
				return ServeAnswer{Output: []byte(strings.Join(args, " ") + "\n")}, nil
			},
		},
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"describe"}`,
		`{"jsonrpc":"2.0","id":2,"method":"echo","params":{"tree":"` + digest + `","args":["x","y"]}}`,
		`{"jsonrpc":"2.0","id":3,"method":"echo","params":{"tree":"00","args":[]}}`,
		`{"jsonrpc":"2.0","id":4,"method":"echo","params":{"args":[]}}`,
		`{"jsonrpc":"2.0","id":5,"method":"echo","params":{"tree":"` + digest + `","args":["bad"]}}`,
		`{"jsonrpc":"2.0","id":6,"method":"nope"}`,
		`{"jsonrpc":"2.0","method":"describe"}`,
		`not json`,
	}, "\n")
	var out strings.Builder
	if err := ServeStdio(context.Background(), strings.NewReader(in), &out, opts); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"tree":"` + digest + `","methods":["describe","echo","overlay"],"tools":{"tools":[]}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"tree":"` + digest + `","exit":0,"output":"x y\n"}}`,
		`{"jsonrpc":"2.0","id":3,"error":{"code":-32001,"message":"request refused","data":{"reason":"unknown_tree"}}}`,
		`{"jsonrpc":"2.0","id":4,"error":{"code":-32001,"message":"request refused","data":{"reason":"unknown_tree"}}}`,
		`{"jsonrpc":"2.0","id":5,"error":{"code":-32602,"message":"invalid params","data":{"reason":"outside_tree"}}}`,
		`{"jsonrpc":"2.0","id":6,"error":{"code":-32601,"message":"method not found"}}`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"parse error"}}`,
	}
	if got := out.String(); got != strings.Join(want, "\n")+"\n" {
		t.Fatalf("got:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestServeStdioRefusesAChangedTree(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte("package a\n")}}
	digest, err := lang.DigestTree(tree)
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	opts := ServeOptions{Tree: tree, Methods: map[string]ServeMethod{
		"edit": func(context.Context, []string) (ServeAnswer, error) {
			ran++
			tree["a.go"] = &fstest.MapFile{Data: []byte("package b\n")}
			return ServeAnswer{Output: []byte("stale")}, nil
		},
	}}
	req := `{"jsonrpc":"2.0","id":1,"method":"edit","params":{"tree":"` + digest + `"}}` + "\n"
	var out strings.Builder
	if err := ServeStdio(context.Background(), strings.NewReader(req+req), &out, opts); err != nil {
		t.Fatal(err)
	}
	refused := `{"jsonrpc":"2.0","id":1,"error":{"code":-32001,"message":"request refused","data":{"reason":"tree_changed"}}}` + "\n"
	if out.String() != refused+refused || ran != 1 {
		t.Fatalf("ran %d, got %s", ran, out.String())
	}
}

func TestOverlaySessionCountsPatchedBytesOnce(t *testing.T) {
	// The diff is tiny compared with the retained result.
	rest := strings.Repeat("unchanged\n", 4096)
	base := fstest.MapFS{"a": {Data: []byte("old\n" + rest)}}
	c := OverlayChanges{Diff: "--- a/a\n+++ b/a\n@@ -1 +1 @@\n-old\n+new\n"}
	tree, err := ApplyOverlay(base, c)
	if err != nil {
		t.Fatal(err)
	}
	size := len("new\n") + len(rest)
	set := overlaySet{trees: map[string]fs.FS{}, bytes: maxOverlayBytes - size + 1}
	if set.keep("a", tree) || len(set.trees) != 0 {
		t.Fatal("admitted a patch larger than the remaining byte allowance")
	}
	set.bytes--
	if !set.keep("a", tree) || set.bytes != maxOverlayBytes {
		t.Fatal("failed at exact limit")
	}
	duplicate, err := ApplyOverlay(base, c)
	if err != nil {
		t.Fatal(err)
	}
	if !set.keep("a", duplicate) || set.trees["a"] != tree || set.bytes != maxOverlayBytes {
		t.Fatal("an existing digest was replaced or charged twice")
	}
}

func TestServeLineLimit(t *testing.T) {
	const request = `{"jsonrpc":"2.0","method":"ping","id":1}`
	for _, extra := range []int{0, 1, 4096} {
		line := request + strings.Repeat(" ", maxRequestBytes-len(request)+extra)
		var out strings.Builder
		err := serveLines(t.Context(), strings.NewReader(line+"\r\n"+request+"\n"), &out, func(serveRequest) (any, *serveError) {
			return "pong", nil
		})
		if extra == 0 {
			if err != nil || strings.Count(out.String(), "pong") != 2 {
				t.Fatalf("valid request at limit: %q, %v", out.String(), err)
			}
			continue
		}
		const want = `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"invalid request"}}`
		if err == nil || out.String() != want+"\n" {
			t.Errorf("limit + %d: %q, %v", extra, out.String(), err)
		}
	}
}
